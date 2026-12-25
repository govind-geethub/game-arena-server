package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	MaxPlayers    = 8
	idleTimeout   = 30 * time.Minute
	maxSpectators = 4
	emptyTimeout  = 2 * time.Minute
)

var (
	nameRe       = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
	tokenRe      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	ErrForbidden = errors.New("forbidden")
	ErrNameTaken = errors.New("name already taken")
)

type ScanMsg struct {
	DX int `json:"dx"`
	DY int `json:"dy"`
}

// ----- msg sent to Browsers -----
type WelcomeMsg struct {
	Type  string `json:"type"`
	Token string `json:"token"`
	Name  string `json:"name"`
	UID   string `json:"uid"`
}

type LobbyMsg struct {
	Type    string   `json:"type"`
	Code    string   `json:"code"`
	Players []string `json:"players"`
}

type StartMsg struct {
	Type       string `json:"type"`
	GridSize   int    `json:"gridSize"`
	Rounds     int    `json:"rounds"`
	RoundMs    int    `json:"roundMs"`
	Players    int    `json:"players"`
	ScanRadius int    `json:"scanRadius"`
}

type ShotMsg struct {
	Dir string `json:"dir"`
	Hit bool   `json:"hit"`
}

// RoundMsg is one player's private info
// ViewFor + Feedback
type RoundMsg struct {
	Type     string    `json:"type"`
	Round    int       `json:"round"`
	X        int       `json:"x"`
	Y        int       `json:"y"`
	Charge   int       `json:"charge"`
	Front    int       `json:"front"`
	Back     int       `json:"back"`
	Sides    int       `json:"sides"`
	Near     int       `json:"near"`
	Score    float64   `json:"score"`
	Shots    []ShotMsg `json:"shots"`
	ShotFrom []string  `json:"shotFrom"`
	Died     bool      `json:"died"`
	DidScan  bool      `json:"didScan"`
	Scan     []ScanMsg `json:"scan"`
	Notice   string    `json:"notice"`
	Surge    bool      `json:"surge"`
}

type ScoreMsg struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type EndMsg struct {
	Type   string     `json:"type"`
	Scores []ScoreMsg `json:"scores"`
}

type ErrorMsg struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type GodPlayer struct {
	Name    string    `json:"name"`
	X       int       `json:"x"`
	Y       int       `json:"y"`
	Charge  int       `json:"charge"`
	Score   float64   `json:"score"`
	Died    bool      `json:"died"`
	DidScan bool      `json:"didScan"`
	Shots   []ShotMsg `json:"shots"`
}

type GodMsg struct {
	Type     string      `json:"type"`
	Round    int         `json:"round"`
	GridSize int         `json:"gridSize"`
	Rounds   int         `json:"rounds"`
	Players  []GodPlayer `json:"players"`
}

// ---- client ----

type Client struct {
	ID    string
	send  chan []byte
	done  chan struct{}
	once  sync.Once
	owner string
}

func newClient(id string) *Client {
	return &Client{ID: id, send: make(chan []byte, 16), done: make(chan struct{})}
}

// Send never blocks, if client is too slow its msg is skipped
func (c *Client) Send(msg any) {

	select {
	case <-c.done:
		return // connection is closed: nobody to send to, so don't build or count the msg
	default:
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}

	select {
	case c.send <- b:
	default:
		metricDropped.Inc() // client's buffer is full: msg lost
	}
}

func (c *Client) Close() { c.once.Do(func() { close(c.done) }) }

// ---- room ----
type Room struct {
	code       string
	hostToken  string
	roundLen   time.Duration
	maxRounds  int
	createdAt  time.Time
	emptySince time.Time
	onDone     func()
	store      *Store

	mu         sync.Mutex
	clients    map[string]*Client
	started    bool
	finished   bool
	game       *Game
	server     *Server
	spectators map[*Client]bool
	curRound   int
	tokens     map[string]string // token -> player name
	uids       map[string]string
	lastRound  map[string]RoundMsg     // new update per player, for rejoining
	lastGod    *GodMsg                 // newest full picture, for late spectators
	startMsg   StartMsg                // for rejoining and late spectators
	stats      map[string]*PlayerMatch // per-player counters during the match, by name
}

