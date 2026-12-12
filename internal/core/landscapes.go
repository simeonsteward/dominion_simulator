package core

// Turn-start / end-of-buy / shuffle / favor landscape steps (Wave 3).
// Called from Turn, PurchasePhase, and shuffle in player.go; see
// docs/mechanics-hooks.md. All iterate snapshots so effects may modify
// the underlying lists (buy a project, activate a prophecy, ...) without
// corrupting the iteration, and skip unregistered IDs / nil fields.

// fireTurnStartLandscapeEffects runs, in order: (a) each owned Project's
// TurnStartEffect, then (b) each ACTIVATED prophecy's TurnStartEffect
// with the turn player as owner (prophecies are global rules; plug-in
// effects interpret owner as the current turn player). Turn calls this
// after DurationEffects and before CallReserve("turn_start").
func (p *Player) fireTurnStartLandscapeEffects(opponent *Player, kingdom *Kingdom) {
	if p == nil {
		return
	}
	for _, cardID := range append([]string(nil), p.Projects...) {
		if IsCard(cardID) {
			if fn := MustCard(cardID).TurnStartEffect; fn != nil {
				fn(p, opponent, kingdom)
			}
		}
	}
	if kingdom == nil {
		return
	}
	for _, cardID := range append([]string(nil), kingdom.ActivatedProphecies...) {
		if IsCard(cardID) {
			if fn := MustCard(cardID).TurnStartEffect; fn != nil {
				fn(p, opponent, kingdom)
			}
		}
	}
}

// fireEndOfBuyProjectEffects runs each owned Project's EndOfBuyEffect
// once. PurchasePhase follows it with CallReserve("end_of_buy", ...)
// (the Wine Merchant step).
func (p *Player) fireEndOfBuyProjectEffects(opponent *Player, kingdom *Kingdom) {
	if p == nil {
		return
	}
	for _, cardID := range append([]string(nil), p.Projects...) {
		if IsCard(cardID) {
			if fn := MustCard(cardID).EndOfBuyEffect; fn != nil {
				fn(p, opponent, kingdom)
			}
		}
	}
}

// fireOnShuffleProjectEffects runs each owned Project's OnShuffleEffect.
// shuffle() has no opponent/kingdom, so opponent is nil and kingdom is
// the player's lastKingdom (recorded at Turn start; may be nil).
func (p *Player) fireOnShuffleProjectEffects() {
	if p == nil {
		return
	}
	for _, cardID := range append([]string(nil), p.Projects...) {
		if IsCard(cardID) {
			if fn := MustCard(cardID).OnShuffleEffect; fn != nil {
				fn(p, nil, p.lastKingdom)
			}
		}
	}
}

// spendFavorEffects spends at most one favor per ally landscape and
// calls its FavorEffect. An "ally landscape" here is any landscape in
// kingdom.Landscapes whose card sets FavorEffect (the plug-in may later
// encode per-ally costs; this heuristic charges 1 per ally per
// PurchasePhase). The landscape list is snapshotted first.
func (p *Player) spendFavorEffects(opponent *Player, kingdom *Kingdom) {
	if p == nil || kingdom == nil || p.Priorities == nil || !p.Priorities.SpendFavors {
		return
	}
	for _, cardID := range append([]string(nil), kingdom.Landscapes...) {
		if p.Favors <= 0 {
			return
		}
		if !IsCard(cardID) {
			continue
		}
		if fn := MustCard(cardID).FavorEffect; fn != nil {
			p.Favors--
			fn(p, opponent, kingdom)
		}
	}
}

// LandscapeIDsOfType returns the IDs in this kingdom's landscapes
// (Kingdom.Landscapes, in order) whose registered card has type t.
// Unregistered IDs in Landscapes are skipped; the result is empty
// (non-nil semantics are not promised) when no landscape matches.
func (k *Kingdom) LandscapeIDsOfType(t CardType) []string {
	var out []string
	if k == nil {
		return out
	}
	for _, cardID := range k.Landscapes {
		if IsCard(cardID) && MustCard(cardID).HasType(t) {
			out = append(out, cardID)
		}
	}
	return out
}

// AddLandmarkToken adds n to p's token count for landmark id
// (Player.LandmarkTokens, Wave 6): the map is initialized lazily, ids
// are normalized to lowercase, and the count floors at 0 (a count
// reaching 0 deletes the entry, which LandmarkTokenCount reads as 0).
// A nil player or empty id is a no-op. For landmark pools (Aqueduct
// pattern): plug-in watchers/score functions add here and read via
// LandmarkTokenCount.
func AddLandmarkToken(p *Player, id string, n int) {
	if p == nil {
		return
	}
	id = normalizeSetupID(id)
	if id == "" {
		return
	}
	if p.LandmarkTokens == nil {
		p.LandmarkTokens = map[string]int{}
	}
	count := p.LandmarkTokens[id] + n
	if count <= 0 {
		delete(p.LandmarkTokens, id)
		return
	}
	p.LandmarkTokens[id] = count
}

// LandmarkTokenCount returns p's token count for landmark id, or 0 for
// a nil player / unknown landmark. See AddLandmarkToken.
func LandmarkTokenCount(p *Player, id string) int {
	if p == nil {
		return 0
	}
	return p.LandmarkTokens[normalizeSetupID(id)]
}

// PlayViaWay plays an action card via a Way's alternative mode: if
// wayID is a registered card with a WayEffect, it calls
// WayEffect(owner, opponent, kingdom, actionID) and returns true.
// Unknown IDs and cards without a WayEffect return false and call
// nothing.
//
// PlayViaWay is mechanism only. It does NOT consume an Action (nor
// move any cards): the caller/plug-in that decides to play via a Way
// manages Actions and card movement, mirroring how PlayAction effects
// are invoked by the Action phase. ActionPhase integration (offering
// Way modes for actions in hand) is deferred to the plug-in phase.
func PlayViaWay(owner, opponent *Player, kingdom *Kingdom, wayID, actionID string) bool {
	if !IsCard(wayID) {
		return false
	}
	fn := MustCard(wayID).WayEffect
	if fn == nil {
		return false
	}
	fn(owner, opponent, kingdom, actionID)
	return true
}
