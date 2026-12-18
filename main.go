package main

import (
	"log"
	"net/http"
	"os"
	"time"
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

	mux := http.NewServeMux()
	mux.HandleFunc("/create", lobby.HandleCreate)
	mux.HandleFunc("/ws", lobby.HandleWS)
	mux.HandleFunc("/start", lobby.HandleStart)
	mux.HandleFunc("/spectate", lobby.HandleSpectate)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	mux.HandleFunc("/leaderboard", lobby.HandleLeaderboard)
	mux.HandleFunc("/player", lobby.HandlePlayer)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // drops the client who connect & stall
	}

	log.Printf("Listening on %s (round %v, %d rounds, %d cells per player)", cfg.Addr, cfg.RoundLen, cfg.Rounds, cfg.CellsPerPlayer)
	log.Fatal(srv.ListenAndServe())
}