func NewRoom(code, hostToken string, roundLen time.Duration, maxRounds int, store *Store) *Room {
	return &Room{
		code:       code,
		hostToken:  hostToken,
		roundLen:   roundLen,
		maxRounds:  maxRounds,
		store:      store,
		createdAt:  time.Now(),
		emptySince: time.Now(),
		clients:    make(map[string]*Client),
		spectators: make(map[*Client]bool),
		tokens:     make(map[string]string),
		uids:       make(map[string]string),
		lastRound:  make(map[string]RoundMsg),
		stats:      make(map[string]*PlayerMatch),
	}
}

func (r *Room) lobbyLocked() LobbyMsg {
	names := make([]string, 0, len(r.clients))
	for name := range r.clients {
		names = append(names, name)
	}

	sort.Strings(names)
	return LobbyMsg{Type: "lobby", Code: r.code, Players: names}
}

func (r *Room) broadcastLocked(msg any) {
	for _, c := range r.clients {
		c.Send(msg)
	}

	for c := range r.spectators {
		c.Send(msg)
	}
}

// Join adds a player, or lets a known player (same identity) come back.
// The name has already been claimed in Redis by the caller (see ws.go).
func (r *Room) Join(name string, id Identity) (*Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// a known identity means this player was here before (refresh or lost connection)
	if oldName, known := r.tokens[id.Hash]; known {
		return r.rejoinLocked(oldName, id)
	}

	if !nameRe.MatchString(name) {
		return nil, errors.New("name must be 1-16 letters, digits or underscores")
	}
	if r.started {
		return nil, errors.New("match already started")
	}
	if len(r.clients) >= MaxPlayers {
		return nil, errors.New("party is full")
	}
	if r.nameInUseLocked(name) { // "Al", "AL" and "al" count as the same name
		return nil, ErrNameTaken
	}

	r.tokens[id.Hash] = name
	r.uids[id.Hash] = id.UID

	c := newClient(name)
	c.owner = id.Hash
	r.clients[name] = c
	c.Send(WelcomeMsg{Type: "welcome", Token: id.Token, Name: name, UID: id.UID})
	r.broadcastLocked(r.lobbyLocked())
	return c, nil
}

// rejoinLocked puts a returning player back on a fresh connection.
func (r *Room) rejoinLocked(name string, id Identity) (*Client, error) {
	if old := r.clients[name]; old != nil {
		old.Close() // the older connection (for example a second tab) is dropped
	}

	c := newClient(name)
	c.owner = id.Hash
	r.clients[name] = c
	c.Send(WelcomeMsg{Type: "welcome", Token: id.Token, Name: name, UID: r.uids[id.Hash]})

	if r.started {
		c.Send(r.startMsg)
		if m, ok := r.lastRound[name]; ok {
			c.Send(m)
		}
	} else {
		r.broadcastLocked(r.lobbyLocked())
	}
	return c, nil
}

// Knows reports whether this identity is already in the room (a refresh).
func (r *Room) Knows(hash string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.tokens[hash]
	return ok
}

// NameInUse reports whether a name is taken in this room, ignoring upper/lower case.
func (r *Room) NameInUse(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nameInUseLocked(name)
}

