package core

// Optional per-turn logging for evaluator calibration / replay
// analysis (see docs/game-logging.md). Logging is opt-in via
// RunGameWithLog: when the emit func is nil nothing is built and the
// game plays bit-identically to RunGame. Snapshot construction does
// only reads and map copies — it never touches any RNG and never calls
// VP()/MustCard, so unregistered fixture IDs in Cards cannot panic it.

// TurnSnapshot is a deep-copied, point-in-time view of one player's
// state plus the (shared) supply/queue shape, taken at a single emit
// point in RunGame. All maps are fresh copies owned by the snapshot:
// retaining or mutating them cannot affect the running game or any
// other snapshot. VP is deliberately not stored (the analyst can
// compute it from Cards/VPTokens); see docs/game-logging.md for the
// full schema and dataset notes.
type TurnSnapshot struct {
	PlayerIndex int            // 0 = p1, 1 = p2 (taker of this turn)
	TurnNumber  int            // taker's turn number at snapshot
	Phase       string         // "game_start" or "turn_start"
	Cards       map[string]int // copy of owned totals
	HandSize    int
	Actions     int
	Buys        int
	Coins       int
	Potions     int
	Debt        int
	Coffers     int
	Villagers   int
	Favors      int
	VPTokens    int
	Supply      map[string]int    // copy of pile counts (Supply entries)
	QueueFronts map[string]string // ordered group -> front card (empty groups omitted)
	QueueLens   map[string]int    // group -> remaining length (0 for exhausted groups)
	Landscapes  []string          // copy of kingdom.Landscapes (nil kingdom -> empty non-nil)
	Traits      map[string]string // copy of kingdom.Traits (pile -> trait; nil kingdom -> empty non-nil)
}

// SnapshotFunc receives each emitted TurnSnapshot synchronously, in
// emit order, on the goroutine running the game. The snapshot's maps
// are deep copies, so the callback may retain and mutate them freely.
// The callback must not panic (a panic propagates and aborts the game)
// and should be cheap: it runs inline at every emit point.
type SnapshotFunc func(TurnSnapshot)

// makeTurnSnapshot builds a deep-copied snapshot of p against kingdom
// k at the given phase. It performs only reads: no RNG draws, no
// MustCard/VP lookups. A nil player yields zero scalars (PlayerIndex
// 0); a nil kingdom yields empty (non-nil) supply/queue maps.
func makeTurnSnapshot(p *Player, k *Kingdom, phase string) TurnSnapshot {
	snap := TurnSnapshot{
		Phase:       phase,
		Cards:       map[string]int{},
		Supply:      map[string]int{},
		QueueFronts: map[string]string{},
		QueueLens:   map[string]int{},
		Landscapes:  []string{},
		Traits:      map[string]string{},
	}
	if p == nil {
		return snap
	}
	snap.PlayerIndex = p.snapshotIndex
	snap.TurnNumber = p.TurnNumber
	snap.HandSize = totalInHand(p)
	snap.Actions = p.Actions
	snap.Buys = p.Buys
	snap.Coins = p.Coins
	snap.Potions = p.Potions
	snap.Debt = p.Debt
	snap.Coffers = p.Coffers
	snap.Villagers = p.Villagers
	snap.Favors = p.Favors
	snap.VPTokens = p.VPTokens
	for cardID, count := range p.Cards {
		snap.Cards[cardID] = count
	}
	if k == nil {
		return snap
	}
	for cardID, pile := range k.Supply {
		if pile == nil {
			snap.Supply[cardID] = 0
			continue
		}
		snap.Supply[cardID] = pile.Count
	}
	for group, queue := range k.OrderedQueues {
		snap.QueueLens[group] = len(queue)
		if len(queue) > 0 {
			snap.QueueFronts[group] = queue[0]
		}
	}
	snap.Landscapes = append(snap.Landscapes, k.Landscapes...)
	for pileID, traitID := range k.Traits {
		snap.Traits[pileID] = traitID
	}
	return snap
}

// emitSnapshot delivers a snapshot of p to p.snapshotHook, if one is
// set. With no hook (the RunGame default) it returns immediately and
// allocates nothing.
func (p *Player) emitSnapshot(phase string, k *Kingdom) {
	if p == nil || p.snapshotHook == nil {
		return
	}
	p.snapshotHook(makeTurnSnapshot(p, k, phase))
}
