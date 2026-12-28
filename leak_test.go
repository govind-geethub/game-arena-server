package main

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

const (
	leakBoard  = 30 // a big board so there is room to keep enemies far away
	leakMinGap = 6  // enemies start at least this far from Al (they can close 2 per round)
)

// randomFarCell picks a random cell at least leakMinGap away from (ax, ay) that is not taken yet.
func randomFarCell(rng *rand.Rand, ax, ay int, taken map[[2]int]bool) [2]int {
	for {
		c := [2]int{rng.Intn(leakBoard), rng.Intn(leakBoard)}
		if max(abs(c[0]-ax), abs(c[1]-ay)) >= leakMinGap && !taken[c] {
			taken[c] = true
			return c
		}
	}
}

// buildWorld makes a game with Al at (ax, ay) and one enemy on each given cell.
func buildWorld(ax, ay int, enemies [][2]int) *Game {
	g := NewGame(leakBoard)
	put(g, "Al", ax, ay)
	for i, e := range enemies {
		put(g, fmt.Sprintf("E%d", i), e[0], e[1])
	}
	return g
}

// ---------------- 1. the main test: two universes ----------------

func TestHiddenPlayersNeverChangeWhatAlSees(t *testing.T) {
	// A fixed seed means the "random" rounds are the same every run,
	// so a failure can be repeated and debugged.
	rng := rand.New(rand.NewSource(1))

	for trial := 0; trial < 3000; trial++ {
		// Al stands somewhere in the middle of the board
		ax, ay := 8+rng.Intn(14), 8+rng.Intn(14)
		enemyCount := 2 + rng.Intn(7)

		// the SAME actions are used in both universes: only the enemy positions differ
		alAction := Action{Type: ActionSkip}
		switch rng.Intn(3) {
		case 0:
			alAction = Action{Type: ActionMove, Dir: Direction(rng.Intn(int(NumDirections)))}
		case 2:
			alAction = Action{Type: ActionShoot, Dir: Direction(rng.Intn(int(NumDirections)))}
		}
		enemyActions := make([]Action, enemyCount)
		for i := range enemyActions {
			if rng.Intn(2) == 0 {
				enemyActions[i] = Action{Type: ActionMove, Dir: Direction(rng.Intn(int(NumDirections)))}
			} else {
				enemyActions[i] = Action{Type: ActionSkip} // scanning is fine, shooting is not
			}
		}
		actions := func() map[string]Action { // a fresh map each time, in case ResolveRound edits it
			m := map[string]Action{"Al": alAction}
			for i, a := range enemyActions {
				m[fmt.Sprintf("E%d", i)] = a
			}
			return m
		}

		// two different sets of far-away enemy positions
		var worlds [2]*Game
		var positions [2][][2]int
		for w := range worlds {
			taken := map[[2]int]bool{}
			for i := 0; i < enemyCount; i++ {
				positions[w] = append(positions[w], randomFarCell(rng, ax, ay, taken))
			}
			worlds[w] = buildWorld(ax, ay, positions[w])
		}

		var fbs [2]*Feedback
		var views [2]View
		var oks [2]bool
		for w, g := range worlds {
			fbs[w] = g.ResolveRound(actions())["Al"]
			views[w], oks[w] = g.ViewFor("Al")
		}

		if !reflect.DeepEqual(fbs[0], fbs[1]) {
			t.Fatalf("trial %d: Al's feedback depends on where hidden enemies stand\nAl at (%d,%d) action %+v\nenemies A: %v\nenemies B: %v\nfeedback A: %+v\nfeedback B: %+v",
				trial, ax, ay, alAction, positions[0], positions[1], fbs[0], fbs[1])
		}
		if oks[0] != oks[1] || !reflect.DeepEqual(views[0], views[1]) {
			t.Fatalf("trial %d: Al's view depends on where hidden enemies stand\nAl at (%d,%d)\nenemies A: %v\nenemies B: %v\nview A: %+v\nview B: %+v",
				trial, ax, ay, positions[0], positions[1], views[0], views[1])
		}
	}
}

// ---------------- 2. does the check above actually work? ----------------

func TestLeakCheckNoticesARealLeak(t *testing.T) {
	// Sam is far away in one universe and 2 cells away in the other. Al scans,
	// so Al is ALLOWED to learn about Sam in the second one. The comparison must see a difference.
	far := buildWorld(10, 10, [][2]int{{25, 25}})
	close := buildWorld(10, 10, [][2]int{{12, 10}})
	act := func() map[string]Action { return map[string]Action{"Al": {Type: ActionSkip}} }

	a := far.ResolveRound(act())["Al"]
	b := close.ResolveRound(act())["Al"]

	if reflect.DeepEqual(a, b) {
		t.Error("the leak check is blind: it did not notice an enemy that a scan really reveals")
	}
}

// ---------------- 3. the message shapes themselves ----------------

// playerPath walks a type and returns the path to a field that can hold a whole Player
// (and so everybody's position), or "" if there is none.
func playerPath(t reflect.Type, path string, seen map[reflect.Type]bool) string {
	if seen[t] {
		return ""
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Ptr, reflect.Slice, reflect.Array:
		return playerPath(t.Elem(), path+"[]", seen)
	case reflect.Map:
		if p := playerPath(t.Key(), path+"{key}", seen); p != "" {
			return p
		}
		return playerPath(t.Elem(), path+"{value}", seen)
	case reflect.Struct:
		if t == reflect.TypeOf(Player{}) {
			return path
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if p := playerPath(f.Type, path+"."+f.Name, seen); p != "" {
				return p
			}
		}
	}
	return ""
}

func TestMessagesCannotCarryWholePlayers(t *testing.T) {
	for _, v := range []any{Feedback{}, View{}} {
		typ := reflect.TypeOf(v)
		if p := playerPath(typ, typ.Name(), map[reflect.Type]bool{}); p != "" {
			t.Errorf("%s can carry a whole Player, which includes positions", p)
		}
	}
}
