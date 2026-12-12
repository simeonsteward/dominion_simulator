package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Favor gain (printed text): Underling grants +1 Favor when played.
func TestAlliesUnderlingGrantsFavor(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver"}
	MustCard("underling").PlayAction(p, o, k)
	require.Equal(t, 1, p.Favors)
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 1, totalInHand(p))
}

// Favor gain (conditional): Emissary grants +2 Favors and +1 Action only
// when its +3 Cards makes the player shuffle.
func TestAlliesEmissaryShuffleGrantsFavors(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	p.Discard = []string{"silver", "estate", "gold"}
	MustCard("emissary").PlayAction(p, o, k)
	require.Equal(t, 3, totalInHand(p))
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 2, p.Favors)
}

// Favor gain (conditional): Student grants +1 Favor when the mandatory
// trash is a Treasure.
func TestAlliesStudentTreasureTrashGrantsFavor(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"student": 1, "copper": 1}
	p.Cards = map[string]int{"student": 1, "copper": 1}
	MustCard("student").PlayAction(p, o, k)
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 1, p.Favors)
	require.Equal(t, 0, p.Hand["copper"])
	require.Equal(t, 1, k.Trash["copper"])
}

// Split-pile card effect: Herb Gatherer (Augurs, $3) puts the deck into
// the discard pile and may play a Treasure from it.
func TestAlliesHerbGathererPlaysTreasureFromDiscard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"gold", "copper"}
	MustCard("herb_gatherer").PlayAction(p, o, k)
	require.Equal(t, 1, p.Buys)
	require.Empty(t, p.Deck)
	require.Contains(t, p.CardsInPlay, "gold")
	require.Equal(t, 3, p.Coins) // Gold played from the discard pile
	require.NotContains(t, p.Discard, "gold")
	require.Contains(t, p.Discard, "copper")
}

// Common-sweep lanes (docs/common-mechanics.md §3/§5): Courier's
// discard play now goes through PlayCardFromDiscardFree. The deck top
// (Estate) is discarded, then the Gold already in discard is played.
func TestAlliesCourierPlaysTreasureFromDiscard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"estate"}
	p.Discard = []string{"gold"}
	p.Cards["gold"] = 1
	p.Cards["estate"] = 1
	MustCard("courier").PlayAction(p, o, k)
	require.Equal(t, 4, p.Coins) // +1 Courier, +3 Gold played from discard
	require.Contains(t, p.CardsInPlay, "gold")
	require.NotContains(t, p.Discard, "gold")
	require.Contains(t, p.Discard, "estate")
	require.Empty(t, p.Deck)
}

// Common-sweep lane: Specialist's Action lane now goes through
// PlayCardFromHandFree (in-play append), then Specialist replays the
// Action effect once more without appending again.
func TestAlliesSpecialistActionLanePlaysFreeAndReplays(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	MustCard("specialist").PlayAction(p, o, k)
	require.Equal(t, 0, p.Hand["smithy"])
	require.Equal(t, 1, countInPlay(p, "smithy"))
	require.Equal(t, 6, totalInHand(p)) // 3 drawn by free play + 3 by replay
}

// Common-sweep lane (MAJOR, docs/common-mechanics.md §3/§5): Specialist's
// hand-Treasure lane is NOT covered by Action-only PlayCardFromHandFree
// and stays on the alliesPlayTreasureFromHandFree content wrapper: the
// Treasure is played from hand, then a copy is gained.
func TestAlliesSpecialistTreasureLanePlaysFreeWrapper(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"silver": 1}
	p.Cards = map[string]int{"silver": 1}
	before := p.Cards["silver"]
	MustCard("specialist").PlayAction(p, o, k)
	require.Equal(t, 2, p.Coins) // Silver played for free via the wrapper
	require.Contains(t, p.CardsInPlay, "silver")
	require.Equal(t, 0, p.Hand["silver"])
	require.Equal(t, before+1, p.Cards["silver"]) // copy gained afterwards
}

