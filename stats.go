package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// every no. server publishes at /metrics
// promauto: fills default values

// roundBuckets: timing ranges for histograms
var roundBuckets = []float64{
	0.000001, 0.000002, 0.000005, 0.00001, 0.00005, 0.0001, 0.0005,
	0.001, 0.005, 0.01, 0.05, 0.1, 0.5,
}

var (

	// Gauge: value up and down
	metricPlayers = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "arena_players_connected",
		Help: "Players with an open WebSocket connection right now.",
	})

	// Cunter: only goes up
	metricMatchesStarted = promauto.NewCounter(prometheus.CounterOpts{
		Name: "arena_matches_started_total",
		Help: "Matches started since the server began.",
	})
	metricMatchesFinished = promauto.NewCounter(prometheus.CounterOpts{
		Name: "arena_matches_finished_total",
		Help: "Mtahces that ran to the end since the server began.",
	})
	metricDropped = promauto.NewCounter(prometheus.CounterOpts{
		Name: "arena_messages_dropped_total",
		Help: "Messages thrown away because a client was too slow to receive them.",
	})
	metricRedisFailures = promauto.NewCounter(prometheus.CounterOpts{
		Name: "arena_redis_failures_total",
		Help: "Redis calls that failed or timed out (game carried on without them).",
	})

	// Histograms: record graphs
	metricResolveSeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "arena_round_resolve_seconds",
		Help:    "Time ResolveRound takes (Game rules only)",
		Buckets: roundBuckets,
	})
	metricBroadcastSeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "arena_round_broadcast_seconds",
		Help:    "Time the room takes to build and queue every player's update after a round",
		Buckets: roundBuckets,
	})
)

// registerRoomsGauge publishes how many rooms exist. The value comes from a function that
// runs at every scrape, so it reads the real map each time. A counter we increment and
// decrement by hand could drift out of step if we ever forgot one path.
func registerRoomsGauge(count func() int) {
	promauto.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "arena_rooms_active",
		Help: "Parties that exist right now (waiting or playing).",
	}, func() float64 { return float64(count()) })
}
