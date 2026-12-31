package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/redis/go-redis/v9"
)

const bridgeNonceKeyPrefix = "xingyu:bridge:used:"

type bridgeNonceStore struct {
	rdb *redis.Client
}

// NewBridgeNonceStore 返回基于 Redis SET NX 的票据防重放存储。
// rdb 为 nil 时返回 nil，由 AuthService 按「未配置」拒绝兑换（fail-close）。
func NewBridgeNonceStore(rdb *redis.Client) service.BridgeNonceStore {
	if rdb == nil {
		return nil
	}
	return &bridgeNonceStore{rdb: rdb}
}

func (s *bridgeNonceStore) Consume(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return s.rdb.SetNX(ctx, bridgeNonceKeyPrefix+key, "1", ttl).Result()
}
