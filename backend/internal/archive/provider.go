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
) (*Archive, func(), error) {
	a, err := New(cfg.XingyuArchive, db)
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		if a == nil {
			return
		}

		ctx, cancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cancel()

		if err := a.Shutdown(ctx); err != nil {
			log.Printf("archive: shutdown failed: %v", err)
		}

		stats := a.Stats()

		log.Printf(
			"archive: accepted=%d dropped=%d persisted=%d "+
				"delivered=%d spool_failed=%d delivery_errors=%d",
			stats.Accepted,
			stats.Dropped,
			stats.Persisted,
			stats.Delivered,
			stats.SpoolFailed,
			stats.DeliveryError,
		)
	}

	return a, cleanup, nil
}