// Common-sweep lane: Elder's free hand-Action play now goes through
// PlayCardFromHandFree.
func TestAlliesElderPlaysHandActionFree(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"elder": 1, "smithy": 1}
	p.Cards = map[string]int{"elder": 1, "smithy": 1}
	p.Deck = []string{"copper", "copper", "copper"}
	MustCard("elder").PlayAction(p, o, k)
	require.Equal(t, 2, p.Coins)
	require.Equal(t, 0, p.Hand["smithy"])
	require.Contains(t, p.CardsInPlay, "smithy")
	require.Equal(t, 4, totalInHand(p)) // Elder left in hand + 3 drawn
}

// Common-sweep lanes: City-state's FavorEffect plays the last gained
// Action via PlayCardFromHandFree when it is in hand, or via
// PlayCardFromDiscardFree when it is in discard. Direct FavorEffect
// calls bypass the engine's favor charge, so Favors=1 makes the
// pre-spend count (+1 compensation) meet the printed cost of 2.
func TestAlliesCityStatePlaysGainedActionFromHandOrDiscard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Favors = 1
	p.GainedThisTurn = []string{"smithy"}
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.Deck = []string{"copper", "copper", "copper"}
	MustCard("city_state").FavorEffect(p, o, k)
	require.Contains(t, p.CardsInPlay, "smithy")
	require.Equal(t, 0, p.Hand["smithy"])
	require.Equal(t, 3, totalInHand(p))

	p2, o2, k2 := newTestPlayers()
	p2.Favors = 1
	p2.GainedThisTurn = []string{"smithy"}
	p2.Discard = []string{"smithy"}
	p2.Cards = map[string]int{"smithy": 1}
	p2.Deck = []string{"copper", "copper", "copper"}
	MustCard("city_state").FavorEffect(p2, o2, k2)
	require.Contains(t, p2.CardsInPlay, "smithy")
	require.NotContains(t, p2.Discard, "smithy")
	require.Equal(t, 3, totalInHand(p2))
}

// Village-like effect: Blacksmith (Townsfolk, $3) draws up to 6 cards.
func TestAlliesBlacksmithDrawsToSix(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 2}
	p.Deck = []string{"silver", "silver", "silver", "silver", "silver", "silver"}
	MustCard("blacksmith").PlayAction(p, o, k)
	require.Equal(t, 6, totalInHand(p))
}

// Scoring: Territory ($6 Victory-Clash) is worth 1 VP per differently
// named Victory card owned (including itself).
func TestAlliesTerritoryScoring(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["estate"] = 3
	p.Cards["province"] = 1
	p.Cards["territory"] = 1
	require.Equal(t, 3, MustCard("territory").Points(p))
	// Territory 3 VP (1 copy x 3) + Estates 3 VP + Province 6 VP.
	require.Equal(t, 12, p.VP())
}

// Galleria (wiki-verified): play effect is exactly +$3. The "+1 Buy"
// rider is an observer effect ("this turn, when you gain a card costing
// $3 or $4") — NOT "when you gain this" — so gaining an unplayed
// Galleria grants no Buy (the in-play WatchGainEffect rider is
// covered by TestAlliesGalleriaWatchGainBuy below).
func TestAlliesGalleriaPlayCoinsOnlyRiderOmitted(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Buys = 1
	MustCard("galleria").PlayAction(p, o, k)
	require.Equal(t, 3, p.Coins)
	require.Equal(t, 1, p.Buys)
	p.Coins, p.Buys = 0, 1
	require.True(t, p.Gain(k, "galleria", 1))
	require.Equal(t, 0, p.Coins)
	require.Equal(t, 1, p.Buys)
}

// Guildmaster (wiki-verified): play effect is exactly +$3; the
// "+1 Favor when you gain a card this turn" rider is an observer effect
// (in-play WatchGainEffect; see TestAlliesGuildmasterWatchGainFavor),
// so gaining an unplayed Guildmaster grants no Favor.
func TestAlliesGuildmasterPlayCoinsOnlyRiderOmitted(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("guildmaster").PlayAction(p, o, k)
	require.Equal(t, 3, p.Coins)
	require.Equal(t, 0, p.Favors)
	require.True(t, p.Gain(k, "guildmaster", 1))
	require.Equal(t, 3, p.Coins)
	require.Equal(t, 0, p.Favors)
}

