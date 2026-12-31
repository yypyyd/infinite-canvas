package muse

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bogdanfinn/fhttp"
	"github.com/bogdanfinn/websocket"
	"github.com/flynn/noise"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	handshakeTimeout  = 30 * time.Second
	keepaliveInterval = 25 * time.Second
	// maxTunnelResponseBytes bounds one JSON exchange; binary artifacts use the
	// caller's own limit.
	maxTunnelResponseBytes = 64 << 20
	// serviceDaemon is hatch.noise.ServiceType.SERVICE_DAEMON, the proto3
	// default, and serves every chat and filesystem route we use.
	serviceDaemon = 0
)

var errTunnel = fmt.Errorf("%w: tunnel", ErrTemporaryUpstream)

// tunnel is one Noise XX session over a WebSocket to the account's cloud VM.
// A single reader goroutine owns decryption and stream dispatch, and a single
// writer mutex keeps the send cipher's sequential nonce intact.
type tunnel struct {
	conn *websocket.Conn
	send *noise.CipherState
	recv *noise.CipherState

	writeMu sync.Mutex

	abort     chan struct{}
	closeOnce sync.Once

	mu      sync.Mutex
	streams map[int64]*stream
	pending map[uint64]*chunkSet
	nextID  int64
	err     error
}

type chunkSet struct {
	total      uint32
	parts      [][]byte
	received   []bool
	count      uint32
	totalBytes int
}

// stream is one multiplexed HTTP-shaped exchange. Body chunks are buffered
// without blocking the tunnel read loop, so a slow or abandoned stream cannot
// stall other streams on the same connection.
type stream struct {
	id     int64
	head   chan *appResponse
	notify chan struct{}
	done   chan struct{}

	mu     sync.Mutex
	chunks [][]byte
	closed bool
	err    error
}

func (s *stream) push(chunk []byte) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.chunks = append(s.chunks, chunk)
	s.mu.Unlock()
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *stream) pop() ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.chunks) > 0 {
		chunk := s.chunks[0]
		s.chunks[0] = nil
		s.chunks = s.chunks[1:]
		return chunk, false, nil
	}
	return nil, s.closed, s.err
}

