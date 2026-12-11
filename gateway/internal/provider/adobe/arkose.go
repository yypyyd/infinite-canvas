package adobe

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	http "github.com/bogdanfinn/fhttp"
)

const fireflyArkoseKey = "BBCC314C-4937-4CCD-B0A3-FDF0F0F7603C"
const fireflyArkoseHost = "https://arks-client.adobe.com"

//go:embed arkose_encrypt.cjs
var arkoseEncryptScript string

//go:embed arkose_profile.json
var arkoseProfile json.RawMessage

var ErrGenerationSession = fmt.Errorf("%w: Adobe generation session unavailable", ErrTemporaryUpstream)

var (
	arkoseEncryptionSlots = make(chan struct{}, 4)
	arkoseWorkerIdlePool  = make(chan *arkoseNodeWorker, 4)
)

const arkoseWorkerMaxUses = 500

type arkoseNodeWorker struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	sourceKey string
	uses      int
}

func startArkoseNodeWorker() (*arkoseNodeWorker, error) {
	node := strings.TrimSpace(os.Getenv("ADOBE_NODE_BINARY"))
	if node == "" {
		node = "node"
	}
	cmd := exec.Command(node, "--max-old-space-size=128", "-e", arkoseEncryptScript)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, err
	}
	return &arkoseNodeWorker{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReaderSize(stdout, 64<<10),
	}, nil
}

func (w *arkoseNodeWorker) close() {
	if w == nil {
		return
	}
	_ = w.stdin.Close()
	if w.cmd != nil && w.cmd.Process != nil {
		_ = w.cmd.Process.Kill()
		_ = w.cmd.Wait()
	}
}

func acquireArkoseWorker() (*arkoseNodeWorker, bool, error) {
	select {
	case w := <-arkoseWorkerIdlePool:
		return w, true, nil
	default:
		w, err := startArkoseNodeWorker()
		return w, false, err
	}
}

func releaseArkoseWorker(w *arkoseNodeWorker) {
	if w == nil {
		return
	}
	if w.uses >= arkoseWorkerMaxUses {
		w.close()
		return
	}
	select {
	case arkoseWorkerIdlePool <- w:
	default:
		w.close()
	}
}

type encryptedArkose struct {
	Data      string `json:"data"`
	Timestamp int64  `json:"timestamp"`
	SessionID string `json:"sessionID"`
	BuildID   string `json:"buildID"`
	Version   string `json:"version"`
}

var arkoseSDKCache struct {
	sync.Mutex
	source    string
	sourceKey string
	expires   time.Time
}