// Skirmisher (wiki-verified): play effect is +1 Card/+1 Action/+$1; the
// discard-down-to-3 rider fires when an Attack is gained while it is in
// play (observer WatchGainEffect, see
// TestAlliesSkirmisherWatchGainAttackDiscard), not when Skirmisher
// itself is gained unplayed.
func TestAlliesSkirmisherSelfGainDoesNotAttack(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand = map[string]int{"copper": 5}
	o.Cards = map[string]int{"copper": 5}
	require.True(t, p.Gain(k, "skirmisher", 1))
	require.Equal(t, 5, totalInHand(o))
	p.Deck = []string{"estate"}
	MustCard("skirmisher").PlayAction(p, o, k)
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 1, p.Coins)
	require.Equal(t, 1, totalInHand(p))
}

// Sycophant below-the-line: "when you gain or trash this, +2 Favors"
// (OnGainEffect / OnTrashEffect, via Gain and TrashCardFromHand).
func TestAlliesSycophantOnGainAndOnTrashFavors(t *testing.T) {
	p, _, k := newTestPlayers()
	require.True(t, p.Gain(k, "sycophant", 1))
	require.Equal(t, 2, p.Favors)
	p.Hand["sycophant"] = 1
	require.True(t, p.TrashCardFromHand(k, "sycophant", 1))
	require.Equal(t, 4, p.Favors)
	require.Equal(t, 0, p.Hand["sycophant"])
}

// Territory: scoring (existing test) plus the printed on-gain part —
// "gain a Gold per empty Supply pile" via OnGainEffect.
func TestAlliesTerritoryOnGainGoldsPerEmptyPile(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Supply["copper"].Count = 0
	k.Supply["silver"].Count = 0
	before := p.Cards["gold"]
	require.True(t, p.Gain(k, "territory", 1))
	require.Equal(t, before+2, p.Cards["gold"])
}

// Merchant Camp / Tent: CleanupEffect puts the card on top of the deck
// when discarded from play (direct CleanupEffect invocation; each
// CleanupEffect now inlines RemoveOneFromPlay + a deck-top prepend —
// see the Merchant Camp entry for the full-cleanup snapshot caveat).
func TestAlliesCleanupTopdeckFromPlay(t *testing.T) {
	for _, id := range []string{"merchant_camp", "tent", "student"} {
		p, o, k := newTestPlayers()
		p.CardsInPlay = []string{id}
		p.Cards[id] = 1
		p.Deck = []string{"copper", "silver"}
		MustCard(id).CleanupEffect(p, o, k)
		require.NotEmpty(t, p.Deck, id)
		require.Equal(t, id, p.Deck[0], id)
		require.NotContains(t, p.CardsInPlay, id)
	}
}

// Lich on-trash (wiki-verified; no Coin/Favor part): discard Lich from
// the trash (not a gain) and gain a cheaper card from the trash.
func TestAlliesLichOnTrashDiscardsAndGainsCheaper(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["lich"] = 1
	p.Cards["lich"] = 1
	k.Trash["smithy"] = 1 // $4 < $6
	k.Trash["gold"] = 1   // $6, not cheaper than Lich
	require.True(t, p.TrashCardFromHand(k, "lich", 1))
	require.Equal(t, 0, p.Hand["lich"])
	require.Equal(t, 1, p.Cards["lich"]) // discarded from trash back to owner
	require.Contains(t, p.Discard, "lich")
	require.Equal(t, 0, k.Trash["lich"])
	require.Equal(t, 1, p.Cards["smithy"])
	require.Equal(t, 0, k.Trash["smithy"])
	require.Equal(t, 1, k.Trash["gold"]) // untouched: not cheaper
	require.Contains(t, p.GainedThisTurn, "smithy")
	require.NotContains(t, p.GainedThisTurn, "lich")
}

