package core

import (
	"reflect"
	"testing"
)

// runGameLog collects every snapshot emitted by RunGameWithLog for one
// game on the simple big-money priorities from testPriorities().
func runGameLog(t *testing.T, seed int64, p1First bool) (GameResult, []TurnSnapshot) {
	t.Helper()
	var log []TurnSnapshot
	result, err := RunGameWithLog(seed, p1First, testPriorities(), testPriorities(), func(snap TurnSnapshot) {
		log = append(log, snap)
	})
	if err != nil {
		t.Fatalf("RunGameWithLog(seed=%d): %v", seed, err)
	}
	return result, log
}

func cloneIntMap(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// cloneTurnSnapshots deep-copies a snapshot log (the snapshots
// themselves are already deep copies of engine state; this protects
// the test's expected value from the deliberate mutations below).
func cloneTurnSnapshots(in []TurnSnapshot) []TurnSnapshot {
	out := make([]TurnSnapshot, len(in))
	for i, snap := range in {
		out[i] = snap
		out[i].Cards = cloneIntMap(snap.Cards)
		out[i].Supply = cloneIntMap(snap.Supply)
		out[i].QueueFronts = cloneStringMap(snap.QueueFronts)
		out[i].QueueLens = cloneIntMap(snap.QueueLens)
		out[i].Landscapes = append([]string{}, snap.Landscapes...)
		out[i].Traits = cloneStringMap(snap.Traits)
	}
	return out
}

func sumIntMap(m map[string]int) int {
	total := 0
	for _, n := range m {
		total += n
	}
	return total
}

// Determinism proof, part 1: for seeds 1..30 the logged game, the
// nil-emit logged game, and plain RunGame all return the same result.
// testPriorities() is the simple big-money set (province/gold/silver
// buys) shared by both players.
func TestRunGameWithLogMatchesRunGame(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		plain, err := RunGame(seed, true, testPriorities(), testPriorities())
		if err != nil {
			t.Fatalf("seed %d: RunGame: %v", seed, err)
		}
		logged, log := runGameLog(t, seed, true)
		if logged != plain {
			t.Fatalf("seed %d: RunGameWithLog result %v != RunGame result %v", seed, logged, plain)
		}
		if len(log) < 2 {
			t.Fatalf("seed %d: got %d snapshots, want at least the 2 game_start snapshots", seed, len(log))
		}
		nilLogged, err := RunGameWithLog(seed, true, testPriorities(), testPriorities(), nil)
		if err != nil {
			t.Fatalf("seed %d: RunGameWithLog(nil emit): %v", seed, err)
		}
		if nilLogged != plain {
			t.Fatalf("seed %d: RunGameWithLog(nil emit) result %v != RunGame result %v", seed, nilLogged, plain)
		}
	}
}

// Snapshot count/order: exactly 2 game_start snapshots (p1, p2,
// TurnNumber 0), then one turn_start snapshot per Turn taken. Turns
// skipped via SkipNextTurn never call Turn, so per-player turn_start
// TurnNumbers are exactly 1, 2, 3, ... with no gaps (extra turns and
// Fleet turns count like ordinary turns). Also covers p1First=false:
// game_start order stays p1,p2 while the first turn_start is p2's.
func TestRunGameWithLogSnapshotCountAndOrder(t *testing.T) {
	check := func(t *testing.T, seed int64, p1First bool, firstTaker int) {
		t.Helper()
		_, log := runGameLog(t, seed, p1First)
		if len(log) < 3 {
			t.Fatalf("seed %d p1First=%v: got %d snapshots, want >= 3", seed, p1First, len(log))
		}
		if log[0].Phase != "game_start" || log[0].PlayerIndex != 0 || log[0].TurnNumber != 0 {
			t.Fatalf("seed %d: snapshot[0] = %+v, want game_start p1 turn 0", seed, log[0])
		}
		if log[1].Phase != "game_start" || log[1].PlayerIndex != 1 || log[1].TurnNumber != 0 {
			t.Fatalf("seed %d: snapshot[1] = %+v, want game_start p2 turn 0", seed, log[1])
		}
		if log[2].Phase != "turn_start" || log[2].PlayerIndex != firstTaker {
			t.Fatalf("seed %d p1First=%v: snapshot[2] = phase %q player %d, want turn_start player %d",
				seed, p1First, log[2].Phase, log[2].PlayerIndex, firstTaker)
		}
		next := map[int]int{0: 1, 1: 1}
		for i, snap := range log[2:] {
			if snap.Phase != "turn_start" {
				t.Fatalf("seed %d: snapshot[%d].Phase = %q, want turn_start", seed, i+2, snap.Phase)
			}
			if snap.PlayerIndex != 0 && snap.PlayerIndex != 1 {
				t.Fatalf("seed %d: snapshot[%d].PlayerIndex = %d, want 0 or 1", seed, i+2, snap.PlayerIndex)
			}
			if snap.TurnNumber != next[snap.PlayerIndex] {
				t.Fatalf("seed %d: snapshot[%d] player %d TurnNumber = %d, want %d (consecutive from 1)",
					seed, i+2, snap.PlayerIndex, snap.TurnNumber, next[snap.PlayerIndex])
			}
			next[snap.PlayerIndex]++
			if snap.Cards == nil || snap.Supply == nil || snap.QueueFronts == nil || snap.QueueLens == nil || snap.Landscapes == nil || snap.Traits == nil {
				t.Fatalf("seed %d: snapshot[%d] has a nil map/slice (Cards/Supply/QueueFronts/QueueLens/Landscapes/Traits must be non-nil)", seed, i+2)
			}
			if snap.Supply["province"] <= 0 && snap.TurnNumber == 1 {
				// Province pile exists from setup; on turn 1 it cannot
				// have been emptied by the taker yet.
				t.Fatalf("seed %d: snapshot[%d] Supply[province] = %d on turn 1, want > 0", seed, i+2, snap.Supply["province"])
			}
		}
		turns := (next[0] - 1) + (next[1] - 1)
		if len(log)-2 != turns {
			t.Fatalf("seed %d: %d turn snapshots but per-player turn counts sum to %d", seed, len(log)-2, turns)
		}
		if next[0] < 2 || next[1] < 2 {
			t.Fatalf("seed %d: both players should have taken turns, counts p1=%d p2=%d", seed, next[0]-1, next[1]-1)
		}
	}
	t.Run("p1First", func(t *testing.T) { check(t, 7, true, 0) })
	t.Run("p2First", func(t *testing.T) { check(t, 7, false, 1) })
}

