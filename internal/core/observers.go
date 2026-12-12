package core

import "sort"

// Observer (watch) hook dispatch (Wave 3).
//
// Semantics (see docs/mechanics-hooks.md for the full contract):
//
//   - `owner` in a Watch* hook is the WATCHER: the player who owns the
//     watching card/project/ally. `other` is the ACTOR who gained /
//     trashed / bought. For a self-watch owner == other == actor.
//   - Watchers are scanned for BOTH players when the central path knows
//     both (PurchasePhase buys, gainInternal/trashCardFromHand with a real
//     opponent): the actor's zones and the opponent's zones. Zones, in
//     scan order: CardsInPlay, DurationMat, TavernMat, Hand, Projects.
//     Project IDs resolve to their Card's Watch* fields. Hand keys are
//     sorted so dispatch order is deterministic.
//   - Shared landscapes (kingdom.Landscapes whose card is NOT a Project:
//     allies, prophecies, landmarks, events, ways) are global rules with
//     no per-player owner, so their watchers fire ONCE with
//     owner == other == actor. Per-player Projects fire only for their
//     owner (via that player's Projects zone).
//   - Wave 7: TRAIT cards assigned in this kingdom (unique values of
//     Kingdom.Traits) are treated as shared landscapes for watcher
//     purposes: they are queued once with owner == other == actor
//     (deduped per watcher like every other candidate). This is what
//     lets a trait card's WatchGain/WatchTrash/WatchBuy/WatchDiscard/
//     WatchPlay fields fire at all — trait cards live only in
//     Kingdom.Traits, in no player zone. (TraitGainEffect/
//     TraitBuyEffect pile-specific dispatch in supply.go is unchanged
//     and separate.)
//   - Dedup: at most once per unique watched card ID per watcher per
//     event, however many copies/zones the watcher holds it in. A gain
//     of n copies in one central call is one event (watchers fire once),
//     unlike OnGainEffect which fires per copy.
//   - Candidate watchers are snapshotted before any hook runs, so hooks
//     may freely modify zones without corrupting the scan.
//   - Re-entrancy reuses Kingdom.hookDepth: while any On*/Watch* hook is
//     firing, nested On*/Watch* firings are skipped (the underlying
//     gain/trash/buy still happens).
//   - Nil safety: a nil kingdom dispatches nothing (the guard and the
//     landscape scan need it; all central paths have one). A nil
//     opponent (standalone GainToHand/GainToTopDeck/GainToExile/
//     TrashCardFromHand) scans only the actor's zones, with
//     other == owner == actor for those self-watches.
//   - Only central paths fire watchers: gainInternal, GainToHand,
//     GainToTopDeck, GainToExile (gain), trashCardFromHand (trash; there
//     is no central non-hand trash helper — direct kingdom.AddTrash
//     calls in card files bypass watchers exactly as they bypass
//     OnTrashEffect), PurchasePhase buys (buy), discardCardFromHand /
//     DiscardHand (Wave-6 discard), and PlayActionFromHand / shadow
//     plays (Wave-6 play). Direct addToDiscard calls bypass gain
//     watchers just as they bypass OnGainEffect.

type watchSelector func(*Card) func(owner, other *Player, kingdom *Kingdom, id string)

func fireWatchGain(k *Kingdom, actor, opponent *Player, gainedID string) {
	fireWatch(k, actor, opponent, gainedID, func(c *Card) func(owner, other *Player, kingdom *Kingdom, id string) {
		return c.WatchGainEffect
	})
}

func fireWatchTrash(k *Kingdom, actor, opponent *Player, trashedID string) {
	fireWatch(k, actor, opponent, trashedID, func(c *Card) func(owner, other *Player, kingdom *Kingdom, id string) {
		return c.WatchTrashEffect
	})
}

func fireWatchBuy(k *Kingdom, actor, opponent *Player, boughtID string) {
	fireWatch(k, actor, opponent, boughtID, func(c *Card) func(owner, other *Player, kingdom *Kingdom, id string) {
		return c.WatchBuyEffect
	})
}

// fireWatchDiscard is the Wave-6 discard counterpart: it fires from
// discardCardFromHand (after OnDiscardEffect) and DiscardHand for
// watchers in either player's zones (same scan/dedup/guard as the
// other watchers). DiscardHand has no opponent, so only the actor's
// zones are scanned there (other == owner for those watchers).
func fireWatchDiscard(k *Kingdom, actor, opponent *Player, discardedID string) {
	fireWatch(k, actor, opponent, discardedID, func(c *Card) func(owner, other *Player, kingdom *Kingdom, id string) {
		return c.WatchDiscardEffect
	})
}