// Sunken Treasure via PlayTreasureFull: gains an Action card the owner
// does not have a copy of in play (no cost limit; buy-priority pick).
func TestAlliesSunkenTreasureGainsActionNotInPlay(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{BuyPriority: []CardCondition{
		{CardID: "smithy", Condition: always()},
		{CardID: "village", Condition: always()},
	}}
	p.CardsInPlay = []string{"smithy"} // already in play: excluded
	MustCard("sunken_treasure").PlayTreasureFull(p, o, k, 1)
	require.Equal(t, 1, p.Cards["village"])
	require.Equal(t, 0, p.Cards["smithy"])
}

// Highwayman DurationMat remodel: PlayAction queues the mat entry (no
// NextTurnCards); DurationEffect discards it from play, then draws 3.
func TestAlliesHighwaymanDurationEffect(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"highwayman"}
	p.Cards["highwayman"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	MustCard("highwayman").PlayAction(p, o, k)
	require.Contains(t, p.DurationMat, "highwayman")
	require.Equal(t, 0, p.NextTurnCards)
	MustCard("highwayman").DurationEffect(p, o, k)
	require.NotContains(t, p.DurationMat, "highwayman")
	require.NotContains(t, p.CardsInPlay, "highwayman")
	require.Contains(t, p.Discard, "highwayman")
	require.Equal(t, 3, totalInHand(p))
}

// All 23 Ally landscapes are registered (Landmark stand-in type for
// pile-skip, Cost 0, no LandmarkScore) and get no supply pile.
func TestAlliesLandscapesRegisteredNoSupplyPile(t *testing.T) {
	ids := []string{
		"architects_guild", "band_of_nomads", "cave_dwellers",
		"circle_of_witches", "city_state", "coastal_haven", "crafters_guild",
		"desert_guides", "family_of_inventors", "fellowship_of_scribes",
		"forest_dwellers", "gang_of_pickpockets", "island_folk",
		"league_of_bankers", "league_of_shopkeepers", "market_towns",
		"mountain_folk", "order_of_astrologers", "order_of_masons",
		"peaceful_cult", "plateau_shepherds", "trappers_lodge",
		"woodworkers_guild",
	}
	require.Len(t, ids, 23)
	_, _, k := newTestPlayers()
	pileIDs := map[string]bool{}
	for _, id := range KingdomPileIDs() {
		pileIDs[id] = true
	}
	for _, id := range ids {
		require.True(t, IsCard(id), id)
		card := MustCard(id)
		require.True(t, card.HasType(CardTypeLandmark), id)
		require.Equal(t, 0, card.Cost, id)
		require.Nil(t, card.LandmarkScore, id)
		_, hasPile := k.Supply[id]
		require.False(t, hasPile, id)
		require.False(t, pileIDs[id], id)
	}
	// Landmark stand-in type scores 0 even when present as a landscape.
	k.AddLandscape("band_of_nomads")
	p, _, _ := newTestPlayers()
	require.Equal(t, 0, p.LandmarkVP(p, k))
}

// Verified costs/types for a sample across piles (wiki infoboxes).
func TestAlliesVerifiedCostsAndTypes(t *testing.T) {
	cases := []struct {
		id    string
		cost  int
		types []CardType
	}{
		{"barbarian", 5, []CardType{CardTypeAction, CardTypeAttack}},
		{"bauble", 2, []CardType{CardTypeTreasure}},
		{"broker", 4, []CardType{CardTypeAction}},
		{"contract", 5, []CardType{CardTypeTreasure, CardTypeDuration}},
		{"herb_gatherer", 3, []CardType{CardTypeAction}},
		{"warlord", 5, []CardType{CardTypeAction, CardTypeDuration, CardTypeAttack}},
		{"sunken_treasure", 5, []CardType{CardTypeTreasure}},
		{"territory", 6, []CardType{CardTypeVictory}},
		{"distant_shore", 6, []CardType{CardTypeAction, CardTypeVictory}},
		{"town_crier", 2, []CardType{CardTypeAction}},
	}
	for _, tc := range cases {
		card := MustCard(tc.id)
		require.Equal(t, tc.cost, card.Cost, tc.id)
		for _, ty := range tc.types {
			require.True(t, card.HasType(ty), "%s should have type %s", tc.id, ty)
		}
	}
	require.Equal(t, 2, MustCard("stronghold").Points(nil))
}

