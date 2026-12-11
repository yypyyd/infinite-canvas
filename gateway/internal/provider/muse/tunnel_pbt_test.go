package muse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"
)

func TestPropertySingleFrameResponseNeverFailsWaitHead(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		status := rapid.IntRange(200, 599).Draw(rt, "status")
		body := rapid.SliceOfBytesMatching(`.{0,128}`).Draw(rt, "body")

		tun := &tunnel{
			streams: make(map[int64]*stream),
			pending: make(map[uint64]*chunkSet),
		}
		s := &stream{
			id:     1,
			head:   make(chan *appResponse, 1),
			notify: make(chan struct{}, 1),
			done:   make(chan struct{}),
		}
		tun.streams[1] = s

		// Dispatch completes immediately (fills s.head AND closes s.done) before waitHead runs.
		tun.dispatch(serviceFrame{
			streamID: 1,
			response: &appResponse{status: status, body: body, endBody: true},
		})
		head, err := s.waitHead(context.Background())
		if err != nil {
			rt.Fatalf("single-frame waitHead spuriously failed: %v", err)
		}
		if head.status != status {
			rt.Fatalf("head status=%d want=%d", head.status, status)
		}
		got, err := s.readAll(context.Background(), maxTunnelResponseBytes)
		if err != nil {
			rt.Fatalf("readAll failed: %v", err)
		}
		if !bytes.Equal(got, body) {
			rt.Fatalf("body mismatch: got %d bytes want %d bytes", len(got), len(body))
		}
	})
}

func TestPropertyStreamEmptyBodyChunkEOFAndReadAllLimitError(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		limit := int64(rapid.IntRange(1, 256).Draw(rt, "limit"))
		oversize := rapid.Bool().Draw(rt, "oversize")
		size := int(limit)
		if oversize {
			size = int(limit) + rapid.IntRange(1, 64).Draw(rt, "extra")
		} else {
			size = rapid.IntRange(0, int(limit)).Draw(rt, "fit")
		}
		payload := bytes.Repeat([]byte("x"), size)

		tun := &tunnel{
			streams: make(map[int64]*stream),
			pending: make(map[uint64]*chunkSet),
		}
		s := &stream{
			id:     1,
			head:   make(chan *appResponse, 1),
			notify: make(chan struct{}, 1),
			done:   make(chan struct{}),
		}
		tun.streams[1] = s
		tun.dispatch(serviceFrame{streamID: 1, response: &appResponse{status: 200}})
		if len(payload) > 0 {
			tun.dispatch(serviceFrame{streamID: 1, hasBodyChunk: true, bodyChunk: payload})
		}
		// Empty BodyChunk with end=true must cleanly deliver EOF.
		tun.dispatch(serviceFrame{streamID: 1, hasBodyChunk: true, chunkEnd: true})

		got, err := s.readAll(context.Background(), limit)
		if oversize {
			if err == nil {
				rt.Fatalf("readAll silently truncated %d bytes to limit %d", size, limit)
			}
			return
		}
		if err != nil {
			rt.Fatalf("readAll failed on valid %d bytes (limit %d): %v", size, limit, err)
		}
		if !bytes.Equal(got, payload) {
			rt.Fatalf("readAll body mismatch: got %d want %d", len(got), len(payload))
		}
		// Subsequent read must return clean io.EOF.
		var buf [1]byte
		if n, rErr := s.reader(context.Background()).Read(buf[:]); n != 0 || !errors.Is(rErr, io.EOF) {
			rt.Fatalf("expected clean io.EOF after empty BodyChunk, got n=%d err=%v", n, rErr)
		}
	})
}

