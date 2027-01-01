package archive

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

func ProvideArchive(
	cfg *config.Config,
	db *sql.DB,
) (*Archive, error) {
	a, err := New(cfg.XingyuArchive, db)
	if err != nil {
		log.Printf("conversation archive disabled: %v", err)
		return nil, nil
	}
	return a, nil
}

// Close 刷盘并停止归档 worker，供应用生命周期清理调用。
func (a *Archive) Close() {
	if a == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		log.Printf("archive: shutdown failed: %v", err)
	}
	stats := a.Stats()
	log.Printf(
		"archive: accepted=%d dropped=%d persisted=%d "+
			"delivered=%d spool_failed=%d delivery_errors=%d",
		stats.Accepted, stats.Dropped, stats.Persisted,
		stats.Delivered, stats.SpoolFailed, stats.DeliveryError,
	)
}
