package archive

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

type indexRow struct {
	TS       time.Time `json:"ts"`
	UserID   int64     `json:"user_id"`
	APIKeyID int64     `json:"api_key_id"`
	Model    string    `json:"model"`
	Endpoint string    `json:"endpoint"`
	LineNo   int       `json:"-"`
	Bytes    int       `json:"-"`
}

func encodeBatch(records []*Record) ([]byte, error) {
	var out bytes.Buffer

	zw, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}

	enc := json.NewEncoder(zw)
	enc.SetEscapeHTML(false)

	for _, r := range records {
		sanitizeRecord(r)

		if err := enc.Encode(r); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// 从脱敏后的 gzip 重新生成索引。
// 不需要额外保存包含用户信息的 sidecar 文件。
func decodeIndex(data []byte) ([]indexRow, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	scanner := bufio.NewScanner(zr)

	// JSON 转义可能使单条记录显著大于原始请求和响应。
	scanner.Buffer(make([]byte, 64<<10), 64<<20)

	rows := make([]indexRow, 0, batchSize)

	for scanner.Scan() {
		line := scanner.Bytes()

		var row indexRow

		if err := json.Unmarshal(line, &row); err != nil {
			return nil, err
		}

		row.LineNo = len(rows) + 1

		// 未压缩的 JSONL 单行字节数，包含换行符。
		row.Bytes = len(line) + 1

		rows = append(rows, row)

		if len(rows) > batchSize {
			return nil, errors.New("archive: oversized batch")
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return nil, io.ErrUnexpectedEOF
	}

	return rows, nil
}

func (a *Archive) insertIndex(
	ctx context.Context,
	key string,
	rows []indexRow,
) error {
	if a.db == nil || len(rows) == 0 {
		return nil
	}

	var query strings.Builder

	query.WriteString(`
INSERT INTO conversation_archive_index
(user_id, api_key_id, model, endpoint,
 object_key, line_no, bytes, created_at)
VALUES `)

	args := make([]any, 0, len(rows)*8)

	for i, row := range rows {
		if i > 0 {
			query.WriteByte(',')
		}

		n := i * 8

		fmt.Fprintf(
			&query,
			"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			n+1, n+2, n+3, n+4,
			n+5, n+6, n+7, n+8,
		)

		args = append(
			args,
			row.UserID,
			row.APIKeyID,
			strings.ReplaceAll(row.Model, "\x00", ""),
			row.Endpoint,
			key,
			row.LineNo,
			row.Bytes,
			row.TS,
		)
	}

	query.WriteString(`
ON CONFLICT (object_key, line_no) DO NOTHING`)

	_, err := a.db.ExecContext(ctx, query.String(), args...)

	return err
}