func TestPropertyReassembleHandlesEmptyChunksDuplicatesAndSizeCap(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		total := uint32(rapid.IntRange(2, 6).Draw(rt, "total"))
		chunkID := rapid.Uint64().Draw(rt, "chunkID")
		parts := make([][]byte, total)
		for i := uint32(0); i < total; i++ {
			if rapid.Bool().Draw(rt, "emptyPart") {
				parts[i] = nil
			} else {
				n := rapid.IntRange(1, 64).Draw(rt, "partLen")
				parts[i] = bytes.Repeat([]byte{byte('a' + i)}, n)
			}
		}

		tun := &tunnel{pending: make(map[uint64]*chunkSet)}
		// Feed chunk 0 twice (even if empty/nil) — must NEVER count twice or assemble early.
		for dup := 0; dup < 2; dup++ {
			out, err := tun.reassemble(encodeTransportFrame(chunkID, 0, total, parts[0]))
			if err != nil {
				rt.Fatalf("duplicate chunk 0 errored: %v", err)
			}
			if out != nil {
				rt.Fatalf("reassemble completed prematurely after duplicate chunk 0 (total=%d)", total)
			}
		}
		// Feed a mismatched total -> must return error.
		if _, err := tun.reassemble(encodeTransportFrame(chunkID, 1, total+1, parts[1])); err == nil {
			rt.Fatalf("expected error on mismatched frame.total")
		}
		// Feed remaining chunks in reverse order.
		var assembled []byte
		for i := total - 1; i >= 1; i-- {
			out, err := tun.reassemble(encodeTransportFrame(chunkID, i, total, parts[i]))
			if err != nil {
				rt.Fatalf("chunk %d failed: %v", i, err)
			}
			if i > 1 && out != nil {
				rt.Fatalf("assembled early at index %d", i)
			}
			assembled = out
		}
		want := bytes.Join(parts, nil)
		if !bytes.Equal(assembled, want) {
			rt.Fatalf("reassembled mismatch: got %q want %q", assembled, want)
		}
	})
}

func TestPropertyTruncatePreservesValidUTF8(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := rapid.String().Draw(rt, "s")
		limit := rapid.IntRange(0, 64).Draw(rt, "limit")
		got := truncate(s, limit)
		if utf8.ValidString(s) && !utf8.ValidString(got) {
			rt.Fatalf("truncate produced invalid UTF-8 from %q (limit=%d): %x", s, limit, got)
		}
	})
}

func TestPropertyMuseTunnelErrorsAreFailoverSafePreSubmission(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		detail := rapid.String().Draw(rt, "detail")
		preSubmitErr := fmt.Errorf("%w: %s", errTunnel, detail)
		if !errors.Is(preSubmitErr, ErrTemporaryUpstream) {
			rt.Fatalf("pre-submission errTunnel must wrap ErrTemporaryUpstream for account failover: %v", preSubmitErr)
		}
		if errors.Is(preSubmitErr, ErrTaskSubmissionUnknown) || errors.Is(preSubmitErr, ErrTaskFailed) {
			rt.Fatalf("pre-submission errTunnel must not be classified as post-submission: %v", preSubmitErr)
		}
		// Post-submission download / no-artifact failure uses %v around tunnel errors, so it must never trigger failover.
		postFailErr := fmt.Errorf("%w: download result: %v", ErrTaskFailed, preSubmitErr)
		if errors.Is(postFailErr, ErrTemporaryUpstream) {
			rt.Fatalf("post-submission ErrTaskFailed must not wrap ErrTemporaryUpstream: %v", postFailErr)
		}
		postUnknownErr := fmt.Errorf("%w: %v", ErrTaskSubmissionUnknown, preSubmitErr)
		if !errors.Is(postUnknownErr, ErrTaskSubmissionUnknown) {
			rt.Fatalf("post-submission ErrTaskSubmissionUnknown must preserve marker: %v", postUnknownErr)
		}
	})
}

func FuzzDecodeTransportAndServiceFrames(f *testing.F) {
	f.Add(encodeTransportFrame(42, 0, 1, []byte("hello")))
	f.Add([]byte{0x08, 0x01, 0x10, 0x00, 0x18, 0x02})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decodeTransportFrame(data)
		_, _ = decodeServiceResponse(data)
	})
}
