package archive

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeQueryTestGzip(t *testing.T, content string) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)

	if _, err := writer.Write([]byte(content)); err != nil {
		t.Fatalf("write gzip data: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}

	return buffer.Bytes()
}

func makeQueryTestRecord(
	t *testing.T,
	requestID string,
	model string,
) string {
	t.Helper()

	data, err := json.Marshal(map[string]any{
		"user_id":    101,
		"api_key_id": 202,
		"request_id": requestID,
		"model":      model,
		"endpoint":   "/v1/chat/completions",
		"stream":     false,
		"status":     200,
	})
	if err != nil {
		t.Fatalf("marshal test record: %v", err)
	}

	return string(data)
}

func queryTestRecordField(
	t *testing.T,
	record *Record,
	field string,
) string {
	t.Helper()

	if record == nil {
		t.Fatal("record is nil")
	}

	data, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal archive record: %v", err)
	}

	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode archive record: %v", err)
	}

	raw, ok := decoded[field]
	if !ok {
		t.Fatalf("record field %q is missing", field)
	}

	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode record field %q: %v", field, err)
	}

	return value
}

func TestReadArchiveRecord(t *testing.T) {
	lines := []string{
		makeQueryTestRecord(t, "req-001", "model-a"),
		makeQueryTestRecord(t, "req-002", "model-b"),
		makeQueryTestRecord(t, "req-003", "model-c"),
	}

	data := makeQueryTestGzip(t, strings.Join(lines, "\n")+"\n")

	tests := []struct {
		name      string
		lineNo    int
		requestID string
		model     string
	}{
		{
			name:      "first_line",
			lineNo:    1,
			requestID: "req-001",
			model:     "model-a",
		},
		{
			name:      "middle_line",
			lineNo:    2,
			requestID: "req-002",
			model:     "model-b",
		},
		{
			name:      "last_line",
			lineNo:    3,
			requestID: "req-003",
			model:     "model-c",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record, err := readArchiveRecord(
				context.Background(),
				data,
				tt.lineNo,
			)
			if err != nil {
				t.Fatalf("readArchiveRecord: %v", err)
			}

			if got := queryTestRecordField(t, record, "request_id"); got != tt.requestID {
				t.Errorf("request_id = %q, want %q", got, tt.requestID)
			}

			if got := queryTestRecordField(t, record, "model"); got != tt.model {
				t.Errorf("model = %q, want %q", got, tt.model)
			}
		})
	}
}

