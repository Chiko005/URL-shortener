package cache

import (
	"context"
	"fmt"
	"time"
	"errors"
	"github.com/redis/go-redis/v9"
)
var ErrCacheMiss = errors.New("Cahce miss")

type RedisCache struct {
	client *redis.Client
}

func NewRedisCache(ctx context.Context) (*RedisCache, error){
	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		Password: "",
		DB:       0,
		PoolSize: 10,
		MinIdleConns: 2,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("Connecting to Redis: %w", err)
	}
	return &RedisCache{client: client}, nil
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}

func (c *RedisCache) Set(
	ctx context.Context, key string, value string,
	expiration time.Duration,
) error{
	return c.client.Set(ctx,key,value,expiration).Err()
}
func (c *RedisCache) Get (ctx context.Context, key string,) (string, error){
	value, err :=  c.client.Get(ctx,key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrCacheMiss
	}
	if err != nil {
		return "", fmt.Errorf("Redis GET: %w", err)
	}
	return value, nil
}

func (c *RedisCache) Delete(ctx context.Context, key string,) error {
	return c.client.Del(ctx,key).Err()
}