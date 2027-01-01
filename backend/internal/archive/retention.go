package archive

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"
)

func cleanupDateDirs(root string, cutoff time.Time) error {
	entries, err := os.ReadDir(root)

	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		day, err := time.Parse("2006-01-02", entry.Name())
		if err != nil {
			continue
		}

		// 整个 UTC 日期目录全部过期后才删除。
		if day.AddDate(0, 0, 1).After(cutoff) {
			continue
		}

		filename := filepath.Join(root, entry.Name())

		if err := os.RemoveAll(filename); err != nil {
			return err
		}
	}

	return nil
}

func (a *Archive) cleanup() {
	cutoff := time.Now().UTC().AddDate(0, 0, -a.retention)

	roots := []string{
		filepath.Join(a.dir, "conversations"),
		filepath.Join(a.dir, ".pending", "conversations"),
	}

	for _, root := range roots {
		if err := cleanupDateDirs(root, cutoff); err != nil {
			log.Printf("archive: local cleanup failed: %v", err)
		}
	}

	// Cloudflare R2 由 Bucket Lifecycle Rule 负责删除：
	// Prefix: conversations/
	// Expire objects after: 180 days（与配置一致）
	//
	// 生命周期通常按照对象上传时间计时，而不是记录产生时间。
	// 如要求按消息创建时间严格删除，应另外实现远端删除任务。

	if a.db == nil {
		return
	}

	ctx, cancel := context.WithTimeout(
		a.ctx,
		30*time.Second,
	)
	defer cancel()

	const query = `
DELETE FROM conversation_archive_index
WHERE id IN (
	SELECT id
	FROM conversation_archive_index
	WHERE created_at < $1
	ORDER BY created_at
	LIMIT 10000
)`

	for {
		result, err := a.db.ExecContext(ctx, query, cutoff)
		if err != nil {
			log.Printf("archive: index cleanup failed: %v", err)
			return
		}

		n, err := result.RowsAffected()
		if err != nil || n < 10000 {
			return
		}
	}
}