func (s *stream) fail(err error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
	close(s.done)
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *stream) streamErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// waitHead blocks until the upstream response head arrives or the stream ends.
func (s *stream) waitHead(ctx context.Context) (*appResponse, error) {
	select {
	case response := <-s.head:
		if response == nil {
			if err := s.streamErr(); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: stream ended before a response head", errTunnel)
		}
		return response, nil
	default:
	}
	select {
	case response := <-s.head:
		if response == nil {
			if err := s.streamErr(); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: stream ended before a response head", errTunnel)
		}
		return response, nil
	case <-s.done:
		// If a single-frame response set s.head and closed s.done before select
		// ran, Go's select can pick <-s.done; always prefer a buffered head.
		select {
		case response := <-s.head:
			if response != nil {
				return response, nil
			}
		default:
		}
		if err := s.streamErr(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: stream ended before a response head", errTunnel)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *stream) readAll(ctx context.Context, limit int64) ([]byte, error) {
	var out bytes.Buffer
	if _, err := io.Copy(&out, io.LimitReader(s.reader(ctx), limit+1)); err != nil {
		return nil, err
	}
	if int64(out.Len()) > limit {
		return nil, fmt.Errorf("%w: response body exceeds %d bytes", errTunnel, limit)
	}
	return out.Bytes(), nil
}

func (s *stream) reader(ctx context.Context) io.Reader {
	return &streamReader{stream: s, ctx: ctx}
}

// lines decodes the NDJSON records of a subscription response.
func (s *stream) lines(ctx context.Context, handle func([]byte) error) error {
	scanner := bufio.NewScanner(s.reader(ctx))
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := handle(line); err != nil {
			return err
		}
	}
	return scanner.Err()
}

type streamReader struct {
	stream *stream
	ctx    context.Context
	buf    []byte
}

func (r *streamReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		chunk, closed, err := r.stream.pop()
		if len(chunk) > 0 {
			r.buf = chunk
			break
		}
		if closed {
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		}
		select {
		case <-r.stream.notify:
		case <-r.ctx.Done():
			return 0, r.ctx.Err()
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// dialTunnel opens the WebSocket and completes the Noise XX handshake. The
// standard VM path needs no credentials in message 3; a confidential VM would
// require a recovery key that only exists inside the browser, so it is rejected.
func dialTunnel(ctx context.Context, wsURL, proxyURL string) (*tunnel, error) {
	dialer := &websocket.Dialer{HandshakeTimeout: handshakeTimeout}
	if proxyURL != "" {
		parsed, err := url.Parse(proxyURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return nil, fmt.Errorf("%w: invalid proxy URL", errTunnel)
		}
		dialer.Proxy = http.ProxyURL(parsed)
	}
	dialCtx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	conn, resp, err := dialer.DialContext(dialCtx, wsURL, nil)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
			if resp.StatusCode >= 500 && resp.StatusCode < 600 {
				return nil, &StageError{Cause: errGatewayUnavailable, Stage: "tunnel_dial", StatusCode: resp.StatusCode}
			}
			return nil, &StageError{Cause: errTunnel, Stage: "tunnel_dial", StatusCode: resp.StatusCode}
		}
		return nil, &StageError{Cause: errTunnel, Stage: "tunnel_dial", Detail: "transport"}
	}
	conn.SetReadDeadline(time.Now().Add(handshakeTimeout))
	defer conn.SetReadDeadline(time.Time{})

	suite := noise.NewCipherSuite(noise.DH25519, noise.CipherAESGCM, noise.HashSHA256)
	static, err := suite.GenerateKeypair(rand.Reader)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: static keypair: %v", errTunnel, err)
	}
	state, err := noise.NewHandshakeState(noise.Config{
		CipherSuite:   suite,
		Random:        rand.Reader,
		Pattern:       noise.HandshakeXX,
		Initiator:     true,
		StaticKeypair: static,
	})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: handshake state: %v", errTunnel, err)
	}

	clientNonce := make([]byte, 32)
	if _, err := rand.Read(clientNonce); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: client nonce: %v", errTunnel, err)
	}
	payload := protowire.AppendTag(nil, 1, protowire.BytesType)
	payload = protowire.AppendBytes(payload, clientNonce)
	message1, _, _, err := state.WriteMessage(nil, payload)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: write message 1: %v", errTunnel, err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, message1); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: send message 1: %v", errTunnel, err)
	}

	kind, data, err := conn.ReadMessage()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: read message 2: %v", errTunnel, err)
	}
	if kind != websocket.BinaryMessage {
		conn.Close()
		return nil, fmt.Errorf("%w: message 2 is not binary", errTunnel)
	}
	challenge, _, _, err := state.ReadMessage(nil, data)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: read message 2: %v", errTunnel, err)
	}
	if confidentialVM(challenge) {
		conn.Close()
		return nil, ErrConfidentialVM
	}

	message3, send, recv, err := state.WriteMessage(nil, nil)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: write message 3: %v", errTunnel, err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, message3); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: send message 3: %v", errTunnel, err)
	}

	t := &tunnel{
		conn:    conn,
		send:    send,
		recv:    recv,
		abort:   make(chan struct{}),
		streams: make(map[int64]*stream),
		pending: make(map[uint64]*chunkSet),
		nextID:  1,
	}
	go t.readLoop()
	go t.keepalive()
	return t, nil
}

func (t *tunnel) keepalive() {
	ticker := time.NewTicker(keepaliveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			t.writeMu.Lock()
			err := t.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
			t.writeMu.Unlock()
			if err != nil {
				return
			}
		case <-t.abort:
			return
		}
	}
}

// confidentialVM reports whether the message 2 payload carries a recovery-key
// challenge. A standard VM sends an opaque attestation blob instead, which has
// no parseable state/vmNonce pair.
func confidentialVM(payload []byte) bool {
	var state, nonceLen int
	_ = eachMessage(payload, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 2 && typ == protowire.VarintType:
			state = int(decodeVarint(value))
		case number == 3 && typ == protowire.BytesType:
			nonceLen = len(value)
		}
		return nil
	})
	return (state == 1 || state == 2) && nonceLen == 32
}

