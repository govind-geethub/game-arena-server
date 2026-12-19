package main

import (
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "demo" {
		runDemo()
		return
	}

	cfg := LoadConfig()
	CellsPerPlayer = cfg.CellsPerPlayer

	store := NewStore(cfg.RedisAddr, cfg.RedisPassword)
	lobby := NewLobby(cfg.RoundLen, cfg.Rounds, store)

	// the game server: this is the only port players ever need
	mux := http.NewServeMux()
	mux.HandleFunc("/create", lobby.HandleCreate)
	mux.HandleFunc("/ws", lobby.HandleWS)
	mux.HandleFunc("/start", lobby.HandleStart)
	mux.HandleFunc("/spectate", lobby.HandleSpectate)
	mux.HandleFunc("/leaderboard", lobby.HandleLeaderboard)
	mux.HandleFunc("/player", lobby.HandlePlayer)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // drops clients that connect and stall
	}

	// the admin server: metrics for Prometheus and profiling for us, on its own port.
	// pprof shows what the program is doing inside, so this port must never be public.
	adminMux := http.NewServeMux()
	adminMux.Handle("/metrics", promhttp.Handler())
	adminMux.HandleFunc("/debug/pprof/", pprof.Index) // also serves /goroutine, /heap, /allocs
	adminMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	adminMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	adminMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	adminMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	admin := &http.Server{
		Addr:              cfg.AdminAddr,
		Handler:           adminMux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("admin (metrics, pprof) on %s", cfg.AdminAddr)
		log.Println(admin.ListenAndServe()) // if this fails the game still runs
	}()

	log.Printf("Listening on %s (round %v, %d rounds, %d cells per player)",
		cfg.Addr, cfg.RoundLen, cfg.Rounds, cfg.CellsPerPlayer)
	log.Fatal(srv.ListenAndServe())
}
