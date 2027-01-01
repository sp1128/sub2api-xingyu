package archive

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type IdentityFunc func(c *gin.Context) (
	userID int64,
	apiKeyID int64,
	ok bool,
)

type captureWriter struct {
	gin.ResponseWriter
	buf       bytes.Buffer
	truncated bool
}

func (w *captureWriter) capture(p []byte) {
	remaining := maxCaptureBytes - w.buf.Len()

	if remaining <= 0 {
		if len(p) > 0 {
			w.truncated = true
		}
		return
	}

	if len(p) > remaining {
		w.truncated = true
		p = p[:remaining]
	}

	_, _ = w.buf.Write(p)
}

func (w *captureWriter) Write(p []byte) (int, error) {
	// 先写入真实客户端，不等待归档处理。
	n, err := w.ResponseWriter.Write(p)

	if n > 0 {
		w.capture(p[:n])
	}

	return n, err
}

func (w *captureWriter) WriteString(s string) (int, error) {
	n, err := w.ResponseWriter.WriteString(s)

	if n > 0 {
		remaining := maxCaptureBytes - w.buf.Len()

		if n > remaining {
			w.truncated = true
		}
		if remaining > 0 {
			if n < remaining {
				remaining = n
			}
			_, _ = w.buf.WriteString(s[:remaining])
		}
	}

	return n, err
}

func (w *captureWriter) Flush() {
	w.ResponseWriter.Flush()
}

// 供 http.ResponseController 等逐层解包使用。
func (w *captureWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

type restoredBody struct {
	io.Reader
	io.Closer
}

func readAndRestore(req *http.Request) ([]byte, bool) {
	if req.Body == nil || req.Body == http.NoBody {
		return nil, false
	}

	original := req.Body

	data, err := io.ReadAll(
		io.LimitReader(original, maxCaptureBytes+1),
	)

	// 只预读有限长度，剩余内容仍由原始 Body 提供。
	req.Body = &restoredBody{
		Reader: io.MultiReader(bytes.NewReader(data), original),
		Closer: original,
	}

	truncated := err != nil || len(data) > maxCaptureBytes

	if len(data) > maxCaptureBytes {
		data = data[:maxCaptureBytes]
	}

	return data, truncated
}

func conversationEndpoint(path string) bool {
	switch strings.TrimSuffix(path, "/") {
	case "/v1/messages",
		"/v1/responses",
		"/v1/chat/completions",
		"/messages",
		"/responses",
		"/chat/completions":
		return true
	default:
		return false
	}
}

func requestMetadata(body []byte) (string, bool) {
	var meta struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}

	if err := json.Unmarshal(body, &meta); err != nil {
		return "", false
	}

	if len(meta.Model) > 512 {
		meta.Model = meta.Model[:512]
	}

	return meta.Model, meta.Stream
}

func requestID(c *gin.Context) string {
	id := c.Writer.Header().Get("X-Request-ID")

	if id == "" {
		if v, ok := c.Get("request_id"); ok {
			id, _ = v.(string)
		}
	}

	if len(id) > 256 {
		id = id[:256]
	}

	return id
}

func ConversationArchive(
	a *Archive,
	identity IdentityFunc,
) gin.HandlerFunc {
	if a == nil {
		return func(c *gin.Context) {
			c.Next()
		}
	}

	return func(c *gin.Context) {
		req := c.Request

		if req.Method != http.MethodPost ||
			!conversationEndpoint(req.URL.Path) {
			c.Next()
			return
		}

		userID, keyID, ok := identity(c)

		if !ok || userID <= 0 || keyID <= 0 {
			c.Next()
			return
		}

		started := time.Now()

		body, requestTruncated := readAndRestore(req)

		original := c.Writer

		writer := &captureWriter{
			ResponseWriter: original,
		}

		c.Writer = writer

		defer func() {
			c.Writer = original
		}()

		c.Next()

		if writer.Status() != http.StatusOK {
			return
		}

		duration := time.Since(started)

		// 最后一次 Flush 优先于归档元数据提取和入队。
		if writer.Written() {
			writer.Flush()
		}

		model, stream := requestMetadata(body)

		contentType := writer.Header().Get("Content-Type")
		if strings.Contains(contentType, "text/event-stream") {
			stream = true
		}

		encoding := strings.TrimSpace(
			writer.Header().Get("Content-Encoding"),
		)

		// 无法直接脱敏的压缩响应不落盘。
		omitted := encoding != "" &&
			!strings.EqualFold(encoding, "identity")

		response := ""
		if !omitted {
			response = writer.buf.String()
		}

		a.Enqueue(&Record{
			TS:                started.UTC(),
			UserID:            userID,
			APIKeyID:          keyID,
			Model:             model,
			Endpoint:          req.URL.Path,
			RequestID:         requestID(c),
			Stream:            stream,
			Request:           string(body),
			Response:          response,
			Status:            writer.Status(),
			DurationMS:        duration.Milliseconds(),
			RequestTruncated:  requestTruncated,
			ResponseTruncated: writer.truncated,
			ResponseOmitted:   omitted,
		})
	}
}
