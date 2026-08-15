package ratelimit

import (
	"fmt"
	"strings"

	libredis "github.com/redis/go-redis/v9"
	"github.com/ulule/limiter/v3"
	redisstore "github.com/ulule/limiter/v3/drivers/store/redis"
)

const RedisStorePrefix = "team-04:api-gateway:rate-limit"

func NewRedisStore(address, password string) (limiter.Store, *libredis.Client, error) {
	if strings.TrimSpace(address) == "" {
		return nil, nil, fmt.Errorf("redis address is required")
	}

	client := libredis.NewClient(&libredis.Options{
		Addr:     address,
		Password: password,
	})
	store, err := redisstore.NewStoreWithOptions(client, limiter.StoreOptions{Prefix: RedisStorePrefix})
	if err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("create redis rate-limit store: %w", err)
	}

	return store, client, nil
}
