package main

import (
	"fmt"
	"reflect"
	"sort"
	"testing"
)

// put places a player on the board at (x, y) and returns it, so a test can read it afterwards.
func put(g *Game, id string, x, y int) *Player {
	p := &Player{ID: id, X: x, Y: y}
	g.Players[id] = p
	return p
}

// sortedDirs returns a sorted copy: the order of ShotFrom is random, because the game
// loops over a map, so tests compare it ignoring order.
func sortedDirs(d []Direction) []Direction {
	out := append([]Direction(nil), d...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ---------------- shooting and scoring ----------------

func TestShotHitsAdjacentPlayer(t *testing.T) {
	// arrange: Al at (5,5), Sam right next to him on the right
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	put(g, "Sam", 6, 5)

	// act: Al shoots right
	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionShoot, Dir: Right}})

	// assert
	if al.Score != UnitsPerKill {
		t.Errorf("Al score = %d, want %d", al.Score, UnitsPerKill)
	}
	if !reflect.DeepEqual(fb["Al"].Shots, []ShotResult{{Dir: Right, Hit: true}}) {
		t.Errorf("Al shots = %v, want one hit to the Right", fb["Al"].Shots)
	}
	if !fb["Sam"].Died {
		t.Error("Sam should have died")
	}
	// ShotFrom is where the shooter stood, seen from the victim: Al was on Sam's left
	if !reflect.DeepEqual(fb["Sam"].ShotFrom, []Direction{Left}) {
		t.Errorf("Sam was shot from %v, want [Left]", fb["Sam"].ShotFrom)
	}
}

func TestShotAtEmptyCellMisses(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	put(g, "Sam", 9, 9)

	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionShoot, Dir: Up}})

	if !reflect.DeepEqual(fb["Al"].Shots, []ShotResult{{Dir: Up, Hit: false}}) {
		t.Errorf("Al shots = %v, want one miss Up", fb["Al"].Shots)
	}
	if al.Score != 0 || fb["Sam"].Died {
		t.Error("a miss must not score or kill anyone")
	}
}

func TestSharedKillSplitsScore(t *testing.T) {
	g := NewGame(12)
	put(g, "Al", 5, 5)
	sam := put(g, "Sam", 4, 5)
	mia := put(g, "Mia", 6, 5)

	// Sam and Mia both shoot Al in the same round
	fb := g.ResolveRound(map[string]Action{
		"Sam": {Type: ActionShoot, Dir: Right},
		"Mia": {Type: ActionShoot, Dir: Left},
	})

	half := UnitsPerKill / 2
	if sam.Score != half || mia.Score != half {
		t.Errorf("scores = %d and %d, want %d each", sam.Score, mia.Score, half)
	}
	if !fb["Al"].Died {
		t.Error("Al should have died")
	}
	want := []Direction{Left, Right} // Sam stood on Al's left, Mia on his right
	if got := sortedDirs(fb["Al"].ShotFrom); !reflect.DeepEqual(got, want) {
		t.Errorf("Al was shot from %v, want %v", got, want)
	}
}

func TestMutualShotsKillBoth(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	sam := put(g, "Sam", 6, 5)

	fb := g.ResolveRound(map[string]Action{
		"Al":  {Type: ActionShoot, Dir: Right},
		"Sam": {Type: ActionShoot, Dir: Left},
	})

	if al.Score != UnitsPerKill || sam.Score != UnitsPerKill {
		t.Errorf("scores = %d and %d, want a full kill each", al.Score, sam.Score)
	}
	if !fb["Al"].Died || !fb["Sam"].Died {
		t.Error("both players should have died")
	}
}

func TestShotsResolveBeforeMoves(t *testing.T) {
	// Sam tries to step away at the same moment Al shoots his cell: the shot still lands
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	put(g, "Sam", 6, 5)

	fb := g.ResolveRound(map[string]Action{
		"Al":  {Type: ActionShoot, Dir: Right},
		"Sam": {Type: ActionMove, Dir: Right},
	})

	if len(fb["Al"].Shots) != 1 || !fb["Al"].Shots[0].Hit {
		t.Errorf("Al shots = %v, want a hit: nobody can dodge by moving", fb["Al"].Shots)
	}
	if !fb["Sam"].Died || al.Score != UnitsPerKill {
		t.Error("Sam should have died and Al should have scored")
	}
}

func TestKillSplitsAreExact(t *testing.T) {
	// a victim can have up to 8 shooters, and the points must divide with nothing left over
	for n := 1; n <= MaxPlayers; n++ {
		if UnitsPerKill%n != 0 {
			t.Errorf("UnitsPerKill = %d does not divide evenly between %d shooters", UnitsPerKill, n)
		}
	}
}

// ---------------- moving ----------------

