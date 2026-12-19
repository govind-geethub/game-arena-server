package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds tunable value of server
type Config struct {
	Addr           string
	RoundLen       time.Duration
	Rounds         int
	CellsPerPlayer int
	RedisAddr      string
	RedisPassword  string
	AdminAddr      string
}

func envString(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// envInt reads whole number. Missing -> def. Bad or below min -> warn, def
func envInt(key string, def, min int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}

	n, err := strconv.Atoi(v)
	if err != nil || n < min {
		log.Printf("Ignoring %s = %q (need a whole number >= %d), using %d", key, v, min, def)
		return def
	}
	return n
}

func LoadConfig() Config {
	return Config{
		Addr:           envString("ARENA_ADDR", ":8080"),
		RoundLen:       time.Duration(envInt("ARENA_ROUND_MS", 10000, 50)) * time.Millisecond,
		Rounds:         envInt("ARENA_ROUNDS", 20, 1),
		CellsPerPlayer: envInt("ARENA_CELLS_PER_PLAYER", 10, 1),
		RedisAddr:      envString("ARENA_REDIS_ADDR", "localhost:6379"),
		RedisPassword:  envString("ARENA_REDIS_PASSWORD", ""),
		AdminAddr:      envString("ARENA_ADMIN_ADDRE", ":2112"),
	}
}
