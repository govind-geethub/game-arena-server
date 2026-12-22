package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

var dirs = []string{"Up", "Down", "Left", "Right", "Up-Left", "Up-Right", "Down-Left", "Down-Right"}

// The few parts of the server's messages the bot cares about.
// Each message is decoded only after its "type" is known, because the same
// field name can hold different things (in "lobby", players is a list of names).
type startMsg struct {
	Rounds  int `json:"rounds"`
	Players int `json:"players"`
	RoundMs int `json:"roundMs"` // how often the server sends a round
}
type roundMsg struct {
	Round  int `json:"round"`
	Charge int `json:"charge"`
}
type errorMsg struct {
	Message string `json:"message"`
}

// botResult is what one bot did.
type botResult struct {
	name     string
	rounds   int // the highest round number it saw
	messages int // messages received
	finished bool
	err      error
	late     []time.Duration // for each round: how much later than scheduled it arrived
}

// pickAction chooses a random action, as JSON the server understands.
// The mix is rough: mostly moves and shots, some scans, and a double attack
// when the charge is full (the game only allows it with 3 or more players).
func pickAction(charge, players int) []byte {
	if charge >= 3 && players > 2 && rand.Intn(2) == 0 {
		a := rand.Intn(len(dirs))
		b := (a + 1 + rand.Intn(len(dirs)-1)) % len(dirs) // any direction except a
		return []byte(fmt.Sprintf(`{"action":"double","dir":%q,"dir2":%q}`, dirs[a], dirs[b]))
	}
	d := dirs[rand.Intn(len(dirs))]
	switch n := rand.Intn(10); {
	case n < 5:
		return []byte(fmt.Sprintf(`{"action":"move","dir":%q}`, d))
	case n < 8:
		return []byte(fmt.Sprintf(`{"action":"shoot","dir":%q}`, d))
	default:
		return []byte(`{"action":"skip"}`)
	}
}

// runBot plays one player through a whole match.
// ready gets exactly one value: nil once the bot has joined, or the error if it never could.
func runBot(ctx context.Context, addr, code, name string, ready chan<- error) (res botResult) {
	res.name = name
	welcomed := false
	defer func() {
		if !welcomed { // it never got in: tell whoever is waiting, so they don't wait forever
			err := res.err
			if err == nil {
				err = errors.New("connection closed before welcome")
			}
			ready <- err
		}
	}()

	u := "ws://" + addr + "/ws?code=" + url.QueryEscape(code) + "&name=" + url.QueryEscape(name)
	conn, _, err := websocket.Dial(ctx, u, nil)
	if err != nil {
		res.err = fmt.Errorf("connect: %w", err)
		return res
	}
	defer conn.CloseNow()

	// the first message is our token. Empty means "first visit": the server makes us an identity.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"token":""}`)); err != nil {
		res.err = fmt.Errorf("hello: %w", err)
		return res
	}

	players := 0
	var roundEvery time.Duration // the schedule the server promised
	var last time.Time           // when the previous round message arrived
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			res.err = fmt.Errorf("read: %w", err)
			return res
		}
		res.messages++

		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(data, &head) != nil {
			continue // not valid JSON: ignore it
		}

		switch head.Type {
		case "welcome":
			if !welcomed {
				welcomed = true
				ready <- nil
			}
		case "start":
			var m startMsg
			json.Unmarshal(data, &m)
			players = m.Players
			roundEvery = time.Duration(m.RoundMs) * time.Millisecond
		case "round":
			var m roundMsg
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			res.rounds = m.Round

			// lateness: the gap since the previous round message, minus the scheduled gap
			now := time.Now()
			if !last.IsZero() && roundEvery > 0 {
				res.late = append(res.late, now.Sub(last)-roundEvery)
			}
			last = now

			// one reply per round: the server uses the last action it got before the round ended
			if err := conn.Write(ctx, websocket.MessageText, pickAction(m.Charge, players)); err != nil {
				res.err = fmt.Errorf("write: %w", err)
				return res
			}
		case "end":
			res.finished = true
			return res
		case "error":
			var m errorMsg
			json.Unmarshal(data, &m)
			res.err = errors.New("server refused: " + m.Message)
			return res
		}
	}
}

// roomResult is what happened in one room.
type roomResult struct {
	code    string
	started bool
	bots    []botResult
	err     error
}