// Galleria WatchGainEffect: +1 Buy per in-play Galleria when the owner
// gains a card effectively costing $3 or $4; no Buy for other costs,
// for gains before it is in play, or for the opponent's gains.
func TestAlliesGalleriaWatchGainBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"galleria": 1}
	p.Cards = map[string]int{"galleria": 1}
	p.Actions = 1
	p.Buys = 1
	// Still only in hand: the watcher scan visits Hand, but the
	// in-play guard must not fire.
	MustCard("galleria").WatchGainEffect(p, p, k, "smithy")
	require.Equal(t, 1, p.Buys)
	require.True(t, p.PlayActionFromHand("galleria", o, k))
	require.Equal(t, 3, p.Coins) // exactly +$3, no folded Buy
	require.Equal(t, 1, p.Buys)
	require.True(t, p.Gain(k, "silver", 1)) // $3 qualifies
	require.Equal(t, 2, p.Buys)
	require.True(t, p.Gain(k, "smithy", 1)) // $4 qualifies
	require.Equal(t, 3, p.Buys)
	require.True(t, p.Gain(k, "gold", 1)) // $6 does not
	require.Equal(t, 3, p.Buys)
	require.True(t, p.Gain(k, "copper", 1)) // $1 does not
	require.Equal(t, 3, p.Buys)
	// The opponent's gain, even of a qualifying card, never triggers
	// the owner's Galleria.
	MustCard("galleria").WatchGainEffect(p, o, k, "smithy")
	require.Equal(t, 3, p.Buys)
}

// Guildmaster WatchGainEffect: +1 Favor per in-play Guildmaster per
// gain by the owner; nothing for gains before it is in play.
func TestAlliesGuildmasterWatchGainFavor(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"guildmaster": 1}
	p.Cards = map[string]int{"guildmaster": 1}
	p.Actions = 1
	MustCard("guildmaster").WatchGainEffect(p, p, k, "copper")
	require.Equal(t, 0, p.Favors)
	require.True(t, p.PlayActionFromHand("guildmaster", o, k))
	require.True(t, p.Gain(k, "copper", 1))
	require.Equal(t, 1, p.Favors)
	require.True(t, p.Gain(k, "silver", 1))
	require.Equal(t, 2, p.Favors)
}

// Skirmisher WatchGainEffect: when the owner gains an Attack card
// while Skirmisher is in play, the opponent discards down to 3
// (AttackBlocked guards the opponent part; non-Attack gains and
// self-gains of Skirmisher do nothing).
func TestAlliesSkirmisherWatchGainAttackDiscard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"skirmisher": 1}
	p.Cards = map[string]int{"skirmisher": 1}
	p.Actions = 1
	p.Deck = []string{"estate"}
	require.True(t, p.PlayActionFromHand("skirmisher", o, k))
	require.Contains(t, p.CardsInPlay, "skirmisher")
	// Non-Attack gain: no discard.
	o.Hand = map[string]int{"copper": 5}
	o.Cards = map[string]int{"copper": 5}
	require.True(t, p.Gain(k, "smithy", 1))
	require.Equal(t, 5, totalInHand(o))
	// Attack gain: opponent discards down to 3. (Barbarian is used
	// because base-set Attacks carry no Attack type in this engine.)
	require.True(t, p.Gain(k, "barbarian", 1))
	require.Equal(t, 3, totalInHand(o))
	// AttackBlocked (Moat in hand): no discard.
	o.Hand = map[string]int{"moat": 1, "copper": 4}
	o.Cards = map[string]int{"moat": 1, "copper": 4}
	require.True(t, p.Gain(k, "barbarian", 1))
	require.Equal(t, 5, totalInHand(o))
}

