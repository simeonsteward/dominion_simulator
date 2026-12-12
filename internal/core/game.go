package core

import (
	"errors"
	"math/rand"
	"sort"
)

// fleetExtraTurns returns the players who take a Fleet extra turn
// (Wave 6), in turn order starting with the player who did NOT just
// move (the one whose turn would have been next), then the player who
// just moved. A player qualifies iff they own the "fleet" project
// (HasProject) and are not already in fleeted (the set of players who
// have taken their Fleet turn this game — RunGame's snapshot at game
// end uses it via this helper). justMoved may be neither player (then
// the order is simply [p1, p2] filtered); nil players yield nil.
func fleetExtraTurns(p1, p2, justMoved *Player, fleeted map[*Player]bool) []*Player {
	if p1 == nil || p2 == nil || p1 == p2 {
		return nil
	}
	first, second := p1, p2
	if justMoved == p1 {
		first, second = p2, p1
	} else if justMoved == p2 {
		first, second = p1, p2
	}
	var out []*Player
	for _, pl := range []*Player{first, second} {
		if pl.HasProject("fleet") && !fleeted[pl] {
			out = append(out, pl)
		}
	}
	return out
}

// selectTraitsForGame attaches Plunder Traits to kingdom piles
// (Wave 6). It must be called after RestrictToKingdom +
// InitOrderedPiles (so the pile set is final) and before
// selectLandscapesForGame (RunGame order; traits are not landscapes
// and never enter Kingdom.Landscapes).
//
// Wiki rule (Module_Trait.txt FAQ): at the start of a game with a
// Trait, pick a random Action or Treasure Kingdom card pile to put it
// on; traits only go on Kingdom cards (not e.g. Silver or the Ruins
// pile), never two on the same pile, and preparation guidance uses
// at most 2 landscape cards (Events+Traits+Landmarks+Projects+Ways)
// in a game. This simulator therefore attaches up to 2 traits per
// game (this engine already forces landscapes into every game; see
// selectLandscapesForGame), each on a distinct eligible pile:
//
//   - pool: every registered CardTypeTrait card (none registered yet,
//     so this is a no-op until the plug-in registers traits);
//   - piles: distinct pile IDs available at setup — Supply keys ∪
//     ordered-queue fronts (candidateSupplyIDs) — minus the Basic
//     piles (copper/silver/gold/platinum/estate/duchy/province/colony/
//     curse), potion, the Bane pile, NonSupply piles (spoils, madman,
//     ...), and Ruins/Shelter/Loot cards, keeping only Action or
//     Treasure cards;
//   - selection: traits and piles are both shuffled seeded
//     (seed^0x7a17, one RNG stream, traits first) and paired in that
//     order, so the assignment is fully deterministic per seed.
//
// Split piles: a trait on a split pile is recorded under BOTH halves
// (the spec's pileID→traitID map), per the wiki ("A Trait on a split
// pile affects all of those different cards"), so the bottom half
// carries the trait from the start rather than only once uncovered.
// Shuffled-queue piles (Knights/Ruins/Loot) are approximated: only
// the queue FRONT card ID present at setup can be traited, so the
// trait then applies to that card only (Ruins/Loot fronts are
// excluded above; a Knights front is eligible as an Action card).
// Calling it on a kingdom that already has traits assigned is a no-op.
func selectTraitsForGame(k *Kingdom, seed int64) {
	if k == nil {
		return
	}
	if k.Traits == nil {
		k.Traits = map[string]string{}
	}
	if len(k.Traits) > 0 {
		return
	}
	pool := []string{}
	for id, card := range cardRegistry {
		if card.HasType(CardTypeTrait) {
			pool = append(pool, id)
		}
	}
	if len(pool) == 0 {
		return
	}
	sort.Strings(pool)
	rng := rand.New(rand.NewSource(seed ^ 0x7a17))
	traits := shuffledIDs(rng, pool)

	piles := []string{}
	for _, id := range k.candidateSupplyIDs() {
		if IsBasicSupplyCard(id) || id == "potion" || id == k.BaneID || NonSupplyPileIDs[id] {
			continue
		}
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter) || card.HasType(CardTypeLoot) {
			continue
		}
		if !card.HasType(CardTypeAction) && !card.HasType(CardTypeTreasure) {
			continue
		}
		piles = append(piles, id)
	}
	if len(piles) == 0 {
		return
	}
	piles = shuffledIDs(rng, piles)

	n := 2
	if len(traits) < n {
		n = len(traits)
	}
	if len(piles) < n {
		n = len(piles)
	}
	for i := 0; i < n; i++ {
		pileID := piles[i]
		traitID := traits[i]
		k.Traits[pileID] = traitID
		for _, pair := range splitPilePairs {
			if pair[0] == pileID {
				k.Traits[pair[1]] = traitID
			}
		}
	}
}

