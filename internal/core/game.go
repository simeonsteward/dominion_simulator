package core

import (
	"errors"
	"math/rand"
	"sort"
)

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

	if heirloomID == "" && len(shelterIDs) == 0 {
		if err := p1.Initialize(k); err != nil {
			return err
		}
		return p2.Initialize(k)
	}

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
		return err1
	}
	return err2
}

func RunGame(seed int64, p1First bool, p1Priorities, p2Priorities *PlayerPriorities) (GameResult, error) {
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
	for kingdom.GameState != GameOver {
		if current.SkipNextTurn {
			current.SkipNextTurn = false
			current, other = other, current
			continue
		}
		current.Turn(other, kingdom)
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
