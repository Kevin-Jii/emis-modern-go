// Package httpresponse 为 JSON 响应统一注入 requestId 与 timestamp，
// requestId 与访问日志的 request_id 一致，便于按错误定位日志。
package httpresponse

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"emis-unified-go/internal/logging"
)

// Middleware 缓冲 JSON 对象响应并注入 requestId/timestamp；
// 非 JSON、JSON 数组与流式响应（SSE）原样透传。
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := logging.RequestID(r.Context())
		if requestID == "" {
			requestID = strings.TrimSpace(r.Header.Get("X-Request-ID"))
		}
		if requestID == "" {
			requestID = newRequestID()
			r = r.WithContext(logging.WithRequestID(r.Context(), requestID))
		}
		w.Header().Set("X-Request-ID", requestID)
		writer := &envelopeWriter{ResponseWriter: w, requestID: requestID}
		next.ServeHTTP(writer, r)
		writer.finish()
	})
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return time.Now().UTC().Format("20060102150405.000000000")
}

type envelopeWriter struct {
	http.ResponseWriter
	requestID   string
	status      int
	buffer      bytes.Buffer
	buffering   bool
	passthrough bool
	wroteHeader bool
}

func (w *envelopeWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	ct := w.Header().Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		w.buffering = true
		w.wroteHeader = true
		return
	}
	w.passthrough = true
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *envelopeWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.buffering {
		return w.buffer.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

// Flush 流式响应直接透传（SSE 等）。
func (w *envelopeWriter) Flush() {
	if w.buffering {
		w.flushBuffer()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *envelopeWriter) flushBuffer() {
	w.buffering = false
	w.passthrough = true
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(w.buffer.Bytes())
	w.buffer.Reset()
}

func (w *envelopeWriter) finish() {
	if !w.buffering {
		return
	}
	w.buffering = false
	body := bytes.TrimSpace(w.buffer.Bytes())
	var payload map[string]json.RawMessage
	if len(body) == 0 || body[0] != '{' || json.Unmarshal(body, &payload) != nil {
		w.ResponseWriter.WriteHeader(w.status)
		_, _ = w.ResponseWriter.Write(w.buffer.Bytes())
		return
	}
	if _, exists := payload["requestId"]; !exists {
		raw, _ := json.Marshal(w.requestID)
		payload["requestId"] = raw
	}
	if _, exists := payload["timestamp"]; !exists {
		raw, _ := json.Marshal(time.Now().UnixMilli())
		payload["timestamp"] = raw
	}
	out, err := json.Marshal(payload)
	if err != nil {
		w.ResponseWriter.WriteHeader(w.status)
		_, _ = w.ResponseWriter.Write(w.buffer.Bytes())
		return
	}
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(append(out, '\n'))
}