func TestMoves(t *testing.T) {
	tests := []struct {
		name         string
		startX       int
		startY       int
		others       [][2]int // players standing still on the board
		dir          Direction
		wantX, wantY int
	}{
		{"moves into an empty cell", 5, 5, nil, Right, 6, 5},
		{"moves diagonally", 5, 5, nil, DownRight, 6, 6},
		{"is blocked by another player", 5, 5, [][2]int{{6, 5}}, Right, 5, 5},
		{"is blocked by the top wall", 5, 0, nil, Up, 5, 0},
		{"is blocked by the left wall", 0, 5, nil, Left, 0, 5},
		{"is blocked by the bottom-right corner", 11, 11, nil, DownRight, 11, 11},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGame(12)
			al := put(g, "Al", tc.startX, tc.startY)
			for i, o := range tc.others {
				put(g, fmt.Sprintf("P%d", i), o[0], o[1])
			}

			g.ResolveRound(map[string]Action{"Al": {Type: ActionMove, Dir: tc.dir}})

			if al.X != tc.wantX || al.Y != tc.wantY {
				t.Errorf("Al is at (%d,%d), want (%d,%d)", al.X, al.Y, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestTwoPlayersMovingIntoTheSameCellBothStay(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 4, 5)
	mia := put(g, "Mia", 6, 5)

	// both want (5,5)
	g.ResolveRound(map[string]Action{
		"Al":  {Type: ActionMove, Dir: Right},
		"Mia": {Type: ActionMove, Dir: Left},
	})

	if al.X != 4 || mia.X != 6 {
		t.Errorf("Al at x=%d and Mia at x=%d, want both to stay (4 and 6)", al.X, mia.X)
	}
}

func TestPlayersCannotSwapPlaces(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	sam := put(g, "Sam", 6, 5)

	// each walks into the cell the other stands on at the start of the round
	g.ResolveRound(map[string]Action{
		"Al":  {Type: ActionMove, Dir: Right},
		"Sam": {Type: ActionMove, Dir: Left},
	})

	if al.X != 5 || sam.X != 6 {
		t.Errorf("Al at x=%d and Sam at x=%d, want them unchanged (5 and 6)", al.X, sam.X)
	}
}

func TestRespawnLandsOnAFreeSafeCell(t *testing.T) {
	// respawning is random, so repeat it many times and check the rules, not a position
	for i := 0; i < 200; i++ {
		g := NewGame(12)
		put(g, "Al", 5, 5)
		sam := put(g, "Sam", 6, 5)
		put(g, "Mia", 2, 2)

		g.ResolveRound(map[string]Action{"Al": {Type: ActionShoot, Dir: Right}})

		if !g.inBounds(sam.X, sam.Y) {
			t.Fatalf("respawned off the board at (%d,%d)", sam.X, sam.Y)
		}
		for _, p := range g.Players {
			if p != sam && p.X == sam.X && p.Y == sam.Y {
				t.Fatalf("respawned on top of %s at (%d,%d)", p.ID, sam.X, sam.Y)
			}
		}
		if n := g.enemiesWithin("Sam", sam.X, sam.Y, 2); n != 0 {
			t.Fatalf("respawned with %d enemies within 2 cells, at (%d,%d)", n, sam.X, sam.Y)
		}
	}
}

// ---------------- the double attack and charge ----------------

func TestDoubleAttackHitsBothSides(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	al.Charge = MaxCharge
	put(g, "Sam", 4, 5)
	put(g, "Mia", 6, 5)

	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionDouble, Dir: Left, Dir2: Right}})

	if al.Score != 2*UnitsPerKill {
		t.Errorf("Al score = %d, want %d (two kills)", al.Score, 2*UnitsPerKill)
	}
	if al.Charge != 0 {
		t.Errorf("Al charge = %d, want 0 after using it", al.Charge)
	}
	if len(fb["Al"].Shots) != 2 {
		t.Errorf("Al fired %d shots, want 2", len(fb["Al"].Shots))
	}
	if !reflect.DeepEqual(fb["Sam"].ShotFrom, []Direction{Right}) || !reflect.DeepEqual(fb["Mia"].ShotFrom, []Direction{Left}) {
		t.Errorf("shot from: Sam %v (want [Right]), Mia %v (want [Left])", fb["Sam"].ShotFrom, fb["Mia"].ShotFrom)
	}
}