// fireWatchPlay is the Wave-6 play counterpart: it fires after a
// successful action play (PlayActionFromHand and shadow-from-deck
// plays), once FirstActionPlayedID has been updated, for watchers in
// either player's zones — including the owner's Projects zone
// (Citadel pattern).
func fireWatchPlay(k *Kingdom, actor, opponent *Player, playedID string) {
	fireWatch(k, actor, opponent, playedID, func(c *Card) func(owner, other *Player, kingdom *Kingdom, id string) {
		fn := c.WatchPlayEffect
		if fn == nil {
			return nil
		}
		// fireWatch passes (watcher, actor); WatchPlayEffect also needs
		// the actor's opponent (captured here) so self-watchers such as
		// Citadel can replay an action against the real opponent.
		return func(owner, other *Player, kingdom *Kingdom, id string) {
			fn(owner, other, opponent, kingdom, id)
		}
	})
}

// watchTarget is one snapshotted watcher firing: call fn(watcher, actor,
// kingdom, eventID) once.
type watchTarget struct {
	watcher *Player
	fn      func(owner, other *Player, kingdom *Kingdom, id string)
}

func fireWatch(k *Kingdom, actor, opponent *Player, eventID string, selectFn watchSelector) {
	if k == nil || actor == nil || k.hookDepth > 0 {
		return
	}

	// Snapshot candidates before firing anything.
	var targets []watchTarget
	fired := map[*Player]map[string]bool{} // watcher -> watched IDs already queued
	queue := func(watcher *Player, cardID string) {
		if !IsCard(cardID) {
			return
		}
		if fired[watcher] == nil {
			fired[watcher] = map[string]bool{}
		}
		if fired[watcher][cardID] {
			return // once per unique watched ID per watcher per event
		}
		fired[watcher][cardID] = true
		if fn := selectFn(MustCard(cardID)); fn != nil {
			targets = append(targets, watchTarget{watcher: watcher, fn: fn})
		}
	}
	scanPlayer := func(watcher *Player) {
		for _, cardID := range watcher.CardsInPlay {
			queue(watcher, cardID)
		}
		for _, cardID := range watcher.DurationMat {
			queue(watcher, cardID)
		}
		for _, cardID := range watcher.TavernMat {
			queue(watcher, cardID)
		}
		handIDs := make([]string, 0, len(watcher.Hand))
		for cardID, count := range watcher.Hand {
			if count > 0 {
				handIDs = append(handIDs, cardID)
			}
		}
		sort.Strings(handIDs)
		for _, cardID := range handIDs {
			queue(watcher, cardID)
		}
		for _, cardID := range watcher.Projects {
			queue(watcher, cardID)
		}
	}

	scanPlayer(actor)
	if opponent != nil && opponent != actor {
		scanPlayer(opponent)
	}
	// Shared landscapes: fire once with owner == other == actor. Project
	// landscapes are per-player and already handled via Projects zones,
	// so they are skipped here (a project nobody owns never fires).
	for _, cardID := range k.Landscapes {
		if !IsCard(cardID) {
			continue
		}
		card := MustCard(cardID)
		if card.HasType(CardTypeProject) {
			continue
		}
		queue(actor, cardID)
	}
	// Wave 7: trait watcher zone — the unique trait IDs assigned in
	// this kingdom, queued like shared landscapes (owner == actor,
	// once per watcher via the fired dedup map). Sorted for
	// deterministic dispatch order; the queue() dedup also covers a
	// trait ID that somehow also appears as a landscape.
	if len(k.Traits) > 0 {
		traitSet := map[string]bool{}
		for _, traitID := range k.Traits {
			if traitID != "" {
				traitSet[traitID] = true
			}
		}
		if len(traitSet) > 0 {
			traitIDs := make([]string, 0, len(traitSet))
			for traitID := range traitSet {
				traitIDs = append(traitIDs, traitID)
			}
			sort.Strings(traitIDs)
			for _, traitID := range traitIDs {
				queue(actor, traitID)
			}
		}
	}

	if len(targets) == 0 {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	for _, target := range targets {
		target.fn(target.watcher, actor, k, eventID)
	}
}
