package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	eloK        = 32                  // how big one rating will be
	weeklyTTL   = 10 * 24 * time.Hour // 10 days limit
	saveTimeout = 5 * time.Second     // whole save, with retries
)

// PlayerMtach: player's stats from one match
// counted round by round, adds into identity
type PlayerMatch struct {
	Hash      string // identity hash not token
	Name      string
	Points    int
	Shots     int
	Hits      int
	Deaths    int
	Scans     int
	ScanFound int
	Doubles   int
}

// eloDeltas: player's rating change
func eloDeltas(ratings []float64, points []int) []float64 {
	n := len(ratings)
	out := make([]float64, n)
	if n < 2 {
		return out
	}

	for i := 0; i < n; i++ {
		var sum float64
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}

			// how likely player i beats player j
			expected := 1 / (1 + math.Pow(10, (ratings[j]-ratings[i])/400))

			// win 1, draw 0.5, loss 0
			actual := 0.5
			if points[i] > points[j] {
				actual = 1
			} else if points[i] < points[j] {
				actual = 0
			}
			sum += actual - expected
		}
		out[i] = eloK * sum / float64(n-1)
	}
	return out
}

// weekKey: names weekly board, new week -> new key => no 2 weeks mix up
func weekKey(t time.Time) string {
	year, week := t.UTC().ISOWeek()
	return fmt.Sprintf("lb:week:%d-W%02d", year, week)
}

// SaveMatch writes one finsihed match to Redis, once
// failure is logged
func (s *Store) SaveMatch(players []PlayerMatch) {
	if s == nil || len(players) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()

	week := weekKey(time.Now())
	keys := make([]string, len(players))
	for i, p := range players {
		keys[i] = "player:" + p.Hash
	}

	// update runs inside WATCH: if any watched record changes while it works, Redis cancels
	// the write and we run it again with fresh numbers. That stops two matches that finish
	// at the same moment from overwriting each other's rating update.
	update := func(tx *redis.Tx) error {
		// 1. read: who has a record, their rating, their best match so far
		var played []PlayerMatch
		var ratings []float64
		var bests []int
		for _, p := range players {
			vals, err := tx.HMGet(ctx, "player:"+p.Hash, "name", "rating", "best").Result()
			if err != nil {
				return err
			}
			if vals[0] == nil {
				continue // no record: this player joined while Redis was down, so skip them
			}
			rating := float64(startRating)
			if str, ok := vals[1].(string); ok {
				if v, err := strconv.ParseFloat(str, 64); err == nil {
					rating = v
				}
			}
			best := 0
			if str, ok := vals[2].(string); ok {
				if v, err := strconv.Atoi(str); err == nil {
					best = v
				}
			}
			played = append(played, p)
			ratings = append(ratings, rating)
			bests = append(bests, best)
		}
		if len(played) == 0 {
			return nil
		}

		// 2. calculate: rating changes, and the top score (a win needs a score above 0)
		points := make([]int, len(played))
		top := 0
		for i, p := range played {
			points[i] = p.Points
			if p.Points > top {
				top = p.Points
			}
		}
		deltas := eloDeltas(ratings, points)

		// 3. write everything in one transaction
		_, err := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			for i, p := range played {
				key := "player:" + p.Hash
				pipe.HIncrBy(ctx, key, "matches", 1)
				pipe.HIncrBy(ctx, key, "points", int64(p.Points))
				pipe.HIncrBy(ctx, key, "shots", int64(p.Shots))
				pipe.HIncrBy(ctx, key, "hits", int64(p.Hits))
				pipe.HIncrBy(ctx, key, "deaths", int64(p.Deaths))
				pipe.HIncrBy(ctx, key, "scans", int64(p.Scans))
				pipe.HIncrBy(ctx, key, "scan_found", int64(p.ScanFound))
				pipe.HIncrBy(ctx, key, "doubles", int64(p.Doubles))
				if top > 0 && p.Points == top {
					pipe.HIncrBy(ctx, key, "wins", 1)
				}
				if p.Points > bests[i] {
					pipe.HSet(ctx, key, "best", p.Points)
				}

				newRating := int(math.Round(ratings[i] + deltas[i]))
				pipe.HSet(ctx, key, "rating", newRating)
				pipe.ZAdd(ctx, "lb:rating", redis.Z{Score: float64(newRating), Member: p.Hash}) // all-time board, no expiry
				pipe.ZIncrBy(ctx, week, float64(p.Points), p.Hash)                              // this week's board
			}
			pipe.Expire(ctx, week, weeklyTTL) // only the weekly key ever expires
			return nil
		})
		return err
	}

	for attempt := 0; attempt < 5; attempt++ {
		err := s.rdb.Watch(ctx, update, keys...)
		if err == nil {
			return
		}
		if !errors.Is(err, redis.TxFailedErr) {
			log.Printf("redis: saving the match failed: %v (this match is not recorded)", err)
			metricRedisFailures.Inc()
			return
		}
		// TxFailedErr = another write touched a watched record: go round again
	}
	log.Printf("redis: saving the match gave up after 5 conflicting updates (this match is not recorded)")
	metricRedisFailures.Inc()
}
