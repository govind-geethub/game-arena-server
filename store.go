// All Redis access will be controlled from here

package main

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

const storeTimeout = 2 * time.Second

// keeps long term data: players' stats
// every call has short timeout, failure is logged
// runs even after redis is down

type Store struct {
	rdb *redis.Client
}

func NewStore(addr, password string) *Store {
	s := &Store{rdb: redis.NewClient(&redis.Options{Addr: addr, Password: password})}
	if err := s.Ping(); err != nil {
		log.Printf("Redis at %s is not reachables (%v): ratings and stats will not be saved", addr, err)
	} else {
		log.Printf("redis connected at %s", addr)
	}
	return s
}

// ctx gives every Redis call its own stopwatch
func (s *Store) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), storeTimeout)
}

func (s *Store) Ping() error {
	ctx, cancel := s.ctx()
	defer cancel()
	return s.rdb.Ping(ctx).Err()
}