func TestDoubleAttackIsRefusedWhenNotAllowed(t *testing.T) {
	tests := []struct {
		name       string
		players    int
		charge     int
		dir, dir2  Direction
		wantNotice string
	}{
		{"too few players", 2, MaxCharge, Left, Right, "not enough players to activate this option"},
		{"not charged yet", 3, MaxCharge - 1, Left, Right, "double attack is not charged yet"},
		{"same direction twice", 3, MaxCharge, Left, Left, "pick two different directions"},
	}
	far := [][2]int{{10, 10}, {0, 0}} // other players, nowhere near Al
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGame(12)
			al := put(g, "Al", 5, 5)
			al.Charge = tc.charge
			for i := 1; i < tc.players; i++ {
				put(g, fmt.Sprintf("P%d", i), far[i-1][0], far[i-1][1])
			}

			fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionDouble, Dir: tc.dir, Dir2: tc.dir2}})

			if fb["Al"].Notice != tc.wantNotice {
				t.Errorf("notice = %q, want %q", fb["Al"].Notice, tc.wantNotice)
			}
			if len(fb["Al"].Shots) != 0 || al.Score != 0 {
				t.Error("a refused action must do nothing")
			}
			if want := min(tc.charge+1, MaxCharge); al.Charge != want {
				t.Errorf("charge = %d, want %d: a refused double keeps its charge", al.Charge, want)
			}
		})
	}
}

func TestChargeBuildsUpToTheMaximum(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)

	for round := 1; round <= MaxCharge+2; round++ {
		g.ResolveRound(map[string]Action{}) // nobody does anything
		if want := min(round, MaxCharge); al.Charge != want {
			t.Errorf("after round %d charge = %d, want %d", round, al.Charge, want)
		}
	}
}

func TestRefusedActionDoesNothing(t *testing.T) {
	g := NewGame(12)
	put(g, "Al", 5, 5)
	put(g, "Sam", 6, 5)

	// a direction that does not exist
	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionShoot, Dir: Direction(99)}})

	if fb["Al"].Notice != "invalid direction" {
		t.Errorf("notice = %q, want %q", fb["Al"].Notice, "invalid direction")
	}
	if len(fb["Al"].Shots) != 0 || fb["Sam"].Died {
		t.Error("nothing should have been shot")
	}
	if fb["Al"].DidScan {
		t.Error("a refused action must not turn into a free scan")
	}
}

// ---------------- scanning, alerts and the surge ----------------

func TestScanSeesEnemiesWithinTheRadius(t *testing.T) {
	g := NewGame(12)
	put(g, "Al", 5, 5)
	put(g, "Sam", 6, 5) // 1 away, to the right
	put(g, "Mia", 3, 6) // 2 away: two left, one down
	put(g, "Raj", 9, 9) // far away

	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionSkip}})

	if !fb["Al"].DidScan {
		t.Fatal("Al should have scanned")
	}
	// sorted by row, then column; Raj is outside the radius so he is not listed
	want := []Offset{{1, 0}, {-2, 1}}
	if !reflect.DeepEqual(fb["Al"].Scan, want) {
		t.Errorf("scan = %v, want %v", fb["Al"].Scan, want)
	}
}

func TestScanIsLostWhenShot(t *testing.T) {
	g := NewGame(12)
	put(g, "Al", 5, 5)
	put(g, "Sam", 6, 5)

	fb := g.ResolveRound(map[string]Action{
		"Al":  {Type: ActionSkip},
		"Sam": {Type: ActionShoot, Dir: Left},
	})

	if !fb["Al"].Died {
		t.Fatal("Al should have been shot")
	}
	if fb["Al"].DidScan {
		t.Error("a player who died this round gets no scan")
	}
}

func TestAlertCounts(t *testing.T) {
	g := NewGame(12)
	put(g, "Al", 5, 5)
	put(g, "Sam", 5, 4) // directly above: front
	put(g, "Mia", 4, 5) // directly left: side
	put(g, "Raj", 5, 7) // two below: "2 away"

	v, ok := g.ViewFor("Al")
	if !ok {
		t.Fatal("Al should have a view")
	}
	if v.Front != 1 || v.Back != 0 || v.Sides != 1 || v.Near != 1 {
		t.Errorf("alerts = front %d, back %d, sides %d, near %d; want 1, 0, 1, 1", v.Front, v.Back, v.Sides, v.Near)
	}
}

func TestSurgeReachesPlayersWithinTwoCells(t *testing.T) {
	g := NewGame(12)
	al := put(g, "Al", 5, 5)
	al.Charge = MaxCharge
	put(g, "Sam", 5, 7)   // 2 away: feels it
	put(g, "Raj", 5, 8)   // 3 away: does not
	put(g, "Mia", 10, 10) // far away: does not

	fb := g.ResolveRound(map[string]Action{"Al": {Type: ActionDouble, Dir: Left, Dir2: Right}})

	if !fb["Sam"].Surge {
		t.Error("Sam, 2 cells away, should feel the surge")
	}
	if fb["Raj"].Surge || fb["Mia"].Surge {
		t.Error("players 3 or more cells away must not feel it")
	}
	if fb["Al"].Surge {
		t.Error("the player who fired does not get a surge")
	}
}