func TestReadArchiveRecordWithoutTrailingNewline(t *testing.T) {
	content := strings.Join([]string{
		makeQueryTestRecord(t, "req-001", "model-a"),
		makeQueryTestRecord(t, "req-002", "model-b"),
	}, "\n")

	data := makeQueryTestGzip(t, content)

	record, err := readArchiveRecord(context.Background(), data, 2)
	if err != nil {
		t.Fatalf("readArchiveRecord: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != "req-002" {
		t.Fatalf("request_id = %q, want req-002", got)
	}
}

func TestReadArchiveRecordCRLF(t *testing.T) {
	content := strings.Join([]string{
		makeQueryTestRecord(t, "req-001", "model-a"),
		makeQueryTestRecord(t, "req-002", "model-b"),
	}, "\r\n") + "\r\n"

	data := makeQueryTestGzip(t, content)

	record, err := readArchiveRecord(context.Background(), data, 2)
	if err != nil {
		t.Fatalf("readArchiveRecord: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != "req-002" {
		t.Fatalf("request_id = %q, want req-002", got)
	}
}

func TestReadArchiveRecordLargeLine(t *testing.T) {
	largeRequestID := strings.Repeat("a", 256*1024)

	content := strings.Join([]string{
		makeQueryTestRecord(t, "req-001", "model-a"),
		makeQueryTestRecord(t, largeRequestID, "model-b"),
		makeQueryTestRecord(t, "req-003", "model-c"),
	}, "\n") + "\n"

	data := makeQueryTestGzip(t, content)

	record, err := readArchiveRecord(context.Background(), data, 2)
	if err != nil {
		t.Fatalf("read large archive line: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != largeRequestID {
		t.Fatalf(
			"large request_id length = %d, want %d",
			len(got),
			len(largeRequestID),
		)
	}

	record, err = readArchiveRecord(context.Background(), data, 3)
	if err != nil {
		t.Fatalf("read line after large archive line: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != "req-003" {
		t.Fatalf("request_id = %q, want req-003", got)
	}
}

func TestReadArchiveRecordPhysicalLineNumbers(t *testing.T) {
	content := makeQueryTestRecord(t, "req-001", "model-a") +
		"\n\n" +
		makeQueryTestRecord(t, "req-003", "model-c") +
		"\n"

	data := makeQueryTestGzip(t, content)

	record, err := readArchiveRecord(context.Background(), data, 2)
	if err == nil {
		t.Fatal("expected empty physical line to return an error")
	}
	if record != nil {
		t.Fatal("expected nil record for empty physical line")
	}

	record, err = readArchiveRecord(context.Background(), data, 3)
	if err != nil {
		t.Fatalf("read physical line 3: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != "req-003" {
		t.Fatalf("request_id = %q, want req-003", got)
	}
}

func TestReadArchiveRecordInvalidLineNumber(t *testing.T) {
	data := makeQueryTestGzip(
		t,
		makeQueryTestRecord(t, "req-001", "model-a")+"\n",
	)

	for _, lineNo := range []int{-100, -1, 0} {
		record, err := readArchiveRecord(
			context.Background(),
			data,
			lineNo,
		)

		if !errors.Is(err, errInvalidLineNo) {
			t.Errorf(
				"lineNo=%d error=%v, want errInvalidLineNo",
				lineNo,
				err,
			)
		}

		if record != nil {
			t.Errorf("lineNo=%d returned non-nil record", lineNo)
		}
	}
}

func TestReadArchiveRecordMissingLine(t *testing.T) {
	data := makeQueryTestGzip(
		t,
		makeQueryTestRecord(t, "req-001", "model-a")+"\n",
	)

	for _, lineNo := range []int{2, 3, 1000} {
		record, err := readArchiveRecord(
			context.Background(),
			data,
			lineNo,
		)

		if !errors.Is(err, errLineNotFound) {
			t.Errorf(
				"lineNo=%d error=%v, want errLineNotFound",
				lineNo,
				err,
			)
		}

		if record != nil {
			t.Errorf("lineNo=%d returned non-nil record", lineNo)
		}
	}
}

func TestReadArchiveRecordEmptyGzip(t *testing.T) {
	data := makeQueryTestGzip(t, "")

	record, err := readArchiveRecord(context.Background(), data, 1)
	if !errors.Is(err, errLineNotFound) {
		t.Fatalf("error = %v, want errLineNotFound", err)
	}

	if record != nil {
		t.Fatal("expected nil record")
	}
}

func TestReadArchiveRecordInvalidGzip(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "nil",
			data: nil,
		},
		{
			name: "empty",
			data: []byte{},
		},
		{
			name: "plain_text",
			data: []byte("not a gzip stream"),
		},
		{
			name: "truncated_header",
			data: []byte{0x1f, 0x8b, 0x08},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record, err := readArchiveRecord(
				context.Background(),
				tt.data,
				1,
			)

			if err == nil {
				t.Fatal("expected invalid gzip error")
			}

			if record != nil {
				t.Fatal("expected nil record")
			}
		})
	}
}

func TestReadArchiveRecordInvalidJSON(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "malformed_json",
			content: `{"request_id":`,
		},
		{
			name:    "plain_text",
			content: "invalid json",
		},
		{
			name:    "empty_line",
			content: "",
		},
		{
			name:    "whitespace_only",
			content: "  \t ",
		},
		{
			name:    "null",
			content: "null",
		},
		{
			name:    "array",
			content: "[]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := makeQueryTestGzip(t, tt.content+"\n")

			record, err := readArchiveRecord(
				context.Background(),
				data,
				1,
			)

			if err == nil {
				t.Fatal("expected invalid record error")
			}

			if record != nil {
				t.Fatal("expected nil record")
			}
		})
	}
}

