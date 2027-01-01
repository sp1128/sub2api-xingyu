package archive

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	archiveMaxObjectSize int64 = 64 << 20
	archiveMaxLineSize         = 64 << 20
	archiveDefaultPageSize     = 20
	archiveMaxPageSize         = 100
)

var (
	ErrArchiveDisabled = errors.New("conversation archive disabled")
	ErrNotFound        = errors.New("conversation archive entry not found")
	ErrObjectNotFound  = errors.New("conversation archive object not found")

	errInvalidObjectKey = errors.New("invalid conversation archive object key")
	errObjectTooLarge   = errors.New("conversation archive object exceeds size limit")
	errInvalidLineNo    = errors.New("invalid conversation archive line number")
	errLineNotFound     = errors.New("conversation archive line not found")
)

type IndexEntry struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	APIKeyID  int64     `json:"api_key_id"`
	UserEmail string    `json:"user_email"`
	Model     string    `json:"model"`
	Endpoint  string    `json:"endpoint"`
	ObjectKey string    `json:"object_key"`
	LineNo    int       `json:"line_no"`
	Bytes     int       `json:"bytes"`
	CreatedAt time.Time `json:"created_at"`
}

type ListFilter struct {
	UserID   int64
	Email    string
	Model    string
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

const archiveIndexColumns = `
	i.id,
	i.user_id,
	COALESCE(i.api_key_id, 0),
	COALESCE(u.email, ''),
	COALESCE(i.model, ''),
	COALESCE(i.endpoint, ''),
	i.object_key,
	i.line_no,
	i.bytes,
	i.created_at
`

const archiveIndexFrom = `
	FROM conversation_archive_index AS i
	LEFT JOIN users AS u ON u.id = i.user_id
`

type archiveRowScanner interface {
	Scan(dest ...any) error
}

func scanArchiveEntry(row archiveRowScanner) (*IndexEntry, error) {
	var entry IndexEntry

	err := row.Scan(
		&entry.ID,
		&entry.UserID,
		&entry.APIKeyID,
		&entry.UserEmail,
		&entry.Model,
		&entry.Endpoint,
		&entry.ObjectKey,
		&entry.LineNo,
		&entry.Bytes,
		&entry.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	return &entry, nil
}

func readArchiveObject(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, archiveMaxObjectSize+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > archiveMaxObjectSize {
		return nil, errObjectTooLarge
	}

	return data, nil
}

func (s LocalStorage) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !validObjectKey(key) {
		return nil, errInvalidObjectKey
	}

	if strings.TrimSpace(s.Root) == "" {
		return nil, errors.New("conversation archive local storage root is empty")
	}

	relativePath := filepath.FromSlash(key)
	if filepath.IsAbs(relativePath) {
		return nil, errInvalidObjectKey
	}

	cleanPath := filepath.Clean(relativePath)
	if cleanPath != relativePath ||
		cleanPath == "." ||
		cleanPath == ".." ||
		strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)) {
		return nil, errInvalidObjectKey
	}

	filename := filepath.Join(s.Root, cleanPath)

	file, err := os.Open(filename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("open conversation archive object: %w", err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat conversation archive object: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, errors.New("conversation archive object is not a regular file")
	}

	if info.Size() > archiveMaxObjectSize {
		return nil, errObjectTooLarge
	}

	data, err := readArchiveObject(file)
	if err != nil {
		return nil, fmt.Errorf("read conversation archive object: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return data, nil
}

// R2Storage 的字段声明未随需求提供。
// 此处使用 endpoint、bucket、client 字段，并采用与 S3 兼容的 path-style URL。
// 如果现有 Put 使用不同的字段名或 URL 构造方式，需与现有 Put 保持一致。
func (s *R2Storage) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !validObjectKey(key) {
		return nil, errInvalidObjectKey
	}

	if s == nil {
		return nil, ErrArchiveDisabled
	}

	endpoint := strings.TrimRight(fmt.Sprint(s.endpoint), "/")
	if endpoint == "" {
		return nil, errors.New("conversation archive R2 endpoint is empty")
	}

	objectURL, err := url.JoinPath(endpoint, s.bucket, key)
	if err != nil {
		return nil, fmt.Errorf("build conversation archive R2 URL: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		objectURL,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create conversation archive R2 request: %w", err)
	}

	req.Header.Set("Accept-Encoding", "identity")

	payloadHash := sha256Hex(nil)
	s.sign(req, payloadHash, time.Now().UTC())

	baseClient := s.client
	if baseClient == nil {
		baseClient = http.DefaultClient
	}

	client := &http.Client{
		Transport: baseClient.Transport,
		Timeout:   baseClient.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	if client.Timeout <= 0 {
		client.Timeout = 60 * time.Second
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get conversation archive R2 object: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrObjectNotFound
	default:
		return nil, fmt.Errorf(
			"get conversation archive R2 object: HTTP status %d",
			resp.StatusCode,
		)
	}

	if resp.ContentLength > archiveMaxObjectSize {
		return nil, errObjectTooLarge
	}

	data, err := readArchiveObject(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read conversation archive R2 object: %w", err)
	}

	return data, nil
}

func (a *Archive) getArchiveObject(
	ctx context.Context,
	key string,
) ([]byte, error) {
	if a == nil || a.store == nil {
		return nil, ErrArchiveDisabled
	}

	if !validObjectKey(key) {
		return nil, errInvalidObjectKey
	}

	data, err := a.store.Get(ctx, key)
	if err == nil {
		return data, nil
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	if _, ok := a.store.(*R2Storage); !ok {
		return nil, err
	}

	if strings.TrimSpace(a.dir) == "" {
		return nil, err
	}

	local := LocalStorage{Root: a.dir}

	localData, localErr := local.Get(ctx, key)
	if localErr == nil {
		return localData, nil
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	if errors.Is(localErr, ErrObjectNotFound) {
		return nil, err
	}

	if errors.Is(err, ErrObjectNotFound) {
		return nil, fmt.Errorf(
			"read staged conversation archive object: %w",
			localErr,
		)
	}

	return nil, fmt.Errorf(
		"read conversation archive object from R2: %v; local fallback: %w",
		err,
		localErr,
	)
}

func normalizeArchivePagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}

	if pageSize < 1 {
		pageSize = archiveDefaultPageSize
	}

	if pageSize > archiveMaxPageSize {
		pageSize = archiveMaxPageSize
	}

	return page, pageSize
}

func escapeArchiveLike(value string) string {
	return strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	).Replace(value)
}

func buildArchiveWhere(filter ListFilter) (string, []any) {
	conditions := make([]string, 0, 5)
	args := make([]any, 0, 5)

	if filter.UserID > 0 {
		args = append(args, filter.UserID)
		conditions = append(
			conditions,
			fmt.Sprintf("i.user_id = $%d", len(args)),
		)
	}

	if email := strings.TrimSpace(filter.Email); email != "" {
		args = append(args, "%"+escapeArchiveLike(email)+"%")
		conditions = append(
			conditions,
			fmt.Sprintf(`u.email ILIKE $%d ESCAPE E'\\'`, len(args)),
		)
	}

	if model := strings.TrimSpace(filter.Model); model != "" {
		args = append(args, "%"+escapeArchiveLike(model)+"%")
		conditions = append(
			conditions,
			fmt.Sprintf(`i.model ILIKE $%d ESCAPE E'\\'`, len(args)),
		)
	}

	if filter.From != nil {
		args = append(args, filter.From.UTC())
		conditions = append(
			conditions,
			fmt.Sprintf("i.created_at >= $%d", len(args)),
		)
	}

	if filter.To != nil {
		args = append(args, filter.To.UTC())
		conditions = append(
			conditions,
			fmt.Sprintf("i.created_at < $%d", len(args)),
		)
	}

	if len(conditions) == 0 {
		return "", args
	}

	return " WHERE " + strings.Join(conditions, " AND "), args
}

func (a *Archive) List(
	ctx context.Context,
	filter ListFilter,
) ([]IndexEntry, int64, error) {
	if a == nil || a.db == nil {
		return nil, 0, ErrArchiveDisabled
	}

	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	page, pageSize := normalizeArchivePagination(
		filter.Page,
		filter.PageSize,
	)

	where, args := buildArchiveWhere(filter)

	countQuery := "SELECT COUNT(*) " + archiveIndexFrom + where

	var total int64
	if err := a.db.QueryRowContext(
		ctx,
		countQuery,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf(
			"count conversation archive entries: %w",
			err,
		)
	}

	entries := make([]IndexEntry, 0, pageSize)
	if total == 0 {
		return entries, 0, nil
	}

	pageIndex := int64(page - 1)
	limit := int64(pageSize)

	if pageIndex > (total-1)/limit {
		return entries, total, nil
	}

	offset := pageIndex * limit

	listQuery := "SELECT " + archiveIndexColumns +
		archiveIndexFrom +
		where +
		" ORDER BY i.created_at DESC, i.id DESC" +
		fmt.Sprintf(
			" LIMIT $%d OFFSET $%d",
			len(args)+1,
			len(args)+2,
		)

	listArgs := make([]any, 0, len(args)+2)
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, limit, offset)

	rows, err := a.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf(
			"list conversation archive entries: %w",
			err,
		)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		entry, err := scanArchiveEntry(rows)
		if err != nil {
			return nil, 0, fmt.Errorf(
				"scan conversation archive entry: %w",
				err,
			)
		}

		entries = append(entries, *entry)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf(
			"iterate conversation archive entries: %w",
			err,
		)
	}

	return entries, total, nil
}

