package archive

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func newObjectKey(day string) (string, error) {
	var id [16]byte

	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"conversations/%s/%d-%s.jsonl.gz",
		day,
		time.Now().UTC().UnixMilli(),
		hex.EncodeToString(id[:]),
	), nil
}

func (a *Archive) pendingPath(key string) string {
	return filepath.Join(
		a.dir,
		".pending",
		filepath.FromSlash(key),
	)
}

func (a *Archive) spoolBatch(
	day string,
	records []*Record,
) error {
	key, err := newObjectKey(day)
	if err != nil {
		return err
	}

	data, err := encodeBatch(records)
	if err != nil {
		return err
	}

	var writeErr error

	for attempt := 0; attempt < 3; attempt++ {
		writeErr = writeAtomic(a.pendingPath(key), data)
		if writeErr == nil {
			break
		}

		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * time.Second)
		}
	}

	if writeErr != nil {
		return writeErr
	}

	a.persisted.Add(uint64(len(records)))

	// 通知队列满不影响暂存文件，稍后由定时扫描恢复。
	select {
	case a.upload <- key:
	default:
	}

	return nil
}

func (a *Archive) runSpool() {
	defer close(a.upload)

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	batch := make([]*Record, 0, batchSize)

	var batchBytes int64
	var day string

	flush := func() {
		if len(batch) == 0 {
			return
		}

		if err := a.spoolBatch(day, batch); err != nil {
			a.spoolFailed.Add(uint64(len(batch)))

			log.Printf(
				"archive: spool failed count=%d err=%v",
				len(batch),
				err,
			)
		}

		for i := range batch {
			batch[i] = nil
		}

		batch = batch[:0]
		batchBytes = 0
		day = ""
	}

	for {
		select {
		case r, ok := <-a.queue:
			if !ok {
				flush()
				return
			}

			size := r.size()
			a.queuedBytes.Add(-size)

			recordDay := r.TS.UTC().Format("2006-01-02")

			if len(batch) > 0 &&
				(recordDay != day ||
					batchBytes+size > maxBatchBytes) {
				flush()
			}

			day = recordDay
			batch = append(batch, r)
			batchBytes += size

			if len(batch) >= batchSize ||
				batchBytes >= maxBatchBytes {
				flush()
			}

		case <-ticker.C:
			flush()
		}
	}
}

func (a *Archive) deliver(key string) error {
	if !validObjectKey(key) {
		return errors.New("archive: invalid pending key")
	}

	filename := a.pendingPath(key)

	data, err := os.ReadFile(filename)

	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	rows, err := decodeIndex(data)
	if err != nil {
		return err
	}

	var lastErr error

	for attempt := 0; attempt < 3; attempt++ {
		if err := a.ctx.Err(); err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(
			a.ctx,
			50*time.Second,
		)

		lastErr = a.store.Put(ctx, key, data)

		cancel()

		if lastErr == nil {
			break
		}

		if attempt < 2 {
			select {
			case <-a.ctx.Done():
				return a.ctx.Err()

			case <-time.After(
				time.Duration(1<<attempt) * time.Second,
			):
			}
		}
	}

	if lastErr != nil {
		return lastErr
	}

	ctx, cancel := context.WithTimeout(
		a.ctx,
		15*time.Second,
	)

	err = a.insertIndex(ctx, key, rows)
	cancel()

	if err != nil {
		// 索引失败也保留暂存。下一轮使用相同 key 重试。
		return err
	}

	if err := os.Remove(filename); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		return err
	}

	a.delivered.Add(uint64(len(rows)))

	return nil
}

func (a *Archive) processPending(key string) {
	if a.ctx.Err() != nil {
		return
	}

	if err := a.deliver(key); err != nil {
		a.deliveryError.Add(1)

		log.Printf(
			"archive: delivery failed key=%s err=%v",
			key,
			err,
		)
	}
}

func (a *Archive) scanPending() {
	root := filepath.Join(a.dir, ".pending")

	err := filepath.WalkDir(
		root,
		func(filename string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}

			if a.ctx.Err() != nil {
				return a.ctx.Err()
			}

			if entry.IsDir() ||
				!entry.Type().IsRegular() ||
				!strings.HasSuffix(entry.Name(), ".jsonl.gz") {
				return nil
			}

			rel, err := filepath.Rel(root, filename)
			if err != nil {
				return err
			}

			key := filepath.ToSlash(rel)

			if validObjectKey(key) {
				a.processPending(key)
			}

			return nil
		},
	)

	if err != nil &&
		!errors.Is(err, context.Canceled) &&
		!errors.Is(err, os.ErrNotExist) {
		log.Printf("archive: pending scan failed: %v", err)
	}
}

func (a *Archive) runDelivery() {
	defer close(a.done)

	retryTicker := time.NewTicker(retryInterval)
	cleanupTicker := time.NewTicker(12 * time.Hour)

	defer retryTicker.Stop()
	defer cleanupTicker.Stop()

	a.cleanup()
	a.scanPending()

	for {
		select {
		case key, ok := <-a.upload:
			if !ok {
				// 内存队列已全部落盘。
				// 未能成功投递的文件留给下次启动恢复。
				return
			}

			a.processPending(key)

		case <-retryTicker.C:
			a.scanPending()

		case <-cleanupTicker.C:
			a.cleanup()

		case <-a.ctx.Done():
			return
		}
	}
}