// Garrison WatchGainEffect: each gain while in play (with a pending
// DurationMat entry) queues one next-turn draw via NextTurnCards;
// DurationEffect only removes the mat entry.
func TestAlliesGarrisonWatchGainTokens(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"garrison": 1}
	p.Cards = map[string]int{"garrison": 1}
	p.Actions = 1
	require.True(t, p.PlayActionFromHand("garrison", o, k))
	require.Equal(t, 2, p.Coins)
	require.Contains(t, p.DurationMat, "garrison")
	require.True(t, p.Gain(k, "copper", 1))
	require.True(t, p.Gain(k, "silver", 1))
	require.Equal(t, 2, p.NextTurnCards)
	MustCard("garrison").DurationEffect(p, o, k)
	require.NotContains(t, p.DurationMat, "garrison")
	require.Equal(t, 2, p.NextTurnCards) // queued for Turn to apply
}

// Royal Galley SetAside remodel: the chosen non-Duration Action is
// played twice now, its ID appended to SetAside with Royal Galley on
// the DurationMat; DurationEffect removes both, replays it once more
// from CardsInPlay.
func TestAlliesRoyalGalleySetAsideReplay(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"royal_galley": 1, "smithy": 1}
	p.Cards = map[string]int{"royal_galley": 1, "smithy": 1}
	p.Actions = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	require.True(t, p.PlayActionFromHand("royal_galley", o, k))
	// +1 Card, then Smithy played twice now (+3 Cards each): 1+3+3.
	require.Equal(t, 7, totalInHand(p))
	require.Contains(t, p.CardsInPlay, "smithy")
	require.Equal(t, []string{"smithy"}, p.SetAside)
	require.Contains(t, p.DurationMat, "royal_galley")
	MustCard("royal_galley").DurationEffect(p, o, k)
	require.Empty(t, p.SetAside)
	require.NotContains(t, p.DurationMat, "royal_galley")
	require.Equal(t, 2, countInPlay(p, "smithy")) // replay appended again (documented bookkeeping)
	require.Equal(t, 10, totalInHand(p))          // +3 Cards from the replay
}

// Merchant Camp full-Turn cleanup: the CleanupEffect topdeck is
// honored by Wave-3 cleanup (live remainder), so the played copy is
// NOT also discarded. Cleanup then draws 5 from the deck front, so
// the topdecked Merchant Camp is drawn straight back into the next
// hand — exactly once across all zones, never in the discard pile.
func TestAlliesMerchantCampFullTurnCleanup(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"merchant_camp": 1}
	p.Cards = map[string]int{"merchant_camp": 1}
	p.Actions = 1
	p.Deck = []string{"copper", "silver", "gold", "estate", "duchy", "province", "curse", "smithy"}
	p.Priorities = &PlayerPriorities{ActionPlayPriority: []CardCondition{
		{CardID: "merchant_camp", Condition: always()},
	}}
	p.Turn(o, k)
	count := func(id string) int {
		n := p.Hand[id]
		for _, x := range p.Deck {
			if x == id {
				n++
			}
		}
		for _, x := range p.Discard {
			if x == id {
				n++
			}
		}
		for _, x := range p.CardsInPlay {
			if x == id {
				n++
			}
		}
		return n
	}
	require.Equal(t, 1, count("merchant_camp"))
	require.Equal(t, 1, p.Hand["merchant_camp"]) // in hand after the cleanup draw-back
	require.NotContains(t, p.Discard, "merchant_camp")
	require.NotContains(t, p.Deck, "merchant_camp")
	require.Equal(t, 1, p.Cards["merchant_camp"])
	require.Equal(t, 5, totalInHand(p))
}

// Ally FavorEffect via PurchasePhase (engine spends exactly 1 favor,
// then calls the effect): League of Bankers pays $1 per 4 favors
// (measured pre-spend, printed cost 0).
func TestAlliesFavorEffectLeagueOfBankers(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("league_of_bankers")
	p.Priorities = &PlayerPriorities{SpendFavors: true}
	p.Favors = 5
	p.PurchasePhase(o, k)
	require.Equal(t, 4, p.Favors)
	require.Equal(t, 1, p.Coins)
}

