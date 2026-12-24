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
type welcomeMsg struct {
	Token string `json:"token"` // our secret, needed to come back after a refresh
}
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

// botPlan says how a bot should misbehave. The zero value means "play normally to the end".
type botPlan struct {
	quitAfter   int // drop the connection for good once this round has been seen (0 = never)
	rejoinAfter int // drop it after this round, then come back with the same token (0 = never)
}

// roomOpts says how a whole room should behave. The zero value means a normal match.
type roomOpts struct {
	plans        []botPlan // one per bot (nil = everyone plays normally)
	abandonLobby bool      // connect the bots, then leave without starting the match
}

// botResult is what one bot did.
type botResult struct {
	name     string
	rounds   int // the highest round number it saw
	messages int // messages received
	finished bool
	left     bool // it left on purpose, because its plan said so
	rejoined bool // it came back after a planned disconnect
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

// dial opens a WebSocket to a party and sends the first message, which carries our token.
// An empty token means "first visit": the server makes us a new identity.
func dial(ctx context.Context, addr, code, name, token string) (*websocket.Conn, error) {
	u := "ws://" + addr + "/ws?code=" + url.QueryEscape(code) + "&name=" + url.QueryEscape(name)
	conn, _, err := websocket.Dial(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	hello, _ := json.Marshal(map[string]string{"token": token})
	if err := conn.Write(ctx, websocket.MessageText, hello); err != nil {
		conn.CloseNow()
		return nil, err
	}
	return conn, nil
}

// runBot plays one player through a match, following its plan.
// ready gets exactly one value: nil once the bot has joined, or the error if it never could.
func runBot(ctx context.Context, addr, code, name string, plan botPlan, ready chan<- error) (res botResult) {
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

	conn, err := dial(ctx, addr, code, name, "")
	if err != nil {
		res.err = fmt.Errorf("connect: %w", err)
		return res
	}
	// a closure, so it closes whichever connection is current when we leave (see rejoin below)
	defer func() { conn.CloseNow() }()

	token := ""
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
			var m welcomeMsg
			json.Unmarshal(data, &m)
			if token == "" {
				token = m.Token // keep the first token: it is who we are
			}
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

			// planned misbehaviour, used by the churn test
			if plan.quitAfter > 0 && m.Round >= plan.quitAfter {
				res.left = true // return drops the connection abruptly, like closing a tab
				return res
			}
			if plan.rejoinAfter > 0 && m.Round >= plan.rejoinAfter && !res.rejoined {
				conn.CloseNow()
				time.Sleep(time.Duration(50+rand.Intn(200)) * time.Millisecond) // gone for a moment
				c2, err := dial(ctx, addr, code, name, token)                   // back, with our own token
				if err != nil {
					res.err = fmt.Errorf("rejoin: %w", err)
					return res
				}
				conn = c2
				res.rejoined = true
				last = time.Time{} // the server replays the last round: don't time it
				continue
			}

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
	code      string
	started   bool
	abandoned bool // the plan was to leave the lobby without starting
	bots      []botResult
	err       error
}

// runRoom creates a party, connects "players" bots, starts the match and waits for it to end.
func runRoom(ctx context.Context, addr string, players int, prefix string, opts roomOpts) (rr roomResult) {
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
			var plan botPlan
			if i < len(opts.plans) {
				plan = opts.plans[i]
			}
			results[i] = runBot(rctx, addr, created.Code, prefix+strconv.Itoa(i), plan, ready)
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

	// the lobby-abandon scenario: everyone leaves without starting, as if they closed their tabs
	if opts.abandonLobby {
		cancel()
		wg.Wait()
		rr.bots, rr.abandoned = results, true
		return rr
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

// roomOK says whether a room ran as planned. Bots that were told to leave count as fine.
func roomOK(rr roomResult) bool {
	if rr.err != nil {
		return false
	}
	if rr.abandoned {
		return true
	}
	if !rr.started || len(rr.bots) == 0 {
		return false
	}
	for _, b := range rr.bots {
		if !b.finished && !b.left {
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

// ---------------- load mode (L2): many rooms at once ----------------

func runLoad(ctx context.Context, addr string, rooms, players int, ramp time.Duration, runID string) {
	var launched, done, failed atomic.Int64
	results := make([]roomResult, rooms)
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
	for i := 0; i < rooms && ctx.Err() == nil; i++ {
		wg.Add(1)
		launched.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = runRoom(ctx, addr, players, fmt.Sprintf("b%s%02d", runID, i), roomOpts{})
			if roomOK(results[i]) {
				done.Add(1)
			} else {
				failed.Add(1)
			}
		}(i)

		if i < rooms-1 {
			select {
			case <-time.After(ramp):
			case <-ctx.Done():
			}
		}
	}
	wg.Wait()
	close(stop)
	elapsed := time.Since(began)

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
	fmt.Printf("time:     %v (a new room every %v)\n", elapsed.Round(time.Millisecond), ramp)
	fmt.Printf("messages: %d received (%.0f per second)\n", msgs, float64(msgs)/elapsed.Seconds())
	if len(late) > 0 {
		fmt.Printf("round lateness (%d samples): p50 %s  p99 %s  max %s\n", len(late),
			fmtMs(percentile(late, 0.50)), fmtMs(percentile(late, 0.99)), fmtMs(late[len(late)-1]))
	}
	printReasons(reasons)
}

// ---------------- churn mode (L3): join, play and leave, over and over ----------------

// chaosFor picks what happens in one churn cycle, and names it for the summary.
func chaosFor(players int) (roomOpts, string) {
	plans := make([]botPlan, players)
	switch r := rand.Intn(100); {
	case r < 50:
		return roomOpts{}, "normal"
	case r < 65: // one player closes their tab mid-match and never comes back
		plans[rand.Intn(players)] = botPlan{quitAfter: 3 + rand.Intn(6)}
		return roomOpts{plans: plans}, "dropout"
	case r < 80: // one player refreshes the page mid-match
		plans[rand.Intn(players)] = botPlan{rejoinAfter: 3 + rand.Intn(6)}
		return roomOpts{plans: plans}, "refresh"
	case r < 90: // everyone connects and leaves without starting
		return roomOpts{abandonLobby: true}, "lobby-abandon"
	default: // everyone leaves mid-match
		for i := range plans {
			plans[i] = botPlan{quitAfter: 3 + rand.Intn(6)}
		}
		return roomOpts{plans: plans}, "all-quit"
	}
}

type tally struct{ n, bad int }

func runChurn(ctx context.Context, addr string, cycles, parallel int, runID string) {
	var launched, completed atomic.Int64
	var mu sync.Mutex // protects the two maps below
	tallies := map[string]*tally{}
	reasons := map[string]int{}

	sem := make(chan struct{}, parallel) // a slot per room allowed to run at the same time
	began := time.Now()

	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				fmt.Printf("[%3.0fs] cycles launched %d, completed %d\n",
					time.Since(began).Seconds(), launched.Load(), completed.Load())
			case <-stop:
				return
			}
		}
	}()

	var wg sync.WaitGroup
launch:
	for c := 0; c < cycles; c++ {
		select {
		case sem <- struct{}{}: // wait for a free slot
		case <-ctx.Done():
			break launch
		}
		wg.Add(1)
		launched.Add(1)
		go func(c int) {
			defer wg.Done()
			defer func() { <-sem }() // give the slot back
			defer completed.Add(1)

			players := 2 + rand.Intn(5) // 2 to 6 players
			opts, kind := chaosFor(players)
			rr := runRoom(ctx, addr, players, fmt.Sprintf("c%s%d", runID, c), opts)

			mu.Lock()
			defer mu.Unlock()
			t := tallies[kind]
			if t == nil {
				t = &tally{}
				tallies[kind] = t
			}
			t.n++
			if !roomOK(rr) {
				t.bad++
				if rr.err != nil {
					reasons[kind+": "+rr.err.Error()]++
				} else {
					reasons[kind+": a bot did not finish"]++
				}
			}
		}(c)
	}
	wg.Wait()
	close(stop)

	fmt.Println()
	fmt.Println("=== churn summary ===")
	fmt.Printf("cycles: %d launched, %d completed in %v\n",
		launched.Load(), completed.Load(), time.Since(began).Round(time.Second))
	kinds := make([]string, 0, len(tallies))
	for k := range tallies {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		fmt.Printf("  %-14s %4d cycles, %d failed\n", k, tallies[k].n, tallies[k].bad)
	}
	printReasons(reasons)
	fmt.Println("now wait 4 minutes, then check that rooms, players and goroutines are back to baseline")
}

func main() {
	addr := flag.String("addr", "localhost:8080", "server address")
	rooms := flag.Int("rooms", 1, "load mode: rooms to run at the same time (1 to 99)")
	players := flag.Int("players", 3, "load mode: bots per room (2 to 8)")
	ramp := flag.Duration("ramp", 300*time.Millisecond, "load mode: pause between starting one room and the next")
	churn := flag.Int("churn", 0, "churn mode: number of join/play/leave cycles (0 = use load mode)")
	parallel := flag.Int("parallel", 8, "churn mode: rooms running at the same time (1 to 40)")
	timeout := flag.Duration("timeout", 15*time.Minute, "give up after this long")
	flag.Parse()

	if *players < 2 || *players > 8 {
		fmt.Println("players must be from 2 to 8")
		return
	}
	if *rooms < 1 || *rooms > 99 {
		fmt.Println("rooms must be from 1 to 99")
		return
	}
	if *churn < 0 || *churn > 9999 {
		fmt.Println("churn must be from 0 to 9999")
		return
	}
	if *parallel < 1 || *parallel > 40 {
		fmt.Println("parallel must be from 1 to 40")
		return
	}

	// names must be unique per run, because the server remembers who owns each name
	runID := fmt.Sprintf("%04x", rand.Intn(1<<16))

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if *churn > 0 {
		runChurn(ctx, *addr, *churn, *parallel, runID)
		return
	}
	runLoad(ctx, *addr, *rooms, *players, *ramp, runID)
}
