package core

import (
	"math/rand"
	"sort"
)

// Ordered piles (Knights, Ruins, Loot and Empires split piles).
//
// Real Dominion groups several card IDs into ONE supply pile whose
// contents are ordered: only the top card (Knights/Ruins/Loot: the
// shuffled queue) or the top segment (split piles: 5 copies of the top
// card, then 5 of the bottom card) may be bought or gained; the rest is
// hidden underneath. This file models each such group as a queue in
// Kingdom.OrderedQueues (group ID -> queue, FRONT = index 0 = top):
//
//   - "knights": every Knight present in Supply, 1 copy each, shuffled.
//     One of the 10 Kingdom slots (see KnightPileIDs /
//     KnightsPileRepresentativeID in setup.go).
//   - "ruins": every Ruins type present in Supply, 10 copies each
//     (50 cards total when all 5 types are present), shuffled.
//   - "loot": every Loot type present in Supply, 2 copies each
//     (30 cards when all 15 Plunder Loot types are present), shuffled.
//   - split piles (group key = the TOP card's ID): 5 copies of the top
//     card followed by 5 copies of the bottom card, in that fixed order
//     (never shuffled). Pairs, top card first (cheaper card on top;
//     verified in cards_empires.go):
//     catapult/rocks, encampment/plunder, gladiator/fortune,
//     patrician/emporium, settlers/bustling_village.
//
// Queued groups have NO Supply entries: InitOrderedPiles removes the
// member piles from Kingdom.Supply, and availability/stock come from
// the queue (PileAvailable / PileCountFor here). A queued card that is
// not at the front is neither buyable nor gainable, and
// RemoveFromSupply for it fails. If a stray Supply pile for a queued
// card appears later (the lazy recreation in plunderGainLoot when no
// queue exists, Divine Wind re-deals, manual test piles), queue
// membership still wins: the card is available only at the front.
//
// When a queue empties it is kept in the map as an EMPTY slice (a
// tombstone) rather than deleted. That still makes the empty-pile end
// logic fire exactly once — the transition to empty is the only place
// EmptyPilesTo is decremented, and later removals fail the front
// check — while letting callers that probe the group key (notably
// plunderGainLoot) distinguish "queue exhausted" from "never queued"
// instead of resurrecting fresh per-card Loot piles. PileAvailable
// returns false and PileCountFor returns 0 for tombstoned groups.
//
// InitOrderedPiles is a POST-CONSTRUCTION, opt-in step: Kingdoms built
// by NewKingdom without it (all pre-existing callers and tests) keep
// the old per-card piles bit-for-bit. In RunGame the order is
// RestrictToKingdom -> InitOrderedPiles -> selectLandscapesForGame:
// Restrict keeps the individual member piles (all Knights when a
// Knight is selected, Ruins+Spoils when a Looter is selected, both
// halves of a split pile when both are selected), and InitOrderedPiles
// then collapses the groups whose members survived. Groups form only
// from piles PRESENT in Supply at init time: a split pile with only
// one half selected stays a normal pile, and in RunGame the Loot queue
// forms only if Loot piles survived Restrict (selected/extras); the
// legacy lazy per-type Loot piles in plunderGainLoot remain the
// fallback when no Loot queue was ever built.

// splitPilePairs lists the Empires split piles as {top, bottom} card
// IDs (top = cheaper card, placed first in the pile). The group key in
// OrderedQueues is the top card's ID.
var splitPilePairs = [][2]string{
	{"catapult", "rocks"},
	{"encampment", "plunder"},
	{"gladiator", "fortune"},
	{"patrician", "emporium"},
	{"settlers", "bustling_village"},
}

// orderedGroupOf returns the OrderedQueues group key that card id
// belongs to, if that group exists (including as an empty tombstone).
// Membership is static (the closed group definitions above), not
// "currently in the queue": a Knight whose copy is buried (or already
// gained) still belongs to "knights", so queue precedence over stray
// Supply piles is stable for the whole game. IDs are normalized like
// the other setup helpers.
func (k *Kingdom) orderedGroupOf(id string) (string, bool) {
	if k == nil || len(k.OrderedQueues) == 0 {
		return "", false
	}
	id = normalizeSetupID(id)
	if _, ok := k.OrderedQueues["knights"]; ok && IsKnightCard(id) {
		return "knights", true
	}
	if _, ok := k.OrderedQueues["ruins"]; ok {
		for _, ruinsID := range RuinsPileIDs {
			if id == ruinsID {
				return "ruins", true
			}
		}
	}
	if _, ok := k.OrderedQueues["loot"]; ok && plunderLootSet[id] {
		return "loot", true
	}
	for _, pair := range splitPilePairs {
		if id == pair[0] || id == pair[1] {
			if _, ok := k.OrderedQueues[pair[0]]; ok {
				return pair[0], true
			}
		}
	}
	return "", false
}