// Ally FavorEffect via PurchasePhase: Trappers' Lodge puts the last
// card gained this turn onto the deck.
func TestAlliesFavorEffectTrappersLodge(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("trappers_lodge")
	p.Priorities = &PlayerPriorities{SpendFavors: true}
	p.Favors = 1
	p.Deck = []string{"copper"}
	require.True(t, p.Gain(k, "silver", 1))
	require.Contains(t, p.Discard, "silver")
	p.PurchasePhase(o, k)
	require.Equal(t, 0, p.Favors)
	require.NotContains(t, p.Discard, "silver")
	require.NotEmpty(t, p.Deck)
	require.Equal(t, "silver", p.Deck[0])
}

// Ally FavorEffect via PurchasePhase: Market Towns plays an Action
// from hand during the buy phase.
func TestAlliesFavorEffectMarketTowns(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("market_towns")
	p.Priorities = &PlayerPriorities{SpendFavors: true}
	p.Favors = 1
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.Deck = []string{"copper", "copper", "copper"}
	p.PurchasePhase(o, k)
	require.Equal(t, 0, p.Favors)
	require.Contains(t, p.CardsInPlay, "smithy")
	require.Equal(t, 3, totalInHand(p))
}

// Wave-5B MayDo gates (alliesFavorMayDo): a MayPriority deny entry
// refunds the engine's pre-charge, so via PurchasePhase the favor is
// NOT consumed and the effect does not run. Default (no entry) keeps
// the Wave-4 always-spend behaviour asserted by the tests above and
// the Desert Guides / Mountain Folk default cases below.
func alliesDenyFavorPriorities(allyID string) *PlayerPriorities {
	return &PlayerPriorities{
		SpendFavors: true,
		MayPriority: []CardCondition{{CardID: allyID, Condition: neverCond()}},
	}
}

// Desert Guides deny: favor refunded (net unchanged), hand kept, no draw.
func TestAlliesFavorEffectDesertGuidesDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("desert_guides")
	p.Priorities = alliesDenyFavorPriorities("desert_guides")
	p.Favors = 2
	p.Buys = 0
	p.Hand = map[string]int{"copper": 2}
	p.Cards = map[string]int{"copper": 2}
	p.Deck = []string{"silver", "silver", "silver", "silver", "silver"}
	p.PurchasePhase(o, k)
	require.Equal(t, 2, p.Favors)
	require.Equal(t, 2, totalInHand(p))
	require.Equal(t, 2, p.Hand["copper"])
	require.Len(t, p.Deck, 5)
	require.Empty(t, p.Discard)
}

// Desert Guides default (no MayPriority entry): Wave-4 behaviour —
// 1 favor spent, hand discarded, 5 drawn.
func TestAlliesFavorEffectDesertGuidesDefaultSpends(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("desert_guides")
	p.Priorities = &PlayerPriorities{SpendFavors: true}
	p.Favors = 1
	p.Buys = 0
	p.Hand = map[string]int{"copper": 2}
	p.Cards = map[string]int{"copper": 2}
	p.Deck = []string{"silver", "silver", "silver", "silver", "silver"}
	p.PurchasePhase(o, k)
	require.Equal(t, 0, p.Favors)
	require.Equal(t, 5, totalInHand(p))
	require.Equal(t, 5, p.Hand["silver"])
	require.Len(t, p.Discard, 2)
}

// Market Towns deny: favor refunded and the Action is not played.
func TestAlliesFavorEffectMarketTownsDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("market_towns")
	p.Priorities = alliesDenyFavorPriorities("market_towns")
	p.Favors = 2
	p.Buys = 0
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.Deck = []string{"copper", "copper", "copper"}
	p.PurchasePhase(o, k)
	require.Equal(t, 2, p.Favors)
	require.Equal(t, 1, p.Hand["smithy"])
	require.Equal(t, 1, totalInHand(p))
	require.NotContains(t, p.CardsInPlay, "smithy")
	require.Len(t, p.Deck, 3)
}

