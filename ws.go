package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// ClientMsg: browser sends to each client: one action per msg
type ClientMsg struct {
	Action string `json:"action"`
	Dir    string `json:"dir"`
	Dir2   string `json:"dir2"`
}

func parseDir(s string) (Direction, bool) {
	for d := Direction(0); d < NumDirections; d++ {
		if d.String() == s {
			return d, true
		}
	}
	return 0, false
}

// parseAction checks browser msg then into Action
func parseAction(m ClientMsg) (Action, bool) {
	switch m.Action {
	case "skip":
		return Action{Type: ActionSkip}, true
	case "move", "shoot":
		d, ok := parseDir(m.Dir)
		if !ok {
			return Action{}, false
		}
		t := ActionMove
		if m.Action == "shoot" {
			t = ActionShoot
		}
		return Action{Type: t, Dir: d}, true
	case "double":
		d1, ok1 := parseDir(m.Dir)
		d2, ok2 := parseDir(m.Dir2)

		if !ok1 || !ok2 {
			return Action{}, false
		}
		return Action{Type: ActionDouble, Dir: d1, Dir2: d2}, true
	}
	return Action{}, false
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func refuse(ctx context.Context, conn *websocket.Conn, msg string) {
	b, _ := json.Marshal(ErrorMsg{Type: "error", Message: msg})
	conn.Write(ctx, websocket.MessageText, b)
	conn.Close(websocket.StatusPolicyViolation, "Refused")
}

// HandleWS for on player: /ws?code=XXXXXX&name=Al
func (l *Lobby) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}

	defer conn.CloseNow()
	conn.SetReadLimit(1024) // no browser msg needs more than this

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ip := clientIP(r)
	if l.Blocked(ip) {
		refuse(ctx, conn, "Too Many Wrong Codes, Wait a Minute!")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	room := l.Get(code)
	if room == nil {
		l.RecordFail(ip)
		refuse(ctx, conn, "Party Not Found!")
		return
	}

	// token will arrive in the msg not in URL
	// if nothing arrives under 5s, connection drops
	timer := time.AfterFunc(5*time.Second, cancel)
	_, data, err := conn.Read(ctx)
	timer.Stop()
	if err != nil {
		return
	}
	var hello struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(data, &hello) != nil {
		refuse(ctx, conn, "bad request")
		return
	}

	name := r.URL.Query().Get("name")
	id := identityFor(hello.Token) // hash it; a first visit gets a fresh token

	// a player already in this room is only refreshing: nothing to claim
	if !room.Knows(id.Hash) {
		if !nameRe.MatchString(name) {
			refuse(ctx, conn, "name must be 1-16 letters, digits or underscores")
			return
		}
		// ask Redis who owns this name (a nil or unreachable store just lets them in)
		claim := l.store.ClaimName(name, id.Hash)
		switch claim.Result {
		case ClaimTaken:
			refuse(ctx, conn, nameTakenMessage(l.store, room, name))
			return
		case ClaimWrongName:
			refuse(ctx, conn, "this identity is registered as "+claim.Registered+": use that name")
			return
		}
		id.UID = claim.UID
	}

	c, err := room.Join(name, id)
	if err != nil {
		if errors.Is(err, ErrNameTaken) {
			refuse(ctx, conn, nameTakenMessage(l.store, room, name))
		} else {
			refuse(ctx, conn, err.Error())
		}
		return
	}

	metricPlayers.Inc()       // one more live connection
	defer metricPlayers.Dec() // and one fewer when this handler returns

	defer room.Leave(c)
	defer c.Close() // connecton is over: room stops queueing
	go writeLoop(ctx, cancel, conn, c)

	// Reader: turns this player's msg -> action
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}

		var m ClientMsg
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if a, ok := parseAction(m); ok {
			room.Submit(c.ID, a)
		}
	}
}

// nameTakenMessage builds the refusal text, with free alternatives when we can find some.
func nameTakenMessage(store *Store, room *Room, name string) string {
	msg := "name already taken"
	if sug := store.SuggestNames(name, 3, room.NameInUse); len(sug) > 0 {
		msg += ". Try: " + strings.Join(sug, ", ")
	}
	return msg
}

// sends client's queued msg over connection
func writeLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, c *Client) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			cancel()
			return
		case b := <-c.send:
			wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, b)
			wcancel()
			if err != nil {
				cancel()
				return
			}
		}
	}
}

// HandleSpectate serves only host's read only view
// 1st msg will be : {"token": "..."}
func (l *Lobby) HandleSpectate(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}

	defer conn.CloseNow()
	conn.SetReadLimit(1024)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ip := clientIP(r)
	if l.Blocked(ip) {
		refuse(ctx, conn, "too many failed attempts, wait a minute")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	room := l.Get(code)
	if room == nil {
		l.RecordFail(ip)
		refuse(ctx, conn, "party not found")
		return
	}

	// token arrives in first msg not in URL
	// if not in 5s it arrives, connection dropped
	timer := time.AfterFunc(5*time.Second, cancel)
	_, data, err := conn.Read(ctx)
	timer.Stop()
	if err != nil {
		return
	}
	var auth struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(data, &auth) != nil {
		refuse(ctx, conn, "bad request")
		return
	}

	c, err := room.Spectate(auth.Token)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			l.RecordFail(ip)
			refuse(ctx, conn, "forbidden")
		} else {
			refuse(ctx, conn, err.Error())
		}
		return
	}

	defer room.DropSpectator(c)
	go writeLoop(ctx, cancel, conn, c)

	// read only: anything viewer sends ignored
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	}
}