// consumeExtraTurn queues ps next turn as an extra turn: if ps has a
// pending extra turn it decrements ExtraTurns, copies PendingNoBuy
// into NoBuyThisTurn (clearing PendingNoBuy), and returns true. This
// is the PendingNoBuy contract: a granter (e.g. Mission's EventEffect)
// sets ExtraTurns++ and PendingNoBuy = true during the current turn;
// cleanup clears NoBuyThisTurn at the end of that turn, so the no-buy
// must ride in PendingNoBuy until RunGame starts the extra turn here.
// RunGame is the only caller in the engine; effects set the fields.
func consumeExtraTurn(p *Player) bool {
	if p == nil || p.ExtraTurns <= 0 {
		return false
	}
	p.ExtraTurns--
	p.NoBuyThisTurn = p.PendingNoBuy
	p.PendingNoBuy = false
	return true
}

// setupYoungWitchBane chooses the Bane card for Young Witch when she
// is in the kingdom. It must be called after RestrictToKingdom (so
// PileCount("young_witch") > 0 tells whether she survived the
// restrict) and before InitOrderedPiles (so a split-pile top chosen
// as Bane stays a normal pile: its bottom was pruned by Restrict and
// is not re-added, so no split queue forms for it).
//
// Candidates are every KingdomPileIDs() entry costing $2 or $3 that
// is not in selected (KingdomPileIDs already excludes Basics,
// potion, NonSupply piles, landscapes and split bottoms). The pick
// is seeded (seed^0xBA3E) over the sorted candidate list; the chosen
// card gets its own pile of 10 via addSupply and its ID is recorded
// in Kingdom.BaneID. Young Witch's effect never reads BaneID — in
// this simulator the Bane matters only as the extra buyable pile
// plus the record (the real "opponent cannot buy the Bane" clause is
// not enforced). No-op when Young Witch is absent, when a Bane was
// already chosen, or when no candidate exists.
func setupYoungWitchBane(k *Kingdom, seed int64, selected []string) {
	if k == nil || k.BaneID != "" || k.PileCount("young_witch") <= 0 {
		return
	}
	selectedSet := map[string]bool{}
	for _, raw := range selected {
		selectedSet[normalizeSetupID(raw)] = true
	}
	candidates := []string{}
	for _, id := range KingdomPileIDs() {
		if selectedSet[id] {
			continue
		}
		if card := MustCard(id); card.Cost >= 2 && card.Cost <= 3 {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 {
		return
	}
	pick := candidates[rand.New(rand.NewSource(seed^0xBA3E)).Intn(len(candidates))]
	if k.Supply == nil {
		k.Supply = map[string]*SupplyPile{}
	}
	k.addSupply(pick, 10)
	k.BaneID = pick
}

// kingdomHasAnyPile reports whether any of ids has copies in the
// kingdom supply/queues at setup time. The Bane pile is skipped: it
// is an extra pile, not one of the 10 selected slots, so it must not
// by itself trigger the Heirloom/Shelter presence rules.
func kingdomHasAnyPile(k *Kingdom, ids []string) bool {
	if k == nil {
		return false
	}
	for _, id := range ids {
		if id == k.BaneID {
			continue
		}
		if k.PileCountFor(id) > 0 {
			return true
		}
	}
	return false
}

// ensureSupplyCount tops id's pile up to at least min copies,
// (re-)adding the pile when RestrictToKingdom pruned it.
func ensureSupplyCount(k *Kingdom, id string, min int) {
	if k == nil {
		return
	}
	if k.Supply == nil {
		k.Supply = map[string]*SupplyPile{}
	}
	if pile, ok := k.Supply[id]; ok && pile != nil {
		if pile.Count < min {
			pile.Count = min
		}
		return
	}
	k.addSupply(id, min)
}

// setupStartingDecks builds both players' starting decks, applying
// the Heirloom and Shelter setup rules (real Dominion lets the
// players choose; in-simulator the choice is randomized, seeded
// from the game seed):
//
//   - Heirloom: if any NocturneKingdomIDs pile is in the kingdom
//     (detected from the post-Restrict supply/queues, Bane pile
//     excluded), one HeirloomPileIDs card is picked seeded
//     (seed^0x48454952) and each player replaces their 7 starting
//     Coppers with it via InitializeVariant. Its pile is topped up
//     to at least 14 copies first (2 players x 7): Restrict pruned
//     the NonSupply heirloom piles, so the pile is (re-)added with
//     count 14 when missing/short.
//   - Shelters: if any DarkAgeKingdomIDs pile is in the kingdom AND
//     a seeded flip succeeds (seed^0x51E175, 50%), each player
//     replaces their 3 starting Estates with the three
//     ShelterPileIDs. Each shelter pile is topped up to at least 2
//     copies (2 players x 1) when missing/short.
//   - Neither rule firing keeps the plain Initialize behaviour
//     (7 Coppers + 3 Estates each, Estates bypassing the supply).
//
// When a variant fires, the EmptyPilesTo/GameState snapshot taken
// before the InitializeVariant gains is restored afterwards: the
// setup takes exactly empty the topped-up heirloom/shelter piles,
// and a starting-deck take must not count toward the 3-empty-pile
// game end (plain Initialize likewise never touches the Estate
// pile). Must be called after Restrict/InitOrderedPiles/landscapes
// and before any play, exactly as RunGame calls it; tests call it
// directly on manually restricted kingdoms.
//
// Wave 7 (Inherited trait): after both players' Initialize /
// InitializeVariant completes, each pile traited "inherited" (traits
// are assigned by selectTraitsForGame BEFORE this step in RunGame —
// Restrict → Bane → InitOrderedPiles → selectTraits → landscapes →
// setupStartingDecks; verified, no reordering needed) replaces one
// starting Estate per player with a copy of the traited card (see
// applyInheritedTraitSetup for the exact replacement mechanics and
// the documented deviations from the real pre-shuffle replacement).
func setupStartingDecks(k *Kingdom, seed int64, p1, p2 *Player) error {
	if k == nil {
		return errors.New("setupStartingDecks.NilKingdom")
	}
	if p1 == nil || p2 == nil {
		return errors.New("setupStartingDecks.NilPlayer")
	}

	heirloomID := ""
	if kingdomHasAnyPile(k, NocturneKingdomIDs) && len(HeirloomPileIDs) > 0 {
		heirloomID = HeirloomPileIDs[rand.New(rand.NewSource(seed^0x48454952)).Intn(len(HeirloomPileIDs))]
		ensureSupplyCount(k, heirloomID, 14)
	}

	var shelterIDs []string
	if kingdomHasAnyPile(k, DarkAgeKingdomIDs) && rand.New(rand.NewSource(seed^0x51E175)).Intn(2) == 0 {
		shelterIDs = append([]string(nil), ShelterPileIDs...)
		for _, id := range shelterIDs {
			ensureSupplyCount(k, id, 2)
		}
	}

	var initErr error
	if heirloomID == "" && len(shelterIDs) == 0 {
		if err := p1.Initialize(k); err != nil {
			initErr = err
		} else {
			initErr = p2.Initialize(k)
		}
	} else {
		emptyBefore, stateBefore := k.EmptyPilesTo, k.GameState
		err1 := p1.InitializeVariant(k, heirloomID, shelterIDs)
		var err2 error
		if err1 == nil {
			err2 = p2.InitializeVariant(k, heirloomID, shelterIDs)
		}
		// Setup takes must not end the game (see doc comment).
		k.EmptyPilesTo = emptyBefore
		k.GameState = stateBefore
		if err1 != nil {
			initErr = err1
		} else {
			initErr = err2
		}
	}
	if initErr != nil {
		return initErr
	}
	// Wave 7 (Inherited): traits were assigned before starting decks
	// are built (see doc comment), so the traited pile(s) are known
	// here. Runs on BOTH the plain and variant paths.
	applyInheritedTraitSetup(k, p1, p2)
	return nil
}

// inheritedTraitedPiles returns the sorted pile IDs traited
// "inherited" in k. A split pile's trait is recorded under BOTH
// halves (selectTraitsForGame); the bottom half is skipped when its
// top half is also inherited-traited, so a split pile replaces one
// Estate per player total (with 2 players both take the top half,
// matching the real pile's turn-order dealing).
func inheritedTraitedPiles(k *Kingdom) []string {
	if k == nil || len(k.Traits) == 0 {
		return nil
	}
	set := map[string]bool{}
	for pileID, traitID := range k.Traits {
		if normalizeSetupID(traitID) == "inherited" {
			set[normalizeSetupID(pileID)] = true
		}
	}
	var piles []string
	for pileID := range set {
		skip := false
		for _, pair := range splitPilePairs {
			if pair[1] == pileID && set[pair[0]] {
				skip = true
				break
			}
		}
		if !skip {
			piles = append(piles, pileID)
		}
	}
	sort.Strings(piles)
	return piles
}

// removeOneEstateForInherited removes one Estate copy from p's zones
// in the order Discard (most-recent copy first), Deck (front first),
// Hand. It reports whether a copy was found. Cards ownership is the
// caller's job (decremented only on a successful removal).
func removeOneEstateForInherited(p *Player) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == "estate" {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			return true
		}
	}
	for i, cardID := range p.Deck {
		if cardID == "estate" {
			p.Deck = append(p.Deck[:i], p.Deck[i+1:]...)
			return true
		}
	}
	if p.Hand["estate"] > 0 {
		p.Hand["estate"]--
		return true
	}
	return false
}

