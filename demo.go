package main

import (
	"context"
	"fmt"
	"math/rand"
	"time"
)

func place(g *Game, id string, x, y int) {
	g.Players[id] = &Player{ID: id, X: x, Y: y}
}

func demo() {
	g := NewGame(12)

	// test 1: double attack
	place(g, "Al", 5, 5)
	g.Players["Al"].Charge = MaxCharge
	place(g, "Sam", 4, 5)
	place(g, "Mia", 6, 5)

	fb := g.ResolveRound(map[string]Action{
		"Al": {Type: ActionDouble, Dir: Left, Dir2: Right},
	})

	fmt.Println("Double Attack: Al score", float64(g.Players["Al"].Score)/UnitsPerKill, "charge", g.Players["Al"].Charge)
	fmt.Println("Sam shot from:", fb["Sam"].ShotFrom, "Mia shot from", fb["Mia"].ShotFrom)

	// Test 2: shared kill
	place(g, "Al", 5, 5)
	place(g, "Sam", 4, 5)
	place(g, "Mia", 6, 5)
	g.ResolveRound(map[string]Action{
		"Sam": {Type: ActionShoot, Dir: Right},
		"Mia": {Type: ActionShoot, Dir: Left},
	})
	fmt.Println("Shared Kill: Sam", float64(g.Players["Sam"].Score)/UnitsPerKill)

	// Test 3: Sector alerts
	place(g, "Al", 5, 5)
	place(g, "Sam", 5, 4)
	place(g, "Mia", 4, 5)
	place(g, "Raj", 5, 7)

	v, _ := g.ViewFor("Al")
	fmt.Println("Alerts: Front", v.Front, "Back", v.Back, "Sides", v.Sides, "Near", v.Near)

	// test 4: surge reaches players within 2 cells only
	g = NewGame(12)
	place(g, "Al", 5, 5)
	g.Players["Al"].Charge = MaxCharge
	place(g, "Sam", 5, 7)
	place(g, "Mia", 10, 10)

	fb = g.ResolveRound(map[string]Action{
		"Al": {Type: ActionDouble, Dir: Left, Dir2: Right},
	})
	fmt.Println("Surge: Al", fb["Al"].Surge, "Sam", fb["Sam"].Surge, "Mia", fb["Mia"].Surge)

	// test 5: a returning identity gets the same player back
	room := NewRoom("TEST01", "hosttoken", time.Second, 5, nil)
	al := identityFor("") // first visit: a fresh token
	c1, _ := room.Join("Al", al)
	room.Join("Sam", identityFor(""))
	c2, err := room.Join("", identityFor(al.Token)) // Al refreshes: same token, no name
	closed := false
	select {
	case <-c1.done:
		closed = true
	default:
	}
	fmt.Println("Rejoin: name", c2.ID, "same identity", c2.owner == al.Hash, "old closed", closed, "err", err)
	_, err = room.Join("al", identityFor("")) // a stranger, same name in other case
	fmt.Println("Rejoin: same name in other case, new person ->", err)

	// test 6: the hash is long, the uid is short and stable
	h := hashToken(al.Token)
	fmt.Println("Identity: hash", len(h), "chars, uid", uidFromHash(h, 0),
		"same again", uidFromHash(h, 0) == uidFromHash(h, 0),
		"other attempt differs", uidFromHash(h, 0) != uidFromHash(h, 1))

	// test 7: suggestions skip names already used in the room
	var noStore *Store
	fmt.Println("Suggest:", noStore.SuggestNames("Al", 3, func(n string) bool { return n == "Al1" }))

	// test 8: Elo with equal ratings, 3 players, scores 2 / 1 / 0
	d := eloDeltas([]float64{1000, 1000, 1000}, []int{2, 1, 0})
	fmt.Printf("Elo: %.1f %.1f %.1f sum %.1f\n", d[0], d[1], d[2], d[0]+d[1]+d[2])

	// test 9: a favourite (1400) against an underdog (1000)
	win := eloDeltas([]float64{1400, 1000}, []int{1, 0})
	lose := eloDeltas([]float64{1400, 1000}, []int{0, 1})
	fmt.Printf("Elo: favourite wins %+.1f, loses %+.1f\n", win[0], lose[0])

	// test 10: the weekly board rolls over on Monday, UTC
	fmt.Println("Week:", weekKey(time.Date(2026, 12, 13, 23, 59, 59, 0, time.UTC)),
		weekKey(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)))

	// test 11: scan sees enemies up to 2 cells away, as exact offsets
	g = NewGame(12)
	place(g, "Al", 5, 5)
	place(g, "Sam", 6, 5) // 1 away, to the right
	place(g, "Mia", 3, 6) // 2 away, left and down
	place(g, "Raj", 9, 9) // far away
	fb = g.ResolveRound(map[string]Action{"Al": {Type: ActionSkip}})
	fmt.Println("Scan:", fb["Al"].Scan)
}

// bot sends inputs
// channel just reads it so no race condition around diff. goroutines
func bot(ctx context.Context, s *Server, id string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(50+rand.Intn(150)) * time.Millisecond):
			s.Submit(Input{PlayerID: id, Action: Action{
				Type: ActionType(rand.Intn(4)),
				Dir:  Direction(rand.Intn(NumDirections)),
				Dir2: Direction(rand.Intn(NumDirections)),
			}})
		}
	}
}

func runDemo() {
	demo()
	fmt.Println("---- Bot Match ----")

	ids := []string{"Al", "Sam", "Mia", "Raj", "Sia"}
	game := NewGame(5)

	for _, id := range ids {
		game.AddPlayer(id)
	}

	s := NewServer(game, 200*time.Millisecond)
	s.OnRound = func(round int, fb map[string]*Feedback) {
		for id, f := range fb {
			for _, shot := range f.Shots {
				if shot.Hit {
					fmt.Printf("Round %d: %s hit someone (%v)\n", round, id, shot.Dir)
				}
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	for _, id := range ids {
		go bot(ctx, s, id)
	}

	s.Run(ctx, 60)
	cancel()

	fmt.Println("Final Scores")
	for _, id := range ids {
		p := game.Players[id]
		fmt.Printf("%s, %.2f points\n", id, float64(p.Score)/UnitsPerKill)
	}
}