func (t *tunnel) close() {
	t.closeOnce.Do(func() {
		close(t.abort)
		_ = t.conn.Close()
	})
}

// request opens one multiplexed stream and sends its single request frame.
func (t *tunnel) request(ctx context.Context, verb, path string, headers []header, body []byte) (*stream, error) {
	t.mu.Lock()
	if t.err != nil {
		err := t.err
		t.mu.Unlock()
		return nil, err
	}
	id := t.nextID
	t.nextID++
	s := &stream{
		id:     id,
		head:   make(chan *appResponse, 1),
		notify: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	t.streams[id] = s
	t.mu.Unlock()

	frame := serviceFrame{streamID: id, request: &appRequest{verb: verb, path: path, headers: headers, body: body}}
	if err := t.writeMessage(encodeServiceRequest(serviceDaemon, frame)); err != nil {
		t.mu.Lock()
		delete(t.streams, id)
		t.mu.Unlock()
		// A partial write may have submitted the turn. Never send it twice.
		if path == "/chat/stream" {
			return nil, &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "stream_write"}
		}
		return nil, err
	}
	return s, nil
}

// call performs a non-streaming request and returns the status and full body.
func (t *tunnel) call(ctx context.Context, verb, path string, headers []header, body []byte) (int, []byte, error) {
	s, err := t.request(ctx, verb, path, headers, body)
	if err != nil {
		return 0, nil, err
	}
	defer t.finish(s.id, nil)
	response, err := s.waitHead(ctx)
	if err != nil {
		return 0, nil, err
	}
	payload, err := s.readAll(ctx, maxTunnelResponseBytes)
	if err != nil {
		return 0, nil, err
	}
	return response.status, payload, nil
}

// callJSON posts a JSON document and returns the response body for 2xx replies.
func (t *tunnel) callJSON(ctx context.Context, verb, path string, body []byte) ([]byte, error) {
	headers := []header{
		{key: "x-app-id", value: appID},
		{key: "x-request-id", value: newRequestID()},
		{key: "accept-language", value: "en-US"},
		{key: "accept", value: "application/json"},
	}
	if len(body) > 0 {
		headers = append(headers, header{key: "content-type", value: "application/json"})
	}
	status, payload, err := t.call(ctx, verb, path, headers, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		stage := "tunnel_call"
		if strings.HasPrefix(path, "/fs/") {
			stage = "upload_ref"
		}
		return nil, &StageError{Cause: errTunnel, Stage: stage, StatusCode: status}
	}
	return payload, nil
}

func (t *tunnel) writeMessage(plain []byte) error {
	total := 1
	if len(plain) > 0 {
		total = (len(plain) + maxFramePayload - 1) / maxFramePayload
	}
	if total > maxFrameChunks {
		return fmt.Errorf("%w: payload needs %d chunks", errTunnel, total)
	}
	var idBytes [8]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return fmt.Errorf("%w: chunk id: %v", errTunnel, err)
	}
	chunkID := binary.BigEndian.Uint64(idBytes[:])

	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	for index := 0; index < total; index++ {
		start := index * maxFramePayload
		end := min(start+maxFramePayload, len(plain))
		sealed, err := t.send.Encrypt(nil, nil, encodeTransportFrame(chunkID, uint32(index), uint32(total), plain[start:end]))
		if err != nil {
			return fmt.Errorf("%w: seal: %v", errTunnel, err)
		}
		if err := t.conn.WriteMessage(websocket.BinaryMessage, sealed); err != nil {
			writeErr := fmt.Errorf("%w: write: %v", errTunnel, err)
			// Encrypt already advanced the send cipher nonce; tear down the tunnel
			// so no later request reuses a desynchronized Noise session.
			t.shutdown(writeErr)
			return writeErr
		}
	}
	return nil
}