func (r *Room) nameInUseLocked(name string) bool {
	for n := range r.clients {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// Leave removes the player from the party
func (r *Room) Leave(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.started {
		return
	}

	if r.clients[c.ID] == c {
		delete(r.clients, c.ID)
		r.broadcastLocked(r.lobbyLocked())
		delete(r.tokens, c.owner)
		delete(r.uids, c.owner)

		if len(r.clients) == 0 {
			r.emptySince = time.Now() // last player left start the countdown
		}
	}
}

// Submit passes players' action to match
func (r *Room) Submit(id string, a Action) {
	r.mu.Lock()
	s, done := r.server, r.finished
	r.mu.Unlock()

	if s != nil && !done {
		s.Submit(Input{PlayerID: id, Action: a})
	}
}

// sendRondLocked builds one player's own update
func (r *Room) sendRoundLocked(round int, id string, c *Client, f *Feedback) {
	v, ok := r.game.ViewFor(id)
	if !ok {
		return
	}

	if f == nil {
		f = &Feedback{}
	}
	shots := make([]ShotMsg, 0, len(f.Shots))
	for _, s := range f.Shots {
		shots = append(shots, ShotMsg{Dir: s.Dir.String(), Hit: s.Hit})
	}
	msg := RoundMsg{
		Type: "round", Round: round,
		X: v.X, Y: v.Y, Charge: v.Charge,
		Front: v.Front, Back: v.Back, Sides: v.Sides, Near: v.Near,
		Score:    float64(r.game.Players[id].Score) / UnitsPerKill,
		Shots:    shots,
		ShotFrom: dirNames(f.ShotFrom),
		Died:     f.Died,
		DidScan:  f.DidScan,
		Scan:     scanMsgs(f.Scan),
		Notice:   f.Notice,
		Surge:    f.Surge,
	}
	r.lastRound[id] = msg
	c.Send(msg)
}

func scanMsgs(offs []Offset) []ScanMsg {
	out := make([]ScanMsg, 0, len(offs)) // never nil, so the JSON is [] and not null
	for _, o := range offs {
		out = append(out, ScanMsg{DX: o.DX, DY: o.DY})
	}
	return out
}

func dirNames(dirs []Direction) []string {
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, d.String())
	}
	return out
}

// Start runs the match done only by host
func (r *Room) Start(token string) error {
	if subtle.ConstantTimeCompare([]byte(token), []byte(r.hostToken)) != 1 {
		return ErrForbidden
	}

	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return errors.New("Match already started")
	}

	if len(r.clients) < 2 {
		r.mu.Unlock()
		return errors.New("Need atleast 2 players")
	}

	game := NewGame(GridSizeFor(len(r.clients)))
	for id := range r.clients {
		game.AddPlayer(id)
	}
	srv := NewServer(game, r.roundLen)
	srv.OnRound = r.onRound
	r.game, r.server, r.started = game, srv, true
	metricMatchesStarted.Inc()

	r.startMsg = StartMsg{
		Type:       "start",
		GridSize:   game.Size,
		Rounds:     r.maxRounds,
		RoundMs:    int(r.roundLen / time.Millisecond),
		Players:    len(game.Players),
		ScanRadius: ScanRadius,
	}
	r.broadcastLocked(r.startMsg)

	// round 0 everyone gets their own position
	for id, c := range r.clients {
		r.sendRoundLocked(0, id, c, nil)
	}
	r.sendGodLocked(0, nil)
	r.mu.Unlock()

	go func() {
		srv.Run(context.Background(), r.maxRounds)
		r.finish()
	}()
	return nil
}

// onRound runs on the match loop after every round
func (r *Room) onRound(round int, fb map[string]*Feedback) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.curRound = round

	// count every player's numbers for this round (the saving happens once, at the end)
	for id, f := range fb {
		st := r.stats[id]
		if st == nil {
			st = &PlayerMatch{Name: id}
			r.stats[id] = st
		}
		st.Shots += len(f.Shots)
		for _, shot := range f.Shots {
			if shot.Hit {
				st.Hits++
			}
		}
		if len(f.Shots) == 2 { // a double attack always fires two shots
			st.Doubles++
		}
		if f.Died {
			st.Deaths++
		}
		if f.DidScan {
			st.Scans++
			if len(f.Scan) > 0 {
				st.ScanFound++
			}
		}
	}

	for id, c := range r.clients {
		r.sendRoundLocked(round, id, c, fb[id])
	}
	r.sendGodLocked(round, fb)
}

