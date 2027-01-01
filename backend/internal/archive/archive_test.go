package archive

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRedact(t *testing.T) {
	tests := []struct {
		name  string
		input string
		deny  string
	}{
		{
			"sk",
			"my secret is sk-abcdef123456789",
			"abcdef123456789",
		},
		{
			"bearer",
			"Bearer abc.def.123456",
			"abc.def.123456",
		},
		{
			"password",
			`{"password":"my secret password"}`,
			"my secret password",
		},
		{
			"api_key",
			`{"api_key":"private123"}`,
			"private123",
		},
		{
			"nested",
			`{"user":{"password":"nested-secret"}}`,
			"nested-secret",
		},
		{
			"authorization",
			`{"Authorization":"Basic abc123456789"}`,
			"abc123456789",
		},
		{
			"plain_auth",
			"Authorization: Basic abcdefghi",
			"abcdefghi",
		},
		{
			"sse",
			"data: {\"text\":\"Bearer abc123xyz\"}\n\n",
			"abc123xyz",
		},
		{
			"partial_json",
			`{"password":"truncated-secret`,
			"truncated-secret",
		},
		{
			"numeric_password",
			`{"password":123456789}`,
			"123456789",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := Redact(tc.input)

			if strings.Contains(out, tc.deny) {
				t.Fatalf("secret remains: %q", out)
			}

			if !strings.Contains(out, redacted) {
				t.Fatalf("missing redaction marker: %q", out)
			}
		})
	}
}

func TestGzipJSONL(t *testing.T) {
	now := time.Now().UTC()

	records := []*Record{
		{
			TS:       now,
			UserID:   11,
			APIKeyID: 22,
			Model:    "demo-model",
			Endpoint: "/v1/messages",
			Request:  `{"api_key":"secret001","text":"hello"}`,
			Response: `{"text":"world"}`,
			Status:   200,
		},
		{
			TS:       now,
			UserID:   33,
			APIKeyID: 44,
			Model:    "demo-model-2",
			Endpoint: "/v1/responses",
			Request:  `{"input":"hello"}`,
			Response: "data: {\"text\":\"ok\"}\n\n",
			Status:   200,
			Stream:   true,
		},
	}

	data, err := encodeBatch(records)
	if err != nil {
		t.Fatal(err)
	}

	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	scanner := bufio.NewScanner(zr)

	count := 0

	for scanner.Scan() {
		line := scanner.Bytes()

		if bytes.Contains(line, []byte("secret001")) {
			t.Fatal("unredacted data persisted")
		}

		var record Record

		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}

		if record.Status != 200 {
			t.Fatalf("unexpected status: %d", record.Status)
		}

		count++
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatalf("expected 2 lines, got %d", count)
	}

	rows, err := decodeIndex(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 2 ||
		rows[0].LineNo != 1 ||
		rows[1].LineNo != 2 ||
		rows[1].UserID != 33 ||
		rows[0].Bytes <= 0 {
		t.Fatalf("bad index rows: %+v", rows)
	}
}

func TestQueueFullDrops(t *testing.T) {
	a := &Archive{
		queue: make(chan *Record, 1),
	}

	if !a.Enqueue(&Record{Request: "first"}) {
		t.Fatal("first enqueue failed")
	}

	done := make(chan bool, 1)

	go func() {
		done <- a.Enqueue(&Record{Request: "second"})
	}()

	select {
	case accepted := <-done:
		if accepted {
			t.Fatal("full queue accepted record")
		}

	case <-time.After(time.Second):
		t.Fatal("enqueue blocked")
	}

	stats := a.Stats()

	if stats.Accepted != 1 || stats.Dropped != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func testIdentity(
	c *gin.Context,
) (int64, int64, bool) {
	return 100, 200, true
}

func TestMiddlewareSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)

	a := &Archive{
		queue: make(chan *Record, 8),
	}

	router := gin.New()

	router.Use(ConversationArchive(a, testIdentity))

	first := "data: {\"text\":\"hello\"}\n\n"
	second := "data: [DONE]\n\n"

	input := `{"model":"demo","stream":true}`

	recorder := httptest.NewRecorder()

	router.POST("/v1/messages", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Fatal(err)
		}

		if string(body) != input {
			t.Fatalf("request not restored: %q", body)
		}

		c.Header("Content-Type", "text/event-stream")
		c.Header("X-Request-ID", "req-123")
		c.Status(http.StatusOK)

		_, _ = c.Writer.Write([]byte(first))
		c.Writer.Flush()

		if !recorder.Flushed {
			t.Fatal("flush was not forwarded")
		}

		if recorder.Body.String() != first {
			t.Fatal("first SSE event was buffered")
		}

		_, _ = c.Writer.WriteString(second)
		c.Writer.Flush()
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/messages",
		strings.NewReader(input),
	)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer never-store-header")

	router.ServeHTTP(recorder, req)

	if recorder.Code != 200 {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	if recorder.Body.String() != first+second {
		t.Fatalf("response changed: %q", recorder.Body.String())
	}

	select {
	case record := <-a.queue:
		if record.Request != input ||
			record.Response != first+second ||
			record.Model != "demo" ||
			record.UserID != 100 ||
			record.APIKeyID != 200 ||
			record.RequestID != "req-123" ||
			!record.Stream {
			t.Fatalf("bad archive record: %+v", record)
		}

		if strings.Contains(record.Request, "never-store-header") {
			t.Fatal("request header was captured")
		}

	default:
		t.Fatal("missing archive record")
	}
}

