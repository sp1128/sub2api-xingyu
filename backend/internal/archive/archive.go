package archive

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const (
	maxCaptureBytes = 4 << 20
	queueCapacity   = 512
	maxQueueBytes   = 128 << 20
	batchSize       = 100
	maxBatchBytes   = 16 << 20
	flushInterval   = 5 * time.Second
	retryInterval   = time.Minute
)

type Record struct {
	TS                time.Time `json:"ts"`
	UserID            int64     `json:"user_id"`
	APIKeyID          int64     `json:"api_key_id"`
	Model             string    `json:"model"`
	Endpoint          string    `json:"endpoint"`
	RequestID         string    `json:"request_id"`
	Stream            bool      `json:"stream"`
	Request           string    `json:"request"`
	Response          string    `json:"response"`
	Status            int       `json:"status"`
	DurationMS        int64     `json:"duration_ms"`
	RequestTruncated  bool      `json:"request_truncated"`
	ResponseTruncated bool      `json:"response_truncated"`
	ResponseOmitted   bool      `json:"response_omitted,omitempty"`
}

func (r *Record) size() int64 {
	return int64(len(r.Request)+len(r.Response)+
		len(r.Model)+len(r.Endpoint)+len(r.RequestID)) + 256
}

type Stats struct {
	Accepted      uint64 `json:"accepted"`
	Dropped       uint64 `json:"dropped"`
	Persisted     uint64 `json:"persisted"`
	Delivered     uint64 `json:"delivered"`
	SpoolFailed   uint64 `json:"spool_failed"`
	DeliveryError uint64 `json:"delivery_error"`
	QueuedBytes   int64  `json:"queued_bytes"`
}

type Archive struct {
	dir       string
	retention int
	db        *sql.DB
	store     Storage

	queue  chan *Record
	upload chan string

	mu       sync.RWMutex
	closed   bool
	stopOnce sync.Once
	done     chan struct{}

	ctx    context.Context
	cancel context.CancelFunc

	accepted      atomic.Uint64
	dropped       atomic.Uint64
	persisted     atomic.Uint64
	delivered     atomic.Uint64
	spoolFailed   atomic.Uint64
	deliveryError atomic.Uint64
	queuedBytes   atomic.Int64
}

func New(cfg config.XingyuArchiveConfig, db *sql.DB) (*Archive, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	if cfg.RetentionDays == 0 {
		cfg.RetentionDays = 180
	}
	if cfg.RetentionDays < 1 {
		return nil, errors.New("archive: invalid retention_days")
	}

	if strings.TrimSpace(cfg.LocalDir) == "" {
		cfg.LocalDir = "./data/conversation-archive"
	}

	dir, err := filepath.Abs(cfg.LocalDir)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Join(dir, ".pending"), 0700); err != nil {
		return nil, err
	}

	var store Storage

	hasR2 := cfg.R2Endpoint != "" ||
		cfg.R2Bucket != "" ||
		cfg.R2AccessKey != "" ||
		cfg.R2SecretKey != ""

	if hasR2 {
		store, err = NewR2Storage(
			cfg.R2Endpoint,
			cfg.R2Bucket,
			cfg.R2AccessKey,
			cfg.R2SecretKey,
		)
		if err != nil {
			return nil, err
		}
	} else {
		store = &LocalStorage{Root: dir}
	}

	ctx, cancel := context.WithCancel(context.Background())

	a := &Archive{
		dir:       dir,
		retention: cfg.RetentionDays,
		db:        db,
		store:     store,
		queue:     make(chan *Record, queueCapacity),
		upload:    make(chan string, 128),
		done:      make(chan struct{}),
		ctx:       ctx,
		cancel:    cancel,
	}

	go a.runSpool()
	go a.runDelivery()

	return a, nil
}

func (a *Archive) Enqueue(r *Record) bool {
	if a == nil || r == nil {
		return false
	}

	// 停机过程中也不等待锁。
	if !a.mu.TryRLock() {
		a.dropped.Add(1)
		return false
	}
	defer a.mu.RUnlock()

	if a.closed {
		a.dropped.Add(1)
		return false
	}

	n := r.size()

	if a.queuedBytes.Add(n) > maxQueueBytes {
		a.queuedBytes.Add(-n)
		a.dropped.Add(1)
		return false
	}

	select {
	case a.queue <- r:
		a.accepted.Add(1)
		return true
	default:
		a.queuedBytes.Add(-n)
		a.dropped.Add(1)
		return false
	}
}

func (a *Archive) Stats() Stats {
	if a == nil {
		return Stats{}
	}

	return Stats{
		Accepted:      a.accepted.Load(),
		Dropped:       a.dropped.Load(),
		Persisted:     a.persisted.Load(),
		Delivered:     a.delivered.Load(),
		SpoolFailed:   a.spoolFailed.Load(),
		DeliveryError: a.deliveryError.Load(),
		QueuedBytes:   a.queuedBytes.Load(),
	}
}

func (a *Archive) Shutdown(ctx context.Context) error {
	if a == nil {
		return nil
	}

	a.stopOnce.Do(func() {
		a.mu.Lock()
		a.closed = true
		close(a.queue)
		a.mu.Unlock()
	})

	select {
	case <-a.done:
		a.cancel()
		return nil
	case <-ctx.Done():
		a.cancel()
		log.Printf("archive: shutdown timeout; pending files retained")
		return ctx.Err()
	}
}