func TestReadArchiveRecordSkipsUnrelatedInvalidJSON(t *testing.T) {
	content := "{invalid json}\n" +
		makeQueryTestRecord(t, "req-002", "model-b") +
		"\n"

	data := makeQueryTestGzip(t, content)

	record, err := readArchiveRecord(context.Background(), data, 2)
	if err != nil {
		t.Fatalf("readArchiveRecord: %v", err)
	}

	if got := queryTestRecordField(t, record, "request_id"); got != "req-002" {
		t.Fatalf("request_id = %q, want req-002", got)
	}
}

func TestReadArchiveRecordCanceledContext(t *testing.T) {
	data := makeQueryTestGzip(
		t,
		makeQueryTestRecord(t, "req-001", "model-a")+"\n",
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	record, err := readArchiveRecord(ctx, data, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if record != nil {
		t.Fatal("expected nil record")
	}
}

func TestLocalStorageGet(t *testing.T) {
	root := t.TempDir()
	store := LocalStorage{Root: root}

	key := "conversations/test.jsonl.gz"

	expected := makeQueryTestGzip(
		t,
		makeQueryTestRecord(t, "req-local-001", "model-local")+"\n",
	)

	filename := filepath.Join(root, filepath.FromSlash(key))

	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatalf("create object directory: %v", err)
	}

	if err := os.WriteFile(filename, expected, 0o600); err != nil {
		t.Fatalf("write test object: %v", err)
	}

	got, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("LocalStorage.Get: %v", err)
	}

	if !bytes.Equal(got, expected) {
		t.Fatalf(
			"object mismatch: got %d bytes, want %d bytes",
			len(got),
			len(expected),
		)
	}

	record, err := readArchiveRecord(context.Background(), got, 1)
	if err != nil {
		t.Fatalf("read local archive record: %v", err)
	}

	if gotID := queryTestRecordField(t, record, "request_id"); gotID != "req-local-001" {
		t.Fatalf("request_id = %q, want req-local-001", gotID)
	}
}

func TestLocalStorageGetNotFound(t *testing.T) {
	store := LocalStorage{Root: t.TempDir()}

	data, err := store.Get(
		context.Background(),
		"conversations/missing.jsonl.gz",
	)

	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("error = %v, want ErrObjectNotFound", err)
	}

	if data != nil {
		t.Fatal("expected nil data")
	}
}

func TestLocalStorageGetEmptyFile(t *testing.T) {
	root := t.TempDir()
	store := LocalStorage{Root: root}

	key := "conversations/empty.jsonl.gz"
	filename := filepath.Join(root, filepath.FromSlash(key))

	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatalf("create object directory: %v", err)
	}

	if err := os.WriteFile(filename, nil, 0o600); err != nil {
		t.Fatalf("create empty object: %v", err)
	}

	data, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("LocalStorage.Get: %v", err)
	}

	if len(data) != 0 {
		t.Fatalf("got %d bytes, want 0", len(data))
	}
}

func TestLocalStorageGetRejectsDirectory(t *testing.T) {
	root := t.TempDir()
	store := LocalStorage{Root: root}

	key := "conversations/directory.jsonl.gz"
	filename := filepath.Join(root, filepath.FromSlash(key))

	if err := os.MkdirAll(filename, 0o700); err != nil {
		t.Fatalf("create test directory: %v", err)
	}

	data, err := store.Get(context.Background(), key)
	if err == nil {
		t.Fatal("expected directory read to fail")
	}

	if data != nil {
		t.Fatal("expected nil data")
	}
}