// applyInheritedTraitSetup implements the Inherited trait's setup
// rule (Wave 7): for each pile traited "inherited", each player with
// a starting Estate replaces one Estate with a copy of the traited
// card. The copy is gained from its pile when PileAvailable (to the
// discard pile, supply decremented) and otherwise placed with
// addToDiscard (no supply change). The replaced Estate goes back to
// the box: the Estate supply pile is untouched (starting Estates
// bypass it in Initialize anyway).
//
// Deviations from the real setup (documented): the real replacement
// happens in the starting deck BEFORE the shuffle, choosing any
// starting card; here Initialize/InitializeVariant has already run
// its Cleanup (shuffled + drawn 5), so the Estate is removed from
// wherever it now sits (Discard most-recent → Deck → Hand, see
// removeOneEstateForInherited) and the replacement lands in the
// discard pile. Only Estates are replaced (a Shelter starting deck
// has no Estate to replace and is skipped). The replacement is NOT
// a gain (wiki FAQ): the Gain is made under hookDepth so
// OnGain/WatchGain/TraitGain hooks do not fire, and the
// GainedThisTurn entry the gain records is rolled back. As with the
// Heirloom/Shelter setup takes, EmptyPilesTo/GameState are
// snapshotted and restored so a setup take cannot end the game.
func applyInheritedTraitSetup(k *Kingdom, players ...*Player) {
	piles := inheritedTraitedPiles(k)
	if len(piles) == 0 {
		return
	}
	emptyBefore, stateBefore := k.EmptyPilesTo, k.GameState
	for _, pileID := range piles {
		for _, p := range players {
			if p == nil || p.Cards["estate"] <= 0 {
				continue
			}
			if !removeOneEstateForInherited(p) {
				continue
			}
			p.Cards["estate"]--
			gainedBefore := len(p.GainedThisTurn)
			k.hookDepth++
			gained := k.PileAvailable(pileID) && p.Gain(k, pileID, 1)
			k.hookDepth--
			if !gained {
				p.addToDiscard(pileID, 1)
			}
			p.GainedThisTurn = p.GainedThisTurn[:gainedBefore]
		}
	}
	k.EmptyPilesTo = emptyBefore
	k.GameState = stateBefore
}