// PileAvailable reports whether id may currently be bought or gained:
// either a normal Supply pile with copies left, or the front (top) card
// of its ordered queue. Queued cards behind the front are NOT
// available. A nil kingdom or empty/unknown ID is unavailable.
func (k *Kingdom) PileAvailable(id string) bool {
	if k == nil || id == "" {
		return false
	}
	nid := normalizeSetupID(id)
	if group, ok := k.orderedGroupOf(nid); ok {
		queue := k.OrderedQueues[group]
		return len(queue) > 0 && queue[0] == nid
	}
	pile, ok := k.Supply[nid]
	return ok && pile != nil && pile.Count > 0
}

// PileCountFor returns the remaining stock of id: the Supply pile count
// for a normal pile, or, for a queued card, the number of copies of id
// remaining ANYWHERE in its queue (front or buried). Note the
// distinction from PileAvailable: a buried queued card can have
// PileCountFor > 0 while not being buyable/gainable. PileCount
// (setup.go) is unchanged and reads the Supply only — queued groups
// have no Supply entries, so PileCount on a queued card returns 0
// (strategy CountInSupply reads PileCountFor centrally and is
// queue-aware; see docs/mechanics-hooks.md).
func (k *Kingdom) PileCountFor(id string) int {
	if k == nil || id == "" {
		return 0
	}
	nid := normalizeSetupID(id)
	if group, ok := k.orderedGroupOf(nid); ok {
		count := 0
		for _, queuedID := range k.OrderedQueues[group] {
			if queuedID == nid {
				count++
			}
		}
		return count
	}
	if pile, ok := k.Supply[nid]; ok && pile != nil {
		return pile.Count
	}
	return 0
}

// pileIsEmpty reports whether id's pile exists and has no copies left:
// a Supply pile with Count <= 0, or an ordered queue that is completely
// empty (a tombstone — for split piles only when BOTH segments are
// gone, so the top card of a part-drained split pile is not "empty").
// A card with no pile and no queue is not an empty pile. This is the
// queue-aware replacement for `pile != nil && pile.Count == 0` checks
// (Tower scoring, Search's pile-emptying watcher).
func (k *Kingdom) pileIsEmpty(id string) bool {
	if k == nil || id == "" {
		return false
	}
	nid := normalizeSetupID(id)
	if group, ok := k.orderedGroupOf(nid); ok {
		return len(k.OrderedQueues[group]) == 0
	}
	pile, ok := k.Supply[nid]
	return ok && pile != nil && pile.Count <= 0
}

// clearOrderedGroup deletes the queue for group (including an empty
// tombstone) from OrderedQueues and reports whether it existed and
// whether it was empty. Clearing a group is how a caller (Divine
// Wind's re-deal, see cards_risingsun.go) forces InitOrderedPiles to
// rebuild it: Init skips groups already present in the map, so a
// stale or tombstoned queue must be deleted first and the member
// piles re-added to Supply before re-init.
func (k *Kingdom) clearOrderedGroup(group string) (existed, wasEmpty bool) {
	if k == nil || len(k.OrderedQueues) == 0 {
		return false, false
	}
	queue, ok := k.OrderedQueues[group]
	if !ok {
		return false, false
	}
	delete(k.OrderedQueues, group)
	return true, len(queue) == 0
}