func TestLocalStorageGetRejectsOversizedObject(t *testing.T) {
	root := t.TempDir()
	store := LocalStorage{Root: root}

	key := "conversations/oversized.jsonl.gz"
	filename := filepath.Join(root, filepath.FromSlash(key))

	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatalf("create object directory: %v", err)
	}

	file, err := os.Create(filename)
	if err != nil {
		t.Fatalf("create oversized object: %v", err)
	}

	if err := file.Truncate(archiveMaxObjectSize + 1); err != nil {
		_ = file.Close()
		t.Fatalf("truncate oversized object: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("close oversized object: %v", err)
	}

	data, err := store.Get(context.Background(), key)
	if !errors.Is(err, errObjectTooLarge) {
		t.Fatalf("error = %v, want errObjectTooLarge", err)
	}

	if data != nil {
		t.Fatal("expected nil data")
	}
}

func TestLocalStorageGetCanceledContext(t *testing.T) {
	store := LocalStorage{Root: t.TempDir()}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	data, err := store.Get(ctx, "conversations/test.jsonl.gz")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if data != nil {
		t.Fatal("expected nil data")
	}
}

func TestLocalStorageGetRejectsEmptyRoot(t *testing.T) {
	store := LocalStorage{}

	data, err := store.Get(
		context.Background(),
		"conversations/test.jsonl.gz",
	)
	if err == nil {
		t.Fatal("expected empty storage root to be rejected")
	}

	if data != nil {
		t.Fatal("expected nil data")
	}
}

func TestValidObjectKeyQueryValidKeys(t *testing.T) {
	keys := []string{
		"conversations/test.jsonl.gz",
		"conversations/archive-001.jsonl.gz",
		"conversations/20260101.jsonl.gz",
	}

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			if !validObjectKey(key) {
				t.Fatalf("validObjectKey(%q) = false, want true", key)
			}
		})
	}
}

func TestValidObjectKeyQueryRejectsTraversal(t *testing.T) {
	keys := []string{
		"",
		".",
		"..",
		"../outside.jsonl.gz",
		"../../outside.jsonl.gz",
		"/conversations/test.jsonl.gz",
		"/tmp/outside.jsonl.gz",
		"conversations/../outside.jsonl.gz",
		"conversations/../../outside.jsonl.gz",
		"conversations/2026/../../../outside.jsonl.gz",
		"conversations/2026/../outside.jsonl.gz",
		"conversations/../../etc/passwd",
		`conversations/..\outside.jsonl.gz`,
		`conversations/..\..\outside.jsonl.gz`,
		`conversations\..\outside.jsonl.gz`,
		`C:\conversations\outside.jsonl.gz`,
		"other/test.jsonl.gz",
		"conversations/test.json",
		"conversations/test.jsonl",
		"conversations/test.gz",
		"conversations/test.jsonl.gz.bak",
		"conversations/",
	}

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			if validObjectKey(key) {
				t.Errorf("validObjectKey(%q) = true, want false", key)
			}
		})
	}
}

func TestLocalStorageGetRejectsTraversal(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "archive")

	if err := os.MkdirAll(
		filepath.Join(root, "conversations"),
		0o700,
	); err != nil {
		t.Fatalf("create archive directory: %v", err)
	}

	secret := []byte("outside-storage-root")

	outsideFile := filepath.Join(parent, "outside.jsonl.gz")
	if err := os.WriteFile(outsideFile, secret, 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	rootFile := filepath.Join(root, "outside.jsonl.gz")
	if err := os.WriteFile(rootFile, secret, 0o600); err != nil {
		t.Fatalf("write root file: %v", err)
	}

	store := LocalStorage{Root: root}

	keys := []string{
		"../outside.jsonl.gz",
		"conversations/../outside.jsonl.gz",
		"conversations/../../outside.jsonl.gz",
		"conversations/nested/../../../outside.jsonl.gz",
		`conversations/..\outside.jsonl.gz`,
		`conversations/..\..\outside.jsonl.gz`,
		filepath.ToSlash(outsideFile),
	}

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			data, err := store.Get(context.Background(), key)

			if err == nil {
				t.Fatalf("expected traversal key %q to be rejected", key)
			}

			if !errors.Is(err, errInvalidObjectKey) {
				t.Errorf(
					"key %q error = %v, want errInvalidObjectKey",
					key,
					err,
				)
			}

			if data != nil {
				t.Fatalf("key %q unexpectedly returned data", key)
			}
		})
	}
}
