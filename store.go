// All Redis access will be controlled from here

package main

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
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

const startRating = 1000

// ClaimRes says how a name claim ends
type ClaimResult int

const (
	ClaimNew         ClaimResult = iota // name was free
	ClaimOwned                          // name owned
	ClaimTaken                          // name belongs to someone else
	ClaimWrongName                      // registered under diff name
	ClaimUnavailable                    // Redis is down: play without it
)

type Claim struct {
	Result     ClaimResult
	UID        string // public label
	Registered string // for claimWrongName: name is already used
}

// logs when Redis is down, and "unavailable" reports
func (s *Store) down(what string, err error) Claim {
	metricRedisFailures.Inc()
	log.Printf("Redis: %s failed: %v (continuing wthout it)", what, err)
	return Claim{Result: ClaimUnavailable}
}

// ClaimName registers names
// never blocks a match for > 2s timeout
func (s *Store) ClaimName(name, hash string) Claim {
	if s == nil {
		return Claim{Result: ClaimUnavailable}
	}

	ctx, cancel := s.ctx()
	defer cancel()

	rec := "player:" + hash

	// 1 identity 1 name: player who already has needs to keep it
	registered, err := s.rdb.HGet(ctx, rec, "name").Result()
	if err == nil {
		if !strings.EqualFold(registered, name) {
			return Claim{Result: ClaimWrongName, Registered: registered}
		}
	} else if !errors.Is(err, redis.Nil) { // redis.Nil : no such field yet
		return s.down("read player", err)
	}

	// claim lower-case name, HSETNX: if not used will use it one for every individual so no duplicates
	key := strings.ToLower(name)
	claimed, err := s.rdb.HSetNX(ctx, "names", key, hash).Result()
	if err != nil {
		return s.down("claim name", err)
	}

	result := ClaimNew
	if !claimed {
		owner, err := s.rdb.HGet(ctx, "names", key).Result()
		if err != nil {
			return s.down("read name owner", err)
		}
		if owner != hash {
			return Claim{Result: ClaimTaken}
		}
		result = ClaimOwned // real owner is back
	}

	// player record
	pipe := s.rdb.Pipeline()
	pipe.HSetNX(ctx, rec, "name", name)
	pipe.HSetNX(ctx, rec, "rating", startRating)
	pipe.HSetNX(ctx, rec, "matches", 0)
	if _, err := pipe.Exec(ctx); err != nil {
		return s.down("create player", err)
	}

	uid, err := s.registerUID(ctx, rec, hash)
	if err != nil {
		return s.down("register UID", err)
	}
	return Claim{Result: result, UID: uid}
}

// registerUID: finds / creates UIDs of players
func (s *Store) registerUID(ctx context.Context, rec, hash string) (string, error) {
	if uid, err := s.rdb.HGet(ctx, rec, "uid").Result(); err == nil {
		return uid, nil // already registered
	} else if !errors.Is(err, redis.Nil) {
		return "", err
	}

	for attempt := 0; attempt < 4; attempt++ {
		uid := uidFromHash(hash, attempt)
		ok, err := s.rdb.HSetNX(ctx, "uids", uid, hash).Result()
		if err != nil {
			return "", err
		}
		if !ok {
			owner, err := s.rdb.HGet(ctx, "uids", uid).Result()
			if err != nil {
				return "", err
			}
			if owner != hash {
				continue // someone else has this label: try the next slice of the hash
			}
		}
		if err := s.rdb.HSet(ctx, rec, "uid", uid).Err(); err != nil {
			return "", err
		}
		return uid, nil
	}
	return "", errors.New("could not find a free uid")
}

// SuggestNames returns up to "want" free variants of a name: Al1, Al2, Al3...
// inRoom says whether a candidate is already used in the party.
// It works with a nil store too (then only the room is checked).

func (s *Store) SuggestNames(base string, want int, inRoom func(string) bool) []string {
	if len(base) > 14 {
		base = base[:14] // names are at most 16 characters, and we add up to 2 digits
	}
	var out []string
	for i := 1; i < 100 && len(out) < want; i++ {
		cand := base + strconv.Itoa(i)
		if inRoom != nil && inRoom(cand) {
			continue
		}
		if s != nil {
			ctx, cancel := s.ctx()
			taken, err := s.rdb.HExists(ctx, "names", strings.ToLower(cand)).Result()
			cancel()
			if err != nil {
				break // Redis is having trouble: give what we have
			}
			if taken {
				continue
			}
		}
		out = append(out, cand)
	}
	return out
}
