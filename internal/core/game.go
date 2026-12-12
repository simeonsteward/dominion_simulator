package core

import (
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

func RunGame(seed int64, p1First bool, p1Priorities, p2Priorities *PlayerPriorities) (GameResult, error) {
	kingdom := NewKingdom(2)
	// Faithful setup: each game uses 10 chosen Kingdom piles (seeded, so
	// replays are reproducible) plus basics and required extras (Potion,
	// Spoils/Ruins, Knights, Traveller stages, Horse, ...). Strategies
	// referencing cards outside the chosen kingdom are skipped naturally:
	// buy/gain paths require a non-empty supply pile.
	selected := SelectKingdomForSeed(seed, nil, 10)
	kingdom.RestrictToKingdom(selected, nil)
	// Collapse ordered groups (Knights/Ruins/Loot/split piles) next,
	// before landscapes (see ordered.go): Restrict kept the individual
	// member piles, this builds the queues from them.
	kingdom.InitOrderedPiles(rand.New(rand.NewSource(seed ^ 0x0dd0)))
	selectLandscapesForGame(kingdom, seed)
	rng1 := rand.New(rand.NewSource(seed + 1))
	rng2 := rand.New(rand.NewSource(seed + 2))
	p1 := NewPlayer(p1Priorities.Name, p1Priorities, rng1)
	p2 := NewPlayer(p2Priorities.Name, p2Priorities, rng2)
	if err := p1.Initialize(kingdom); err != nil {
		return GameResultLoss, err
	}
	if err := p2.Initialize(kingdom); err != nil {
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