// finish gives out the final scores, highest first, then cleans up
func (r *Room) finish() {
	metricMatchesFinished.Inc()
	r.mu.Lock()
	scores := make([]ScoreMsg, 0, len(r.game.Players))
	for id, p := range r.game.Players {
		scores = append(scores, ScoreMsg{Name: id, Score: float64(p.Score) / UnitsPerKill})
	}

	sort.Slice(scores, func(i, j int) bool {
		if scores[i].Score != scores[j].Score {
			return scores[i].Score > scores[j].Score
		}
		return scores[i].Name < scores[j].Name
	})

	r.finished = true
	r.broadcastLocked(EndMsg{Type: "end", Scores: scores})
	results := r.resultsLocked()
	r.mu.Unlock()

	go r.store.SaveMatch(results) // after the end message, in the background: never delays players
	if r.onDone != nil {
		r.onDone()
	}
	time.AfterFunc(10*time.Second, r.Shutdown)
}

// resultsLocked copies each player's final numbers together with their identity hash.
// It runs under the room lock and returns plain values, so saving can happen after unlocking.
func (r *Room) resultsLocked() []PlayerMatch {
	var out []PlayerMatch
	for hash, name := range r.tokens { // identity hash -> the name that player used
		p := r.game.Players[name]
		if p == nil {
			continue
		}
		res := PlayerMatch{Name: name}
		if st := r.stats[name]; st != nil {
			res = *st // a copy, not a pointer: later changes can't reach it
		}
		res.Hash = hash
		res.Points = p.Score
		out = append(out, res)
	}
	return out
}

// idleExpired reports whether an unstarted party should be removed:
// it is too old, or it has been empty for a while.
func (r *Room) idleExpired(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return false
	}
	if now.Sub(r.createdAt) > idleTimeout {
		return true
	}
	// the grace period also covers the short gap between creating a party and its host connecting
	return len(r.clients) == 0 && now.Sub(r.emptySince) > emptyTimeout
}

func (r *Room) Shutdown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.clients {
		c.Close()
	}
	for c := range r.spectators {
		c.Close()
	}
}

//-------- God's Eye --------

// every player position
// only to spectators
func (r *Room) godSnapshotLocked(round int, fb map[string]*Feedback) GodMsg {
	msg := GodMsg{Type: "god", Round: round, GridSize: r.game.Size, Rounds: r.maxRounds}
	names := make([]string, 0, len(r.game.Players))
	for id := range r.game.Players {
		names = append(names, id)
	}
	sort.Strings(names)
	for _, id := range names {
		p := r.game.Players[id]
		gp := GodPlayer{
			Name: id, X: p.X, Y: p.Y, Charge: p.Charge,
			Score: float64(p.Score) / UnitsPerKill,
			Shots: []ShotMsg{},
		}

		if f := fb[id]; f != nil {
			gp.Died, gp.DidScan = f.Died, f.DidScan
			for _, s := range f.Shots {
				gp.Shots = append(gp.Shots, ShotMsg{Dir: s.Dir.String(), Hit: s.Hit})
			}
		}
		msg.Players = append(msg.Players, gp)
	}
	return msg
}

func (r *Room) sendGodLocked(round int, fb map[string]*Feedback) {
	snap := r.godSnapshotLocked(round, fb)
	r.lastGod = &snap
	for c := range r.spectators {
		c.Send(snap)
	}
}

// Spectate adds a read-only viewer
func (r *Room) Spectate(token string) (*Client, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(r.hostToken)) != 1 {
		return nil, ErrForbidden
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.spectators) >= maxSpectators {
		return nil, errors.New("Too many spectators")
	}

	c := newClient("spectator")
	r.spectators[c] = true
	c.Send(r.lobbyLocked())

	if r.started {
		c.Send(r.startMsg)
		if r.lastGod != nil {
			c.Send(*r.lastGod)
		}
	}
	return c, nil
}

func (r *Room) DropSpectator(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.spectators, c)
}