// Cave Dwellers deny: favor refunded, no discard, no draw.
func TestAlliesFavorEffectCaveDwellersDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("cave_dwellers")
	p.Priorities = alliesDenyFavorPriorities("cave_dwellers")
	p.Favors = 1
	p.Buys = 0
	p.Hand = map[string]int{"copper": 2, "estate": 1}
	p.Cards = map[string]int{"copper": 2, "estate": 1}
	p.Deck = []string{"silver", "silver"}
	p.PurchasePhase(o, k)
	require.Equal(t, 1, p.Favors)
	require.Equal(t, 3, totalInHand(p))
	require.Len(t, p.Deck, 2)
	require.Empty(t, p.Discard)
}

// Mountain Folk deny (printed cost 5): favor refunded, no draw.
func TestAlliesFavorEffectMountainFolkDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("mountain_folk")
	p.Priorities = alliesDenyFavorPriorities("mountain_folk")
	p.Favors = 6
	p.Buys = 0
	p.Deck = []string{"silver", "silver", "silver", "silver", "silver"}
	p.PurchasePhase(o, k)
	require.Equal(t, 6, p.Favors)
	require.Equal(t, 0, totalInHand(p))
	require.Len(t, p.Deck, 5)
}

// Mountain Folk default: engine charges its usual 1 favor and the
// pre-spend guard (>=5) draws 3, exactly as in Wave 4.
func TestAlliesFavorEffectMountainFolkDefaultSpends(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("mountain_folk")
	p.Priorities = &PlayerPriorities{SpendFavors: true}
	p.Favors = 5
	p.Buys = 0
	p.Deck = []string{"silver", "silver", "silver", "silver", "silver"}
	p.PurchasePhase(o, k)
	require.Equal(t, 4, p.Favors)
	require.Equal(t, 3, totalInHand(p))
}

// Peaceful Cult deny: favor refunded, nothing trashed.
func TestAlliesFavorEffectPeacefulCultDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("peaceful_cult")
	p.Priorities = alliesDenyFavorPriorities("peaceful_cult")
	p.Favors = 1
	p.Buys = 0
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1}
	p.PurchasePhase(o, k)
	require.Equal(t, 1, p.Favors)
	require.Equal(t, 1, p.Hand["copper"])
	require.Equal(t, 0, k.Trash["copper"])
}

// Trappers' Lodge deny: favor refunded, the gained card stays put.
func TestAlliesFavorEffectTrappersLodgeDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("trappers_lodge")
	p.Priorities = alliesDenyFavorPriorities("trappers_lodge")
	p.Favors = 1
	p.Buys = 0
	p.Deck = []string{"copper"}
	require.True(t, p.Gain(k, "silver", 1))
	require.Contains(t, p.Discard, "silver")
	p.PurchasePhase(o, k)
	require.Equal(t, 1, p.Favors)
	require.Contains(t, p.Discard, "silver")
	require.NotEmpty(t, p.Deck)
	require.Equal(t, "copper", p.Deck[0])
}

// Woodworkers' Guild deny: favor refunded, no trash and no gain.
func TestAlliesFavorEffectWoodworkersGuildDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("woodworkers_guild")
	p.Priorities = alliesDenyFavorPriorities("woodworkers_guild")
	p.Favors = 1
	p.Buys = 0
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.PurchasePhase(o, k)
	require.Equal(t, 1, p.Favors)
	require.Equal(t, 1, p.Hand["smithy"])
	require.Equal(t, 0, k.Trash["smithy"])
	require.Equal(t, 0, p.Cards["village"])
}

// Architects' Guild deny (printed cost 2): favor refunded, no cheaper
// card gained off the last gain.
func TestAlliesFavorEffectArchitectsGuildDenyRefunds(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("architects_guild")
	p.Priorities = alliesDenyFavorPriorities("architects_guild")
	p.Favors = 3
	p.Buys = 0
	require.True(t, p.Gain(k, "silver", 1))
	p.PurchasePhase(o, k)
	require.Equal(t, 3, p.Favors)
	require.Equal(t, 0, p.Cards["copper"])
	require.Len(t, p.Discard, 1)
	require.Contains(t, p.Discard, "silver")
}