// RunGame plays one full 2-player game and returns the result from
// p1's perspective. It is exactly runGame with no snapshot emit func:
// with logging disabled the game is bit-identical to RunGameWithLog.
func RunGame(seed int64, p1First bool, p1Priorities, p2Priorities *PlayerPriorities) (GameResult, error) {
	return runGame(seed, p1First, p1Priorities, p2Priorities, nil)
}

// RunGameWithLog is RunGame plus optional per-turn state logging (see
// gamelog.go and docs/game-logging.md). When emit is non-nil it is
// called synchronously, in this order: one "game_start" snapshot per
// player (p1 then p2, after starting decks and setup bonuses, before
// the first Turn), then one "turn_start" snapshot per Turn taken —
// including extra turns and Fleet turns, which snapshot through their
// ordinary Turn calls. A nil emit is exactly RunGame. Snapshots are
// deep copies; logging never consumes RNG, so the result is identical
// with and without emit for any well-behaved (non-panicking) callback.
func RunGameWithLog(seed int64, p1First bool, p1Priorities, p2Priorities *PlayerPriorities, emit SnapshotFunc) (GameResult, error) {
	return runGame(seed, p1First, p1Priorities, p2Priorities, emit)
}

// runGame is the shared implementation behind RunGame (emit == nil)
// and RunGameWithLog. The snapshot wiring below sets only plain fields
// (snapshotIndex always, snapshotHook when emit != nil); it allocates
// and copies maps only at emit points and only when logging.
func runGame(seed int64, p1First bool, p1Priorities, p2Priorities *PlayerPriorities, emit SnapshotFunc) (GameResult, error) {
	kingdom := NewKingdom(2)
	// Faithful setup: each game uses 10 chosen Kingdom piles (seeded, so
	// replays are reproducible) plus basics and required extras (Potion,
	// Spoils/Ruins, Knights, Traveller stages, Horse, ...). Strategies
	// referencing cards outside the chosen kingdom are skipped naturally:
	// buy/gain paths require a non-empty supply pile.
	selected := SelectKingdomForSeed(seed, nil, 10)
	kingdom.RestrictToKingdom(selected, nil)
	// Young Witch's Bane (if she was selected): a seeded $2/$3 pile
	// outside the 10, added before InitOrderedPiles so it is never
	// collapsed into a queue by itself (see setupYoungWitchBane).
	setupYoungWitchBane(kingdom, seed, selected)
	// Collapse ordered groups (Knights/Ruins/Loot/split piles) next,
	// before landscapes (see ordered.go): Restrict kept the individual
	// member piles, this builds the queues from them.
	kingdom.InitOrderedPiles(rand.New(rand.NewSource(seed ^ 0x0dd0)))
	// Wave 6: Plunder Traits attach next — after Restrict/InitOrdered
	// so the pile set is final, before landscapes (traits are setup
	// attachments on piles, not landscapes; see selectTraitsForGame).
	selectTraitsForGame(kingdom, seed)
	selectLandscapesForGame(kingdom, seed)
	rng1 := rand.New(rand.NewSource(seed + 1))
	rng2 := rand.New(rand.NewSource(seed + 2))
	p1 := NewPlayer(p1Priorities.Name, p1Priorities, rng1)
	p2 := NewPlayer(p2Priorities.Name, p2Priorities, rng2)
	// Starting decks: plain Initialize, or InitializeVariant when a
	// Nocturne pile (Heirloom) / a Dark Ages pile + seeded flip
	// (Shelters) is in the kingdom (see setupStartingDecks).
	if err := setupStartingDecks(kingdom, seed, p1, p2); err != nil {
		return GameResultLoss, err
	}
	// Setup bonuses from selected Kingdom cards (printed setup text):
	// Baker: each player starts with a Coffer token. Importer: each
	// player starts with 4 Favor tokens.
	if kingdom.PileCount("baker") > 0 {
		p1.Coffers++
		p2.Coffers++
	}
	if kingdom.PileCount("importer") > 0 {
		p1.Favors += 4
		p2.Favors += 4
	}
	// Game logging (see gamelog.go): record each player's index (used
	// by the Turn emit point, which cannot know p1 vs p2) and, when an
	// emit func was supplied, wire it as both players' snapshotHook
	// and emit the two game_start snapshots (p1, then p2) — after
	// Initialize/setup bonuses, before the first Turn. With emit == nil
	// the hook stays nil and nothing below allocates or fires.
	p1.snapshotIndex = 0
	p2.snapshotIndex = 1
	if emit != nil {
		p1.snapshotHook = emit
		p2.snapshotHook = emit
		emit(makeTurnSnapshot(p1, kingdom, "game_start"))
		emit(makeTurnSnapshot(p2, kingdom, "game_start"))
	}
	// Wave-3 turn queue: alternate turns, honouring SkipNextTurn (the
	// skipped player's turn is dropped without calling Turn, so their
	// TurnNumber does not increase — note the final tie-break compares
	// TurnNumber, so a skip is strictly favourable there) and
	// ExtraTurns (the same player takes another turn immediately;
	// Turn() increments TurnNumber for extra turns just like ordinary
	// ones). p1First picks who is current first, preserving the old
	// p1/p2 alternation exactly when nobody uses the new fields, and
	// the game-over check runs after every Turn as before.
	current, other := p1, p2
	if !p1First {
		current, other = p2, p1
	}
	turnsTaken := 0
	justMoved := current
	for kingdom.GameState != GameOver {
		if current.SkipNextTurn {
			current.SkipNextTurn = false
			current, other = other, current
			continue
		}
		current.Turn(other, kingdom)
		justMoved = current
		turnsTaken++
		// Simulator safeguard: some strategy/kingdom combinations can
		// stall indefinitely (e.g. decks trashed down to nothing so no
		// buy conditions are ever met again, leaving every pile
		// non-empty). Real games end long before this; cap total turns
		// and let the VP comparison below decide the result.
		if turnsTaken > 1000 {
			break
		}
		if kingdom.GameState == GameOver {
			break
		}
		if consumeExtraTurn(current) {
			continue
		}
		current, other = other, current
	}
	// Wave 6 (Fleet project): if the game ended by the normal
	// game-over conditions (not the 1000-turn safeguard below), every
	// player who bought Fleet takes one extra turn, in turn order
	// starting with the player who did not just move (see
	// fleetExtraTurns). The taker list is snapshotted before any
	// Fleet turn runs, so buying Fleet during a Fleet turn does not
	// earn a Fleet turn (wiki FAQ). Each Fleet turn is the owner's
	// ordinary Turn against the other player; a SkipNextTurn flag
	// consumes (and drops) that Fleet turn, and queued ExtraTurns
	// granted during a Fleet turn are taken immediately after it
	// (wiki FAQ: other extra turns can happen in-between Fleet
	// turns). GameState may change further during Fleet turns (the
	// province pile can empty, ...); the game is over regardless and
	// the VP comparison below decides.
	if kingdom.GameState == GameOver {
		fleeted := map[*Player]bool{}
		for _, fleetPlayer := range fleetExtraTurns(p1, p2, justMoved, fleeted) {
			fleeted[fleetPlayer] = true
			if fleetPlayer.SkipNextTurn {
				fleetPlayer.SkipNextTurn = false
				continue
			}
			fleetOpponent := p2
			if fleetPlayer == p2 {
				fleetOpponent = p1
			}
			fleetPlayer.Turn(fleetOpponent, kingdom)
			for consumeExtraTurn(fleetPlayer) {
				fleetPlayer.Turn(fleetOpponent, kingdom)
			}
		}
	}
	// Landmark VP counts toward the final result; with no landscapes
	// VPWithKingdom is identical to VP.
	p1VP := p1.VPWithKingdom(p2, kingdom)
	p2VP := p2.VPWithKingdom(p1, kingdom)
	if p1VP < p2VP {
		return GameResultLoss, nil
	}
	if p1VP > p2VP {
		return GameResultWin, nil
	}
	if p1.TurnNumber < p2.TurnNumber {
		return GameResultWin, nil
	}
	if p1.TurnNumber > p2.TurnNumber {
		return GameResultLoss, nil
	}
	return GameResultTie, nil
}