// readArchiveRecord 按从 1 开始的物理行号读取 gzip JSONL。
// 空行同样占用一个物理行号，不跳过、不重新编号。
func readArchiveRecord(
	ctx context.Context,
	data []byte,
	lineNo int,
) (*Record, error) {
	if lineNo < 1 {
		return nil, errInvalidLineNo
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if int64(len(data)) > archiveMaxObjectSize {
		return nil, errObjectTooLarge
	}

	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf(
			"open conversation archive gzip stream: %w",
			err,
		)
	}
	defer func() { _ = reader.Close() }()

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), archiveMaxLineSize)

	currentLine := 0

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		currentLine++
		if currentLine != lineNo {
			continue
		}

		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || bytes.Equal(line, []byte("null")) {
			return nil, fmt.Errorf(
				"empty conversation archive record at line %d",
				lineNo,
			)
		}

		var record Record
		if err := json.Unmarshal(line, &record); err != nil {
			return nil, fmt.Errorf(
				"decode conversation archive record at line %d: %w",
				lineNo,
				err,
			)
		}

		return &record, nil
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf(
			"scan conversation archive gzip stream: %w",
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return nil, fmt.Errorf(
		"%w: line %d",
		errLineNotFound,
		lineNo,
	)
}

func (a *Archive) Detail(
	ctx context.Context,
	id int64,
) (*IndexEntry, *Record, error) {
	if a == nil || a.db == nil || a.store == nil {
		return nil, nil, ErrArchiveDisabled
	}

	if id <= 0 {
		return nil, nil, ErrNotFound
	}

	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	query := "SELECT " + archiveIndexColumns +
		archiveIndexFrom +
		" WHERE i.id = $1"

	entry, err := scanArchiveEntry(
		a.db.QueryRowContext(ctx, query, id),
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNotFound
		}

		return nil, nil, fmt.Errorf(
			"query conversation archive entry: %w",
			err,
		)
	}

	data, err := a.getArchiveObject(ctx, entry.ObjectKey)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"get conversation archive object for entry %d: %w",
			entry.ID,
			err,
		)
	}

	record, err := readArchiveRecord(ctx, data, entry.LineNo)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"read conversation archive entry %d: %w",
			entry.ID,
			err,
		)
	}

	return entry, record, nil
}

