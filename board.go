package main

import (
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrUnavailable = errors.New("redis unavailable")
	ErrNoPlayer    = errors.New("no such player")
)

// BoardEntry is one row of a leaderboard. It holds names and public UIDs only:
// never a token and never the internal identity hash.
type BoardEntry struct {
	Rank    int     `json:"rank"`
	Name    string  `json:"name"`
	UID     string  `json:"uid"`
	Score   float64 `json:"score"` // all-time board: rating. weekly board: points this week.
	Rating  int     `json:"rating"`
	Matches int     `json:"matches"`
	Wins    int     `json:"wins"`
	Hits    int     `json:"hits"` // a hit is a kill
}

// PlayerStats is one player's overview. Again, no hash and no token.
type PlayerStats struct {
	Name       string  `json:"name"`
	UID        string  `json:"uid"`
	Rating     int     `json:"rating"`
	RankAll    int     `json:"rankAll"`    // 0 means not ranked yet
	WeekPoints float64 `json:"weekPoints"` // points scored this calendar week
	WeekRank   int     `json:"weekRank"`   // 0 means no points this week
	Matches    int     `json:"matches"`
	Wins       int     `json:"wins"`
	Points     float64 `json:"points"` // lifetime points
	Best       float64 `json:"best"`   // best single match
	Shots      int     `json:"shots"`
	Hits       int     `json:"hits"`
	Accuracy   float64 `json:"accuracy"` // percent of shots that hit
	Deaths     int     `json:"deaths"`
	KD         float64 `json:"kd"` // hits per death
	Scans      int     `json:"scans"`
	ScanFound  int     `json:"scanFound"` // scans that found someone
	Doubles    int     `json:"doubles"`
}

func asStr(v any) string {
	s, _ := v.(string) // a missing field (nil) gives ""
	return s
}

func asInt(v any) int {
	n, _ := strconv.Atoi(asStr(v))
	return n
}

func recInt(rec map[string]string, key string) int {
	n, _ := strconv.Atoi(rec[key])
	return n
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
func round2(x float64) float64 { return math.Round(x*100) / 100 }

// Leaderboard returns the top "limit" players of the all-time board ("all", by rating)
// or this week's board ("week", by points scored this week).
func (s *Store) Leaderboard(period string, limit int) ([]BoardEntry, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := s.ctx()
	defer cancel()

	key := "lb:rating"
	if period == "week" {
		key = weekKey(time.Now())
	}

	// highest first. A board that does not exist yet simply comes back empty.
	rows, err := s.rdb.ZRevRangeWithScores(ctx, key, 0, int64(limit-1)).Result()
	if err != nil {
		return nil, err
	}
	entries := make([]BoardEntry, 0, len(rows))
	if len(rows) == 0 {
		return entries, nil
	}

	// read every player's record in one round trip
	pipe := s.rdb.Pipeline()
	cmds := make([]*redis.SliceCmd, len(rows))
	for i, z := range rows {
		hash, _ := z.Member.(string)
		cmds[i] = pipe.HMGet(ctx, "player:"+hash, "name", "uid", "rating", "matches", "wins", "hits")
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	for i, z := range rows {
		v := cmds[i].Val()
		if len(v) < 6 || v[0] == nil {
			continue // a score without a player record: leave it out
		}
		score := z.Score
		if period == "week" {
			score = round2(z.Score / UnitsPerKill) // units -> points
		}
		entries = append(entries, BoardEntry{
			Rank:    len(entries) + 1,
			Name:    asStr(v[0]),
			UID:     asStr(v[1]),
			Score:   score,
			Rating:  asInt(v[2]),
			Matches: asInt(v[3]),
			Wins:    asInt(v[4]),
			Hits:    asInt(v[5]),
		})
	}
	return entries, nil
}

// PlayerByUID finds a player by their public UID and builds their overview.
func (s *Store) PlayerByUID(uid string) (*PlayerStats, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := s.ctx()
	defer cancel()

	// uid -> identity hash (the hash stays on the server)
	hash, err := s.rdb.HGet(ctx, "uids", uid).Result()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNoPlayer
	}
	if err != nil {
		return nil, err
	}
	rec, err := s.rdb.HGetAll(ctx, "player:"+hash).Result()
	if err != nil {
		return nil, err
	}
	if len(rec) == 0 {
		return nil, ErrNoPlayer
	}

	// ranks and this week's points, in one round trip
	week := weekKey(time.Now())
	pipe := s.rdb.Pipeline()
	rankAll := pipe.ZRevRank(ctx, "lb:rating", hash)
	weekScore := pipe.ZScore(ctx, week, hash)
	weekRank := pipe.ZRevRank(ctx, week, hash)
	// redis.Nil only means "not on that board", which is fine. Anything else is a real failure.
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	st := &PlayerStats{
		Name:      rec["name"],
		UID:       rec["uid"],
		Rating:    recInt(rec, "rating"),
		Matches:   recInt(rec, "matches"),
		Wins:      recInt(rec, "wins"),
		Points:    round2(float64(recInt(rec, "points")) / UnitsPerKill),
		Best:      round2(float64(recInt(rec, "best")) / UnitsPerKill),
		Shots:     recInt(rec, "shots"),
		Hits:      recInt(rec, "hits"),
		Deaths:    recInt(rec, "deaths"),
		Scans:     recInt(rec, "scans"),
		ScanFound: recInt(rec, "scan_found"),
		Doubles:   recInt(rec, "doubles"),
	}
	if rec["rating"] == "" {
		st.Rating = startRating
	}
	if st.Shots > 0 {
		st.Accuracy = round1(float64(st.Hits) * 100 / float64(st.Shots))
	}
	if st.Deaths > 0 {
		st.KD = round2(float64(st.Hits) / float64(st.Deaths))
	} else {
		st.KD = float64(st.Hits)
	}
	if r, err := rankAll.Result(); err == nil {
		st.RankAll = int(r) + 1 // Redis ranks start at 0
	}
	if sc, err := weekScore.Result(); err == nil {
		st.WeekPoints = round2(sc / UnitsPerKill)
	}
	if r, err := weekRank.Result(); err == nil {
		st.WeekRank = int(r) + 1
	}
	return st, nil
}
