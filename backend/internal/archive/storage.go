package archive

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Storage interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
}

type LocalStorage struct {
	Root string
}

func validObjectKey(key string) bool {
	return strings.HasPrefix(key, "conversations/") &&
		strings.HasSuffix(key, ".jsonl.gz") &&
		path.Clean(key) == key &&
		!strings.Contains(key, "\\") &&
		!strings.Contains(key, "..")
}

func writeAtomic(filename string, data []byte) error {
	dir := filepath.Dir(filename)

	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, ".archive-*.tmp")
	if err != nil {
		return err
	}

	tmp := f.Name()

	defer func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}()

	if err := f.Chmod(0600); err != nil {
		return err
	}

	if _, err := io.Copy(f, bytes.NewReader(data)); err != nil {
		return err
	}

	if err := f.Sync(); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmp, filename); err != nil {
		return err
	}

	// Linux 上同步目录项，降低掉电后 rename 丢失风险。
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()

	return d.Sync()
}

func (s *LocalStorage) Put(
	ctx context.Context,
	key string,
	data []byte,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !validObjectKey(key) {
		return errors.New("archive: invalid object key")
	}

	filename := filepath.Join(
		s.Root,
		filepath.FromSlash(key),
	)

	return writeAtomic(filename, data)
}