func (t *tunnel) readLoop() {
	for {
		kind, data, err := t.conn.ReadMessage()
		if err != nil {
			t.shutdown(fmt.Errorf("%w: read: %v", errTunnel, err))
			return
		}
		if kind != websocket.BinaryMessage {
			continue
		}
		if len(data) > maxInboundFrame {
			t.shutdown(fmt.Errorf("%w: inbound frame exceeds %d bytes", errTunnel, maxInboundFrame))
			return
		}
		plain, err := t.recv.Decrypt(nil, nil, data)
		if err != nil {
			t.shutdown(fmt.Errorf("%w: open: %v", errTunnel, err))
			return
		}
		message, err := t.reassemble(plain)
		if err != nil {
			t.shutdown(err)
			return
		}
		if message == nil {
			continue
		}
		frame, err := decodeServiceResponse(message)
		if err != nil {
			t.shutdown(err)
			return
		}
		t.dispatch(frame)
	}
}

func (t *tunnel) reassemble(plain []byte) ([]byte, error) {
	frame, err := decodeTransportFrame(plain)
	if err != nil {
		return nil, err
	}
	if frame.total <= 1 {
		return frame.payload, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	set := t.pending[frame.chunkID]
	if set == nil {
		if len(t.pending) >= maxPendingSets {
			return nil, fmt.Errorf("%w: too many incomplete messages", errTunnel)
		}
		if frame.total > maxFrameChunks || frame.index >= frame.total {
			return nil, fmt.Errorf("%w: invalid chunk layout", errTunnel)
		}
		set = &chunkSet{
			total:    frame.total,
			parts:    make([][]byte, frame.total),
			received: make([]bool, frame.total),
		}
		t.pending[frame.chunkID] = set
	}
	if frame.total != set.total || frame.index >= set.total {
		return nil, fmt.Errorf("%w: chunk index or total mismatch", errTunnel)
	}
	if !set.received[frame.index] {
		if set.totalBytes+len(frame.payload) > maxInboundFrame {
			delete(t.pending, frame.chunkID)
			return nil, fmt.Errorf("%w: reassembled message exceeds %d bytes", errTunnel, maxInboundFrame)
		}
		set.received[frame.index] = true
		set.parts[frame.index] = frame.payload
		set.totalBytes += len(frame.payload)
		set.count++
	}
	if set.count < set.total {
		return nil, nil
	}
	delete(t.pending, frame.chunkID)
	return bytes.Join(set.parts, nil), nil
}

// dispatch runs on the reader goroutine, so it is the only writer of stream
// channels and may close them without racing.
func (t *tunnel) dispatch(frame serviceFrame) {
	t.mu.Lock()
	s := t.streams[frame.streamID]
	t.mu.Unlock()
	if s == nil {
		return
	}
	switch {
	case frame.response != nil:
		select {
		case s.head <- frame.response:
		default:
		}
		if len(frame.response.body) > 0 {
			s.push(frame.response.body)
		}
		if frame.response.endBody {
			t.finish(frame.streamID, nil)
		}
	case frame.hasBodyChunk:
		if len(frame.bodyChunk) > 0 {
			s.push(frame.bodyChunk)
		}
		if frame.chunkEnd {
			t.finish(frame.streamID, nil)
		}
	case frame.reset:
		t.finish(frame.streamID, fmt.Errorf("%w: stream reset %d: %s", errTunnel, frame.resetCode, frame.resetText))
	}
}

func (t *tunnel) finish(id int64, err error) {
	t.mu.Lock()
	s := t.streams[id]
	delete(t.streams, id)
	t.mu.Unlock()
	if s != nil {
		s.fail(err)
	}
}

func (t *tunnel) shutdown(err error) {
	t.mu.Lock()
	if t.err == nil {
		t.err = err
	}
	streams := make([]*stream, 0, len(t.streams))
	for id, s := range t.streams {
		streams = append(streams, s)
		delete(t.streams, id)
	}
	t.pending = make(map[uint64]*chunkSet)
	t.mu.Unlock()
	for _, s := range streams {
		s.fail(err)
	}
	t.close()
}