// candidateSupplyIDs returns the sorted union of Supply pile IDs and
// the front card of every non-empty ordered queue: exactly the IDs
// that could currently be bought/gained (subject to per-card
// eligibility). Gain pickers that used to iterate SortedSupplyIDs now
// iterate this so queued fronts are visible.
func (k *Kingdom) candidateSupplyIDs() []string {
	if k == nil {
		return nil
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(k.Supply)+len(k.OrderedQueues))
	for id := range k.Supply {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, queue := range k.OrderedQueues {
		if len(queue) > 0 && !seen[queue[0]] {
			seen[queue[0]] = true
			ids = append(ids, queue[0])
		}
	}
	sort.Strings(ids)
	return ids
}

// removeFromQueue pops n copies of id from the front of its ordered
// queue. It fails (without mutating anything) unless id is the front
// card and at least n CONSECUTIVE copies of it sit at the front: for
// split piles that is the top segment; for shuffled piles a gain of
// n>1 of the front card succeeds only on a run. Emptying the top
// segment of a split pile does NOT count as emptying a pile; only
// emptying the whole queue decrements EmptyPilesTo (once — see the
// tombstone note in the file header) and may end the game. No queued
// group contains "province", so the province special case in
// RemoveFromSupply never applies here.
func (k *Kingdom) removeFromQueue(cardID string, n int) bool {
	id := normalizeSetupID(cardID)
	group, ok := k.orderedGroupOf(id)
	if !ok {
		return false
	}
	queue := k.OrderedQueues[group]
	if n < 1 || len(queue) == 0 || queue[0] != id {
		return false
	}
	run := 0
	for run < len(queue) && queue[run] == id {
		run++
	}
	if run < n {
		return false
	}
	rest := queue[n:]
	if len(rest) == 0 {
		k.OrderedQueues[group] = []string{}
		k.EmptyPilesTo--
		if k.EmptyPilesTo <= 0 {
			k.GameState = GameOver
		}
	} else {
		k.OrderedQueues[group] = rest
	}
	return true
}

// InitOrderedPiles collapses the per-card Supply piles of the ordered
// groups (Knights, Ruins, Loot, Empires split piles) into queues in
// k.OrderedQueues, removing the member piles from k.Supply. It must be
// called AFTER RestrictToKingdom (which decides which member piles
// survive) and before any play; RunGame wires it that way (see
// game.go). A group forms only when its member piles are present in
// Supply at init time (split piles need BOTH halves), with the real
// pile sizes regardless of the auto-supply counts: Knights 1 copy per
// present Knight, Ruins 10 per present Ruins type, Loot 2 per present
// Loot type, split piles 5+5. Calling it again is a no-op for groups
// that already exist (supplies were removed the first time).
//
// Knights/Ruins/Loot queues are shuffled with rng; split queues are
// ordered by design and never shuffled. A nil rng keeps the
// deterministic base order (sorted IDs, copies grouped by ID) —
// documented so tests and manual kingdoms are reproducible.
func (k *Kingdom) InitOrderedPiles(rng *rand.Rand) {
	if k == nil || k.Supply == nil {
		return
	}
	if k.OrderedQueues == nil {
		k.OrderedQueues = map[string][]string{}
	}
	shuffle := func(queue []string) {
		if rng != nil {
			rng.Shuffle(len(queue), func(i, j int) { queue[i], queue[j] = queue[j], queue[i] })
		}
	}

	// Knights: 1 copy of every Knight present in Supply.
	if _, exists := k.OrderedQueues["knights"]; !exists {
		present := make([]string, 0, len(KnightPileIDs))
		for id := range k.Supply {
			if IsKnightCard(id) {
				present = append(present, id)
			}
		}
		if len(present) > 0 {
			sort.Strings(present)
			queue := append([]string(nil), present...)
			shuffle(queue)
			k.OrderedQueues["knights"] = queue
			for _, id := range present {
				delete(k.Supply, id)
			}
		}
	}

	// Ruins: 10 copies of every Ruins type present in Supply.
	if _, exists := k.OrderedQueues["ruins"]; !exists {
		present := make([]string, 0, len(RuinsPileIDs))
		for _, id := range RuinsPileIDs {
			if _, ok := k.Supply[id]; ok {
				present = append(present, id)
			}
		}
		if len(present) > 0 {
			sort.Strings(present)
			queue := make([]string, 0, 10*len(present))
			for _, id := range present {
				for i := 0; i < 10; i++ {
					queue = append(queue, id)
				}
			}
			shuffle(queue)
			k.OrderedQueues["ruins"] = queue
			for _, id := range present {
				delete(k.Supply, id)
			}
		}
	}

	// Loot: 2 copies of every Loot type present in Supply.
	if _, exists := k.OrderedQueues["loot"]; !exists {
		present := make([]string, 0, len(plunderLootIDs))
		for _, id := range plunderLootIDs {
			if _, ok := k.Supply[id]; ok {
				present = append(present, id)
			}
		}
		if len(present) > 0 {
			sort.Strings(present)
			queue := make([]string, 0, 2*len(present))
			for _, id := range present {
				queue = append(queue, id, id)
			}
			shuffle(queue)
			k.OrderedQueues["loot"] = queue
			for _, id := range present {
				delete(k.Supply, id)
			}
		}
	}

	// Split piles: both halves present -> [top x5, bottom x5], in
	// fixed order (never shuffled). One half only -> the pile is left
	// as a normal Supply pile.
	for _, pair := range splitPilePairs {
		top, bottom := pair[0], pair[1]
		if _, exists := k.OrderedQueues[top]; exists {
			continue
		}
		if _, topOK := k.Supply[top]; !topOK {
			continue
		}
		if _, bottomOK := k.Supply[bottom]; !bottomOK {
			continue
		}
		queue := make([]string, 0, 10)
		for i := 0; i < 5; i++ {
			queue = append(queue, top)
		}
		for i := 0; i < 5; i++ {
			queue = append(queue, bottom)
		}
		k.OrderedQueues[top] = queue
		delete(k.Supply, top)
		delete(k.Supply, bottom)
	}
}