// runRoom creates a party, connects "players" bots, starts the match and waits for it to end.
func runRoom(ctx context.Context, addr string, players int, prefix string) (rr roomResult) {
	base := "http://" + addr
	client := &http.Client{Timeout: 10 * time.Second}

	// 1. create a party: the server answers with a party code and a secret host token
	resp, err := client.Post(base+"/create", "application/json", nil)
	if err != nil {
		rr.err = fmt.Errorf("create: %w", err)
		return rr
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		rr.err = fmt.Errorf("create: %s", strings.TrimSpace(string(body)))
		return rr
	}
	var created struct {
		Code  string `json:"code"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		rr.err = fmt.Errorf("create: bad answer: %w", err)
		return rr
	}
	rr.code = created.Code

	// rctx lets us stop every bot in this room if something goes wrong
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// 2. connect every bot and wait until each one has been welcomed (or failed)
	ready := make(chan error, players)
	results := make([]botResult, players)
	var wg sync.WaitGroup
	for i := 0; i < players; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = runBot(rctx, addr, created.Code, prefix+strconv.Itoa(i), ready)
		}(i)
	}
	for i := 0; i < players; i++ {
		select {
		case err := <-ready:
			if err != nil {
				cancel()
				wg.Wait()
				rr.bots, rr.err = results, fmt.Errorf("a bot could not join: %w", err)
				return rr
			}
		case <-rctx.Done():
			wg.Wait()
			rr.bots, rr.err = results, rctx.Err()
			return rr
		}
	}

	// 3. everyone is in the room: the party's host token lets us start the match
	req, _ := http.NewRequestWithContext(rctx, http.MethodPost, base+"/start?code="+url.QueryEscape(created.Code), nil)
	req.Header.Set("X-Host-Token", created.Token)
	sresp, err := client.Do(req)
	if err != nil {
		cancel()
		wg.Wait()
		rr.bots, rr.err = results, fmt.Errorf("start: %w", err)
		return rr
	}
	sbody, _ := io.ReadAll(sresp.Body)
	sresp.Body.Close()
	if sresp.StatusCode != http.StatusOK {
		cancel()
		wg.Wait()
		rr.bots, rr.err = results, fmt.Errorf("start: %s", strings.TrimSpace(string(sbody)))
		return rr
	}
	rr.started = true

	// 4. the bots play; wait for all of them to finish
	wg.Wait()
	rr.bots = results
	return rr
}

// roomOK says whether a room ran cleanly: it started and every bot saw the end.
func roomOK(rr roomResult) bool {
	if rr.err != nil || !rr.started || len(rr.bots) == 0 {
		return false
	}
	for _, b := range rr.bots {
		if !b.finished {
			return false
		}
	}
	return true
}

// percentile reads the value at position p (0 to 1) of an already sorted list.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(float64(len(sorted)-1)*p)]
}

func fmtMs(d time.Duration) string {
	return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
}

// printReasons lists the most common problems, so one broken thing is not repeated 400 times.
func printReasons(reasons map[string]int) {
	if len(reasons) == 0 {
		return
	}
	type entry struct {
		msg string
		n   int
	}
	list := make([]entry, 0, len(reasons))
	for m, n := range reasons {
		list = append(list, entry{m, n})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	fmt.Println("problems:")
	for i, e := range list {
		if i == 5 {
			break
		}
		fmt.Printf("  %4d x %s\n", e.n, e.msg)
	}
}

func main() {
	addr := flag.String("addr", "localhost:8080", "server address")
	rooms := flag.Int("rooms", 1, "rooms to run at the same time (1 to 99)")
	players := flag.Int("players", 3, "bots per room (2 to 8)")
	ramp := flag.Duration("ramp", 300*time.Millisecond, "pause between starting one room and the next")
	timeout := flag.Duration("timeout", 10*time.Minute, "give up after this long")
	flag.Parse()

	if *players < 2 || *players > 8 {
		fmt.Println("players must be from 2 to 8")
		return
	}
	if *rooms < 1 || *rooms > 99 {
		fmt.Println("rooms must be from 1 to 99")
		return
	}

	// names must be unique per run, because the server remembers who owns each name
	runID := fmt.Sprintf("%04x", rand.Intn(1<<16))

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	// counters that many goroutines update at the same time
	var launched, done, failed atomic.Int64
	results := make([]roomResult, *rooms)
	began := time.Now()

	// a line of progress every 2 seconds, so you can watch the dashboard while it runs
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				fmt.Printf("[%3.0fs] rooms launched %d, finished %d, failed %d\n",
					time.Since(began).Seconds(), launched.Load(), done.Load(), failed.Load())
			case <-stop:
				return
			}
		}
	}()

	// start the rooms one by one, "ramp" apart; each room runs in its own goroutine
	var wg sync.WaitGroup
	for i := 0; i < *rooms && ctx.Err() == nil; i++ {
		wg.Add(1)
		launched.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = runRoom(ctx, *addr, *players, fmt.Sprintf("b%s%02d", runID, i))
			if roomOK(results[i]) {
				done.Add(1)
			} else {
				failed.Add(1)
			}
		}(i)

		if i < *rooms-1 {
			select {
			case <-time.After(*ramp):
			case <-ctx.Done():
			}
		}
	}
	wg.Wait()
	close(stop)
	elapsed := time.Since(began)

	// add everything up
	var (
		totalBots, finishedBots, msgs int
		late                          []time.Duration
		reasons                       = map[string]int{}
	)
	n := int(launched.Load()) // rooms are launched in order, so results[:n] are the real ones
	for _, rr := range results[:n] {
		if rr.err != nil {
			reasons[rr.err.Error()]++
		}
		for _, b := range rr.bots {
			totalBots++
			msgs += b.messages
			late = append(late, b.late...)
			if b.finished {
				finishedBots++
			} else if b.err != nil {
				reasons[b.err.Error()]++
			}
		}
	}
	sort.Slice(late, func(i, j int) bool { return late[i] < late[j] })

	fmt.Println()
	fmt.Println("=== summary ===")
	fmt.Printf("rooms:    %d launched, %d finished cleanly, %d failed\n", n, done.Load(), failed.Load())
	fmt.Printf("bots:     %d finished of %d\n", finishedBots, totalBots)
	fmt.Printf("time:     %v (a new room every %v)\n", elapsed.Round(time.Millisecond), *ramp)
	fmt.Printf("messages: %d received (%.0f per second)\n", msgs, float64(msgs)/elapsed.Seconds())
	if len(late) > 0 {
		fmt.Printf("round lateness (%d samples): p50 %s  p99 %s  max %s\n", len(late),
			fmtMs(percentile(late, 0.50)), fmtMs(percentile(late, 0.99)), fmtMs(late[len(late)-1]))
	}
	printReasons(reasons)
}