// generationSession obtains a fresh server-issued token on the same HTTP client
// and egress as submission. Node performs only the SDK's encryption; no browser
// or remote browser service is started and no stored ARP is trusted as fresh.
func generationSession(ctx context.Context, sess *tlsSession) (string, error) {
	source, sourceKey, err := loadArkoseSDK(ctx, sess)
	if err != nil {
		log.Printf("adobe generation session stage=sdk error=%v", err)
		return "", err
	}
	select {
	case arkoseEncryptionSlots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	encrypted, err := func() (encryptedArkose, error) {
		defer func() { <-arkoseEncryptionSlots }()
		return encryptArkose(ctx, source, sourceKey, sess.fp.userAgent)
	}()
	if err != nil {
		log.Printf("adobe generation session stage=encrypt error=%v", err)
		return "", err
	}
	token, err := requestArkoseSession(ctx, sess, encrypted)
	if err != nil {
		log.Printf("adobe generation session stage=handshake error=%v", err)
	}
	return token, err
}

func encryptArkose(ctx context.Context, source, sourceKey, userAgent string) (encryptedArkose, error) {
	for attempt := 0; attempt < 2; attempt++ {
		worker, reused, err := acquireArkoseWorker()
		if err != nil {
			return encryptedArkose{}, fmt.Errorf("%w: Node.js process could not start", ErrGenerationSession)
		}
		encrypted, transportErr, err := runArkoseWorkerRequest(ctx, worker, source, sourceKey, userAgent)
		if err == nil {
			releaseArkoseWorker(worker)
			return encrypted, nil
		}
		worker.close()
		if reused && transportErr && attempt == 0 && ctx.Err() == nil {
			continue
		}
		return encryptedArkose{}, err
	}
	return encryptedArkose{}, ErrGenerationSession
}

func runArkoseWorkerRequest(ctx context.Context, w *arkoseNodeWorker, source, sourceKey, userAgent string) (encryptedArkose, bool, error) {
	var encrypted encryptedArkose
	payload := map[string]any{
		"sourceKey": sourceKey,
		"profile":   arkoseProfile,
		"userAgent": userAgent,
		"publicKey": fireflyArkoseKey,
	}
	if w.sourceKey != sourceKey {
		payload["source"] = source
	}
	line, err := json.Marshal(payload)
	if err != nil {
		return encrypted, false, ErrGenerationSession
	}
	line = append(line, '\n')

	runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-runCtx.Done():
			if w.cmd != nil && w.cmd.Process != nil {
				_ = w.cmd.Process.Kill()
			}
		case <-done:
		}
	}()

	if _, err := w.stdin.Write(line); err != nil {
		if runCtx.Err() != nil {
			return encrypted, false, fmt.Errorf("%w: SDK computation timed out or was canceled", ErrGenerationSession)
		}
		return encrypted, true, fmt.Errorf("%w: worker stdin failed", ErrGenerationSession)
	}
	replyBytes, err := w.stdout.ReadBytes('\n')
	if err != nil {
		if runCtx.Err() != nil {
			return encrypted, false, fmt.Errorf("%w: SDK computation timed out or was canceled", ErrGenerationSession)
		}
		return encrypted, true, fmt.Errorf("%w: worker stdout failed", ErrGenerationSession)
	}
	var reply struct {
		OK     bool            `json:"ok"`
		Stage  string          `json:"stage"`
		Error  string          `json:"error"`
		Result encryptedArkose `json:"result"`
	}
	if json.Unmarshal(replyBytes, &reply) != nil {
		return encrypted, false, fmt.Errorf("%w: invalid SDK output (bytes=%d valid_json=%t)", ErrGenerationSession, len(replyBytes), json.Valid(replyBytes))
	}
	if !reply.OK {
		if reply.Stage == "need_source" {
			w.sourceKey = ""
			return encrypted, true, fmt.Errorf("%w: worker requested SDK reload", ErrGenerationSession)
		}
		if reply.Stage == "sdk" {
			return encrypted, false, fmt.Errorf("%w: unsupported SDK encryption entry or exports", ErrGenerationSession)
		}
		return encrypted, false, fmt.Errorf("%w: SDK computation failed (%s)", ErrGenerationSession, reply.Error)
	}
	encrypted = reply.Result
	if encrypted.Data == "" || encrypted.Timestamp <= 0 || encrypted.SessionID == "" || encrypted.BuildID == "" || encrypted.Version == "" {
		return encrypted, false, fmt.Errorf("%w: invalid SDK output (bytes=%d valid_json=true)", ErrGenerationSession, len(replyBytes))
	}
	w.sourceKey = sourceKey
	w.uses++
	return encrypted, false, nil
}

