package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestBridgeNonceStoreConsumesOnce(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	store := NewBridgeNonceStore(rdb)
	ctx := context.Background()

	ok, err := store.Consume(ctx, "jti:a", 2*time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, mr.Exists("xingyu:bridge:used:jti:a"))
	require.Equal(t, 2*time.Minute, mr.TTL("xingyu:bridge:used:jti:a"))

	ok, err = store.Consume(ctx, "jti:a", 2*time.Minute)
	require.NoError(t, err)
	require.False(t, ok)

	mr.Close()
	ok, err = store.Consume(ctx, "jti:b", 2*time.Minute)
	require.Error(t, err)
	require.False(t, ok)
}

func TestNewBridgeNonceStoreNilClient(t *testing.T) {
	require.Nil(t, NewBridgeNonceStore(nil))
}