func TestMiddlewareSkipsNon200(t *testing.T) {
	gin.SetMode(gin.TestMode)

	a := &Archive{
		queue: make(chan *Record, 4),
	}

	router := gin.New()

	router.Use(ConversationArchive(a, testIdentity))

	router.POST("/responses", func(c *gin.Context) {
		c.JSON(429, gin.H{"error": "rate limited"})
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/responses",
		strings.NewReader(`{}`),
	)

	router.ServeHTTP(httptest.NewRecorder(), req)

	if len(a.queue) != 0 {
		t.Fatal("non-200 response archived")
	}
}

func TestResponseTruncation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	a := &Archive{
		queue: make(chan *Record, 4),
	}

	router := gin.New()
	router.Use(ConversationArchive(a, testIdentity))

	payload := strings.Repeat("x", maxCaptureBytes+256)

	router.POST("/responses", func(c *gin.Context) {
		_, _ = c.Writer.WriteString(payload)
	})

	rec := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodPost,
		"/responses",
		strings.NewReader(`{"model":"test"}`),
	)

	router.ServeHTTP(rec, req)

	if rec.Body.Len() != len(payload) {
		t.Fatal("client response was truncated")
	}

	record := <-a.queue

	if !record.ResponseTruncated ||
		len(record.Response) != maxCaptureBytes {
		t.Fatal("archive response cap not applied")
	}
}

func TestRequestTruncationAndRestore(t *testing.T) {
	input := strings.Repeat("a", maxCaptureBytes+1024)

	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/messages",
		strings.NewReader(input),
	)

	captured, truncated := readAndRestore(req)

	if !truncated || len(captured) != maxCaptureBytes {
		t.Fatal("request capture cap not applied")
	}

	full, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}

	if string(full) != input {
		t.Fatal("full request not restored")
	}
}

func TestPendingRecoveryLocal(t *testing.T) {
	root := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a := &Archive{
		dir:    root,
		ctx:    ctx,
		store:  &LocalStorage{Root: root},
		upload: make(chan string, 1),
	}

	day := time.Now().UTC().Format("2006-01-02")

	records := []*Record{
		{
			TS:       time.Now().UTC(),
			UserID:   1,
			APIKeyID: 2,
			Endpoint: "/responses",
			Request:  `{"password":"do-not-store"}`,
			Response: `{"ok":true}`,
			Status:   200,
		},
	}

	if err := a.spoolBatch(day, records); err != nil {
		t.Fatal(err)
	}

	key := <-a.upload

	if _, err := os.Stat(a.pendingPath(key)); err != nil {
		t.Fatal(err)
	}

	a.scanPending()

	if _, err := os.Stat(a.pendingPath(key)); !os.IsNotExist(err) {
		t.Fatal("pending file not removed")
	}

	data, err := os.ReadFile(
		filepath.Join(root, filepath.FromSlash(key)),
	)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := decodeIndex(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 1 || rows[0].UserID != 1 {
		t.Fatal("bad recovered archive")
	}
}

func TestRetentionCleanup(t *testing.T) {
	root := t.TempDir()

	oldDir := filepath.Join(root, "2020-01-01")
	newDir := filepath.Join(root, "2026-12-31")
	otherDir := filepath.Join(root, "unrelated")

	for _, dir := range []string{oldDir, newDir, otherDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	cutoff := time.Date(
		2026, 7, 1, 0, 0, 0, 0, time.UTC,
	)

	if err := cleanupDateDirs(root, cutoff); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatal("old directory not removed")
	}

	for _, dir := range []string{newDir, otherDir} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatal(err)
		}
	}
}