func requestArkoseSession(ctx context.Context, sess *tlsSession, encrypted encryptedArkose) (string, error) {
	form := url.Values{
		"c": {encrypted.Data}, "public_key": {fireflyArkoseKey},
		"site": {"https://firefly.adobe.com"}, "userbrowser": {sess.fp.userAgent},
		"capi_version": {encrypted.Version}, "capi_mode": {"inline"},
		"style_theme": {"default"}, "rnd": {"0." + strconv.FormatInt(time.Now().UnixNano()%1000000000, 10)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fireflyArkoseHost+"/fc/gt2/public_key/"+fireflyArkoseKey, strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrGenerationSession
	}
	req.Header = http.Header{
		"accept": {"*/*"}, "content-type": {"application/x-www-form-urlencoded; charset=UTF-8"},
		"origin": {"https://firefly.adobe.com"}, "referer": {"https://firefly.adobe.com/"},
		"user-agent": {sess.fp.userAgent}, "sec-ch-ua": {sess.fp.secCHUA},
		"sec-ch-ua-mobile": {"?0"}, "sec-ch-ua-platform": {sess.fp.platform},
		"ark-build-id": {encrypted.BuildID}, "x-ark-esync-value": {strconv.FormatInt(encrypted.Timestamp, 10)},
	}
	resp, err := sess.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: handshake transport failed", ErrGenerationSession)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: handshake HTTP %d (read_failed=%t)", ErrGenerationSession, resp.StatusCode, err != nil)
	}
	var reply struct {
		Token        string `json:"token"`
		ChallengeURL string `json:"challenge_url"`
		ProofOfWork  bool   `json:"pow"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return "", fmt.Errorf("%w: invalid handshake JSON", ErrGenerationSession)
	}
	if reply.ChallengeURL != "" || reply.ProofOfWork || !passiveArkoseToken(reply.Token) {
		// Never treat an unfinished interactive challenge as a usable token.
		return "", fmt.Errorf("%w: handshake not completed (challenge=%t pow=%t)", ErrGenerationSession, reply.ChallengeURL != "", reply.ProofOfWork)
	}
	arp, err := json.Marshal(map[string]string{"sid": encrypted.SessionID, "ark": reply.Token})
	if err != nil {
		return "", ErrGenerationSession
	}
	return base64.StdEncoding.EncodeToString(arp), nil
}

func passiveArkoseToken(token string) bool {
	parts := strings.Split(token, "|")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" {
		return false
	}
	fields := map[string]string{}
	for _, part := range parts[1:] {
		if k, v, ok := strings.Cut(part, "="); ok {
			fields[k] = v
		}
	}
	return fields["pk"] == fireflyArkoseKey && fields["sup"] == "1"
}

func loadArkoseSDK(ctx context.Context, sess *tlsSession) (string, string, error) {
	arkoseSDKCache.Lock()
	defer arkoseSDKCache.Unlock()
	if arkoseSDKCache.source != "" && time.Now().Before(arkoseSDKCache.expires) {
		return arkoseSDKCache.source, arkoseSDKCache.sourceKey, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fireflyArkoseHost+"/v2/"+fireflyArkoseKey+"/api.js", nil)
	req.Header = http.Header{"user-agent": {sess.fp.userAgent}, "referer": {"https://firefly.adobe.com/"}, "accept": {"*/*"}}
	resp, err := sess.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("%w: SDK transport failed", ErrGenerationSession)
	}
	defer resp.Body.Close()
	source, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(source) > 2<<20 || !bytes.Contains(source, []byte(",Pn=n(4166),In=n(2389)")) {
		return "", "", fmt.Errorf("%w: unsupported SDK response (HTTP %d read_failed=%t bytes=%d marker=%t)", ErrGenerationSession, resp.StatusCode, err != nil, len(source), bytes.Contains(source, []byte(",Pn=n(4166),In=n(2389)")))
	}
	sum := sha256.Sum256(source)
	arkoseSDKCache.source = string(source)
	arkoseSDKCache.sourceKey = hex.EncodeToString(sum[:])
	arkoseSDKCache.expires = time.Now().Add(time.Hour)
	return arkoseSDKCache.source, arkoseSDKCache.sourceKey, nil
}

func isGPTImage2(modelID string) bool {
	return modelID == "firefly-gpt-image-2" || modelID == "firefly-gpt-image"
}

// A rejected submission can refresh once. A transport error or accepted job
// must never trigger another paid submission.
func retryGenerationSession(err error) bool { return errors.Is(err, ErrSystemUnderLoad) }