// Deep-copy independence, deterministic proof:
//  1. Run once, keep an expected deep copy of the log, then mutate
//     every map of every captured snapshot (insert sentinels, stomp
//     province/copper). Re-running the same seed must reproduce the
//     expected log bit-for-bit (reflect.DeepEqual): snapshot maps are
//     copies, so the mutations cannot leak into engine state or into
//     a later run.
//  2. Emission-time check: a callback that retains the first
//     snapshot's Cards map must still see the turn-0 deck sum after
//     the game ends (deck grows during play; an aliased map would
//     change under it), and the game result is unchanged.
func TestRunGameWithLogDeepCopyIndependence(t *testing.T) {
	const seed = 3
	result1, log1 := runGameLog(t, seed, true)
	expected := cloneTurnSnapshots(log1)

	for i := range log1 {
		log1[i].Cards["__snapshot_mutation__"] = 999
		log1[i].Cards["copper"] = 999
		log1[i].Supply["__snapshot_mutation__"] = 999
		log1[i].Supply["province"] = 999
		log1[i].QueueFronts["__snapshot_mutation__"] = "province"
		log1[i].QueueLens["__snapshot_mutation__"] = 999
		log1[i].Landscapes = append(log1[i].Landscapes, "__snapshot_mutation__")
		log1[i].Traits["__snapshot_mutation__"] = "province"
	}
	if reflect.DeepEqual(log1, expected) {
		t.Fatal("mutation had no effect on the captured log; test is not exercising the copies")
	}

	result2, log2 := runGameLog(t, seed, true)
	if result2 != result1 {
		t.Fatalf("re-run result %v != first result %v", result2, result1)
	}
	if !reflect.DeepEqual(expected, log2) {
		t.Fatal("re-run log differs from the pre-mutation log: snapshot mutations leaked into engine state")
	}

	var firstCards map[string]int
	firstSum := -1
	result3, err := RunGameWithLog(seed, true, testPriorities(), testPriorities(), func(snap TurnSnapshot) {
		if firstCards == nil {
			firstCards = snap.Cards
			firstSum = sumIntMap(snap.Cards)
		}
	})
	if err != nil {
		t.Fatalf("emission-time run: %v", err)
	}
	if result3 != result1 {
		t.Fatalf("emission-time run result %v != first result %v", result3, result1)
	}
	if got := sumIntMap(firstCards); got != firstSum {
		t.Fatalf("first snapshot Cards sum changed after emission: at emit %d, after game %d (map aliased to live deck?)", firstSum, got)
	}
}

// Queue fronts: find (by searching seeds with SelectKingdomForSeed) a
// seed whose selection includes the Knights representative. Restrict
// then keeps every Knight pile and InitOrderedPiles collapses them
// into the "knights" queue, so snapshots must carry a non-empty
// QueueFronts["knights"] (a real Knight ID) and QueueLens["knights"]
// == 10 at game_start.
func TestRunGameWithLogQueueFrontsForKnightsSeed(t *testing.T) {
	seedFound := int64(-1)
	for seed := int64(1); seed <= 1000 && seedFound < 0; seed++ {
		for _, id := range SelectKingdomForSeed(seed, nil, 10) {
			if id == KnightsPileRepresentativeID {
				seedFound = seed
				break
			}
		}
	}
	if seedFound < 0 {
		t.Fatal("no seed in 1..1000 selects the Knights pile; cannot exercise QueueFronts")
	}
	_, log := runGameLog(t, seedFound, true)
	if got := log[0].QueueLens["knights"]; got != 10 {
		t.Fatalf("seed %d: game_start QueueLens[knights] = %d, want 10", seedFound, got)
	}
	found := false
	for _, snap := range log {
		front, ok := snap.QueueFronts["knights"]
		if !ok {
			continue
		}
		found = true
		if front == "" || !IsKnightCard(front) {
			t.Fatalf("seed %d: QueueFronts[knights] = %q, want a Knight card ID", seedFound, front)
		}
		break
	}
	if !found {
		t.Fatalf("seed %d: no snapshot has a knights queue front", seedFound)
	}
}