// allyLandscapeIDs are the 23 Allies landscape cards. They are registered
// with CardTypeLandmark (pile-skip stand-in; see cards_allies.go), so game
// setup distinguishes them from Empires Landmarks by ID.
var allyLandscapeIDs = map[string]bool{
	"architects_guild": true, "band_of_nomads": true, "cave_dwellers": true,
	"circle_of_witches": true, "city_state": true, "coastal_haven": true,
	"crafters_guild": true, "desert_guides": true, "family_of_inventors": true,
	"fellowship_of_scribes": true, "forest_dwellers": true, "gang_of_pickpockets": true,
	"island_folk": true, "league_of_bankers": true, "league_of_shopkeepers": true,
	"market_towns": true, "mountain_folk": true, "order_of_astrologers": true,
	"order_of_masons": true, "peaceful_cult": true, "plateau_shepherds": true,
	"trappers_lodge": true, "woodworkers_guild": true,
}

func shuffledIDs(rng *rand.Rand, ids []string) []string {
	out := append([]string(nil), ids...)
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// selectLandscapesForGame adds this game's landscapes to the kingdom,
// following setup recommendations across expansions:
//   - at most 2 landscapes total from Events+Landmarks+Projects+Ways
//     combined, at most 1 of them a Way;
//   - exactly 1 Ally;
//   - exactly 1 Prophecy if any Omen card is in the kingdom supply
//     (and if it is Approaching Army, ensure an Attack pile exists).
//
// Selection is seeded per category (derived from the game seed), so it is
// reproducible and independent of the Kingdom-pile selection above.
func selectLandscapesForGame(k *Kingdom, seed int64) {
	ids := make([]string, 0, len(cardRegistry))
	for id := range cardRegistry {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	combined := []string{}
	allyPool := []string{}
	prophecyPool := []string{}
	for _, id := range ids {
		card := cardRegistry[id]
		switch {
		case card.HasType(CardTypeProphecy):
			prophecyPool = append(prophecyPool, id)
		case allyLandscapeIDs[id]:
			allyPool = append(allyPool, id)
		case card.HasType(CardTypeEvent) || card.HasType(CardTypeProject) ||
			card.HasType(CardTypeLandmark) || card.HasType(CardTypeWay):
			combined = append(combined, id)
		}
	}

	// Combined Events/Landmarks/Projects/Ways: at most 2, at most 1 Way.
	combined = shuffledIDs(rand.New(rand.NewSource(seed^0x1a2b3c)), combined)
	ways := 0
	for _, id := range combined {
		if len(k.Landscapes) >= 2 {
			break
		}
		if cardRegistry[id].HasType(CardTypeWay) {
			if ways >= 1 {
				continue
			}
			ways++
		}
		k.AddLandscape(id)
	}

	// Exactly 1 Ally.
	if len(allyPool) > 0 {
		allyPool = shuffledIDs(rand.New(rand.NewSource(seed^0x4a11)), allyPool)
		k.AddLandscape(allyPool[0])
	}

	// Exactly 1 Prophecy iff an Omen card is in the kingdom supply.
	hasOmen := false
	for id := range k.Supply {
		if card, ok := cardRegistry[id]; ok && card.HasType(CardTypeOmen) {
			hasOmen = true
			break
		}
	}
	if !hasOmen || len(prophecyPool) == 0 {
		return
	}
	prophecyPool = shuffledIDs(rand.New(rand.NewSource(seed^0x9209)), prophecyPool)
	prophecy := prophecyPool[0]
	k.AddLandscape(prophecy)
	if prophecy == "approaching_army" {
		hasAttack := false
		for id := range k.Supply {
			if card, ok := cardRegistry[id]; ok && card.HasType(CardTypeAttack) {
				hasAttack = true
				break
			}
		}
		if !hasAttack {
			attacks := []string{}
			for _, id := range KingdomPileIDs() {
				if cardRegistry[id].HasType(CardTypeAttack) {
					attacks = append(attacks, id)
				}
			}
			if len(attacks) > 0 {
				attacks = shuffledIDs(rand.New(rand.NewSource(seed^0xa77c)), attacks)
				k.addSupply(attacks[0], 10)
			}
		}
	}
}
