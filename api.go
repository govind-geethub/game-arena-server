package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// a UID looks like ABCD-2345, written with the same readable alphabet as party codes
var uidRe = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$`)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// HandleLeaderboard: GET /leaderboard?period=all|week&limit=10
func (l *Lobby) HandleLeaderboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		apiError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}

	period := r.URL.Query().Get("period")
	if period == "" {
		period = "all"
	}
	if period != "all" && period != "week" {
		apiError(w, http.StatusBadRequest, "period must be all or week")
		return
	}

	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			apiError(w, http.StatusBadRequest, "limit must be a number from 1 to 50")
			return
		}
		limit = n
	}

	entries, err := l.store.Leaderboard(period, limit)
	if err != nil {
		if !errors.Is(err, ErrUnavailable) {
			log.Printf("leaderboard: %v", err)
		}
		apiError(w, http.StatusServiceUnavailable, "the leaderboard is unavailable right now")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"period":  period,
		"week":    strings.TrimPrefix(weekKey(time.Now()), "lb:week:"),
		"entries": entries,
	})
}

// HandlePlayer: GET /player?uid=ABCD-2345
func (l *Lobby) HandlePlayer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		apiError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}

	// the same guess limiter as party codes: someone trying UIDs at random gets slowed down
	ip := clientIP(r)
	if l.Blocked(ip) {
		apiError(w, http.StatusTooManyRequests, "too many wrong lookups, wait a minute")
		return
	}

	uid := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uid")))
	if !uidRe.MatchString(uid) {
		apiError(w, http.StatusBadRequest, "a uid looks like ABCD-2345")
		return
	}

	st, err := l.store.PlayerByUID(uid)
	switch {
	case errors.Is(err, ErrNoPlayer):
		l.RecordFail(ip)
		apiError(w, http.StatusNotFound, "no player with that uid")
	case err != nil:
		if !errors.Is(err, ErrUnavailable) {
			log.Printf("player lookup: %v", err)
		}
		apiError(w, http.StatusServiceUnavailable, "stats are unavailable right now")
	default:
		writeJSON(w, http.StatusOK, st)
	}
}
