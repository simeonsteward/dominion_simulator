package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCityQuarterDrawsPerActionRevealed(t *testing.T) {
	p, o, k := newTestPlayers()
	// One City Quarter (the played copy, excluded), two other Actions and
	// a non-Action: wiki draws +1 Card per Action revealed.
	p.Hand = map[string]int{"city_quarter": 1, "village": 2, "copper": 1}
	p.Deck = []string{"silver", "gold", "estate", "copper"}
	MustCard("city_quarter").PlayAction(p, o, k)
	require.Equal(t, 2, p.Actions)
	require.Equal(t, 1, p.Hand["silver"])
	require.Equal(t, 1, p.Hand["gold"])
}

func TestTempleTrashesDistinctAndGivesVPToken(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p.Cards = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	MustCard("temple").PlayAction(p, o, k)
	require.Equal(t, 1, p.VPTokens)
	require.Equal(t, 0, totalInHand(p))
	require.Equal(t, 1, k.Trash["copper"])
	require.Equal(t, 1, k.Trash["estate"])
	require.Equal(t, 1, k.Trash["silver"])
}

func TestChariotRaceHigherCardWinsCoinAndVP(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"gold", "copper"}
	o.Deck = []string{"silver", "copper"}
	MustCard("chariot_race").PlayAction(p, o, k)
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 1, p.Hand["gold"])
	require.Equal(t, "silver", o.Deck[0]) // opponent's card returns to their deck
	require.Equal(t, 1, p.Coins)          // $6 Gold beats $3 Silver
	require.Equal(t, 1, p.VPTokens)
}

func TestFortuneDoublesCoinsOncePerTurn(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Coins = 5
	MustCard("fortune").PlayTreasure(p, 1)
	require.Equal(t, 10, p.Coins)
	require.Equal(t, 1, p.Buys)
	// A second Fortune played later this turn (one already in play) does
	// not double again.
	p.CardsInPlay = append(p.CardsInPlay, "fortune")
	MustCard("fortune").PlayTreasure(p, 1)
	require.Equal(t, 10, p.Coins)
	require.Equal(t, 2, p.Buys)
}

func TestEmpiresDebtCardsHaveVerifiedDebtCosts(t *testing.T) {
	require.Equal(t, 0, MustCard("city_quarter").Cost)
	require.Equal(t, 8, MustCard("city_quarter").DebtCost)
	require.Equal(t, 0, MustCard("engineer").Cost)
	require.Equal(t, 4, MustCard("engineer").DebtCost)
	require.Equal(t, 8, MustCard("fortune").Cost)
	require.Equal(t, 8, MustCard("fortune").DebtCost)
	require.Equal(t, 8, MustCard("overlord").DebtCost)
	require.Equal(t, 8, MustCard("royal_blacksmith").DebtCost)
	// Verified corrections to common paraphrases.
	require.Equal(t, 4, MustCard("rocks").Cost)
	require.Equal(t, 2, MustCard("settlers").Cost)
	require.Equal(t, 3, MustCard("chariot_race").Cost)
}

func TestRoyalBlacksmithDrawsFiveThenDiscardsCoppers(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1, "silver": 1, "gold": 1, "estate": 1}
	p.Deck = []string{"copper", "silver", "gold", "estate", "copper"}
	MustCard("royal_blacksmith").PlayAction(p, o, k)
	require.Equal(t, 0, p.Hand["copper"])
	require.Equal(t, 1, p.Hand["silver"])
	require.Equal(t, 1, p.Hand["gold"])
	require.Equal(t, 1, p.Hand["estate"])
	coppersDiscarded := 0
	for _, id := range p.Discard {
		if id == "copper" {
			coppersDiscarded++
		}
	}
	require.Equal(t, 3, coppersDiscarded)
}

func TestCapitalCleanupTakesSixDebtPerCopy(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Hand = map[string]int{}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p.CardsInPlay = []string{"capital"}
	p.Cleanup()
	require.Equal(t, 6, p.Debt) // one copy discarded from play: 6 Debt

	p2, _, _ := newTestPlayers()
	p2.Hand = map[string]int{}
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p2.CardsInPlay = []string{"capital", "capital"}
	p2.Cleanup()
	require.Equal(t, 12, p2.Debt) // two copies: 6 Debt each
}

func TestRocksOnTrashAndOnGainGainSilver(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand = map[string]int{"rocks": 1}
	p.Cards = map[string]int{"rocks": 1}
	require.True(t, p.TrashCardFromHand(k, "rocks", 1))
	require.Equal(t, 1, p.Hand["silver"]) // OnTrashEffect: Silver to hand (once)
	require.Equal(t, 1, p.Cards["silver"])
	require.Equal(t, 1, k.Trash["rocks"])

	p2, _, k2 := newTestPlayers()
	require.True(t, p2.Gain(k2, "rocks", 1))
	require.Equal(t, 1, p2.Hand["silver"]) // OnGainEffect: Silver to hand
	require.Contains(t, p2.Discard, "rocks")
}

func TestFortuneOnBuyGainsGoldPerGladiatorInPlay(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"gladiator", "gladiator", "village"}
	require.NotNil(t, MustCard("fortune").OnBuyEffect)
	MustCard("fortune").OnBuyEffect(p, o, k, "fortune")
	require.Equal(t, 2, p.Cards["gold"]) // one Gold per Gladiator in play
	// Buying/gaining anything else does not award Golds.
	MustCard("fortune").OnBuyEffect(p, o, k, "silver")
	require.Equal(t, 2, p.Cards["gold"])
}

func TestGroundskeeperOnGainVictoryToken(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"groundskeeper"}
	p.GainedThisTurn = []string{"silver", "duchy"} // LAST element = just gained
	require.NotNil(t, MustCard("groundskeeper").OnGainEffect)
	MustCard("groundskeeper").OnGainEffect(p, o, k)
	require.Equal(t, 1, p.VPTokens)
	// Last gained card not Victory: no token.
	p.GainedThisTurn = []string{"duchy", "silver"}
	MustCard("groundskeeper").OnGainEffect(p, o, k)
	require.Equal(t, 1, p.VPTokens)
	// Playing Groundskeeper itself no longer counts earlier gains.
	p2, o2, _ := newTestPlayers()
	p2.GainedThisTurn = []string{"duchy"}
	p2.Deck = []string{"copper"}
	MustCard("groundskeeper").PlayAction(p2, o2, k)
	require.Equal(t, 1, p2.Actions)
	require.Equal(t, 1, p2.Hand["copper"])
	require.Equal(t, 0, p2.VPTokens)
}

func TestGroundskeeperCastleGainIntegration(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"groundskeeper"}
	o.Hand = map[string]int{"copper": 3} // <5 in hand: no Haunted put-on-deck part
	require.True(t, p.Gain(k, "haunted_castle", 1))
	require.Equal(t, 1, p.VPTokens)      // Groundskeeper token for the Victory gain
	require.Equal(t, 1, p.Cards["gold"]) // Haunted on-gain Gold
}

func TestGrandCastleOnGainCountsVictoryHandAndPlay(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand = map[string]int{"estate": 1, "duchy": 1, "copper": 1}
	p.CardsInPlay = []string{"opulent_castle"} // Victory in play
	require.True(t, p.Gain(k, "grand_castle", 1))
	require.Equal(t, 3, p.VPTokens) // 2 Victory in hand + 1 in play (gained Grand is in discard)
}

func TestSprawlingCastleOnGainGainsDuchy(t *testing.T) {
	p, _, k := newTestPlayers()
	require.True(t, p.Gain(k, "sprawling_castle", 1))
	require.Equal(t, 1, p.Cards["duchy"])
	require.Contains(t, p.Discard, "duchy")
}

func TestCrumblingCastleOnGainAndOnTrash(t *testing.T) {
	p, _, k := newTestPlayers()
	require.True(t, p.Gain(k, "crumbling_castle", 1))
	require.Equal(t, 1, p.VPTokens)        // +1VP on gain
	require.Equal(t, 1, p.Cards["silver"]) // Silver gained to discard (printed: no destination)

	p2, _, k2 := newTestPlayers()
	p2.Hand = map[string]int{"crumbling_castle": 1}
	p2.Cards = map[string]int{"crumbling_castle": 1}
	require.True(t, p2.TrashCardFromHand(k2, "crumbling_castle", 1))
	require.Equal(t, 1, p2.VPTokens) // +1VP on trash
	require.Equal(t, 1, p2.Cards["silver"])
}

func TestEmpiresEventBuyViaPurchasePhase(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("delve")
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "delve", Condition: always}}
	p.Coins = 5
	p.Buys = 1
	p.PurchasePhase(o, k)
	// Delve ($2): +1 Buy, gain a Silver; the event itself is not gained.
	require.Equal(t, 3, p.Coins)
	require.Equal(t, 1, p.Buys) // spent 1 on the event, Delve gave +1 Buy
	require.Equal(t, 1, p.Cards["silver"])
	require.Equal(t, 0, p.Cards["delve"])
}

func TestEmpiresLandscapesRegistered(t *testing.T) {
	events := map[string]int{ // ID -> Coin cost
		"advance": 0, "annex": 0, "banquet": 3, "conquest": 6, "delve": 2,
		"dominate": 14, "donate": 0, "ritual": 4, "salt_the_earth": 4,
		"tax": 2, "triumph": 0, "wedding": 4, "windfall": 5,
	}
	_, _, k := newTestPlayers()
	for id, cost := range events {
		require.True(t, IsCard(id), id)
		card := MustCard(id)
		require.True(t, card.HasType(CardTypeEvent), id)
		require.Equal(t, cost, card.Cost, id)
		require.NotNil(t, card.EventEffect, id)
		_, hasPile := k.Supply[id]
		require.False(t, hasPile, "event %s must not get a supply pile", id)
	}
	require.Equal(t, 8, MustCard("annex").DebtCost)
	require.Equal(t, 8, MustCard("donate").DebtCost)
	require.Equal(t, 5, MustCard("triumph").DebtCost)
	require.Equal(t, 3, MustCard("wedding").DebtCost)

	landmarks := []string{
		"aqueduct", "arena", "bandit_fort", "basilica", "baths", "battlefield",
		"colonnade", "defiled_shrine", "fountain", "keep", "labyrinth",
		"mountain_pass", "museum", "obelisk", "orchard", "palace", "tomb",
		"tower", "triumphal_arch", "wall", "wolf_den",
	}
	for _, id := range landmarks {
		require.True(t, IsCard(id), id)
		card := MustCard(id)
		require.True(t, card.HasType(CardTypeLandmark), id)
		require.NotNil(t, card.LandmarkScore, id)
		_, hasPile := k.Supply[id]
		require.False(t, hasPile, "landmark %s must not get a supply pile", id)
	}
}

func TestEmpiresLandmarkScoringFromFinalState(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards = map[string]int{"copper": 10, "silver": 2, "gold": 1}
	o.Cards = map[string]int{"silver": 5}
	require.Equal(t, 6, MustCard("museum").LandmarkScore(p, o, k))       // 3 distinct names x2
	require.Equal(t, 15, MustCard("fountain").LandmarkScore(p, o, k))    // 10+ Coppers
	require.Equal(t, 3, MustCard("palace").LandmarkScore(p, o, k))       // 1 Copper-Silver-Gold set
	require.Equal(t, -6, MustCard("bandit_fort").LandmarkScore(p, o, k)) // -2 x (2 Silver + 1 Gold)
	require.Equal(t, 10, MustCard("keep").LandmarkScore(p, o, k))        // Copper & Gold: owner >= opponent (+5 each)
	require.Equal(t, 0, MustCard("wall").LandmarkScore(p, o, k))         // 13 cards: none after the first 15
	// VP-pool landmarks have no final-state scoring (documented 0).
	require.Equal(t, 0, MustCard("aqueduct").LandmarkScore(p, o, k))
}

func TestEnchantressDurationMatDrawsTwoNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"silver", "gold", "copper"}
	MustCard("enchantress").PlayAction(p, o, k)
	require.Equal(t, []string{"enchantress"}, p.DurationMat) // stays in play
	require.Equal(t, 0, p.NextTurnCards)
	MustCard("enchantress").DurationEffect(p, o, k)
	require.Equal(t, 1, p.Hand["silver"])
	require.Equal(t, 1, p.Hand["gold"])
	require.Empty(t, p.DurationMat) // entry removed; copy discarded at this turn's Cleanup
}

func TestVillaOnGainPutsIntoHand(t *testing.T) {
	p, _, k := newTestPlayers()
	require.True(t, p.Gain(k, "villa", 1))
	require.Equal(t, 1, p.Actions) // +1 Action on gain (Buy-phase return stays unimplemented)
	require.Equal(t, 1, p.Hand["villa"])
}

func TestFarmersMarketPileCounterCycle(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("farmers_market")
	// Wiki FAQ cycle: $1, $2, $3, $4, then the next play takes the
	// 4VP on the pile (counter reset to 0, no Coins), then back to $1.
	for i, wantCoins := range []int{1, 3, 6, 10} {
		card.PlayAction(p, o, k)
		require.Equal(t, wantCoins, p.Coins, "play %d", i+1)
		require.Equal(t, i+1, k.PileCounter("farmers_market"), "play %d", i+1)
		require.Equal(t, i+1, p.Buys, "play %d", i+1)
		require.Equal(t, 0, p.VPTokens, "play %d", i+1)
	}
	card.PlayAction(p, o, k) // 5th play: pile holds 4VP
	require.Equal(t, 4, p.VPTokens)
	require.Equal(t, 10, p.Coins) // taking the VP pays no Coins
	require.Equal(t, 0, k.PileCounter("farmers_market"))
	require.Equal(t, 5, p.Buys)
	// The pile counter is kingdom-global: the opponent's play
	// continues the same cycle ($1 to them, counter 0 -> 1), and
	// p's next play pays $2.
	card.PlayAction(o, p, k)
	require.Equal(t, 1, o.Coins)
	require.Equal(t, 1, k.PileCounter("farmers_market"))
	card.PlayAction(p, o, k)
	require.Equal(t, 12, p.Coins)
	require.Equal(t, 2, k.PileCounter("farmers_market"))
}

func TestTemplePileAddsOnePerPlayAndTakenOnGain(t *testing.T) {
	// Wiki: exactly 1VP is added to the pile per Temple play,
	// regardless of how many (1-3) cards were trashed.
	p, _, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1}
	MustCard("temple").PlayAction(p, nil, k)
	require.Equal(t, 1, p.VPTokens) // +1VP for playing Temple itself
	require.Equal(t, 1, k.PileCounter("temple"))

	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p2.Cards = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	MustCard("temple").PlayAction(p2, o2, k2)
	require.Equal(t, 1, k2.PileCounter("temple")) // 3 trashed, still +1 to the pile

	// Gaining a Temple (by anyone) takes the whole accumulated pile.
	p3, o3, k3 := newTestPlayers()
	require.True(t, k3.AddPileCounter("temple", 3))
	require.True(t, o3.Gain(k3, "temple", 1))
	require.Equal(t, 3, o3.VPTokens)
	require.Equal(t, 0, k3.PileCounter("temple"))
	// A second gained Temple finds the pile empty.
	require.True(t, p3.Gain(k3, "temple", 1))
	require.Equal(t, 0, p3.VPTokens)
	require.Equal(t, 1, p3.Cards["temple"])
}

func TestWildHuntDrawAddsToPileAndCashInTakesPile(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "estate", "duchy"}
	card := MustCard("wild_hunt")
	// Pile below the cash-in threshold: +3 Cards and +1VP to the pile.
	card.PlayAction(p, o, k)
	require.Equal(t, 3, totalInHand(p))
	require.Equal(t, 1, k.PileCounter("wild_hunt"))
	require.Equal(t, 0, p.Cards["estate"])
	// Pile at 3VP: gain an Estate and take the pile VP instead.
	require.True(t, k.AddPileCounter("wild_hunt", 2))
	handBefore := totalInHand(p)
	card.PlayAction(p, o, k)
	require.Equal(t, 1, p.Cards["estate"])
	require.Contains(t, p.Discard, "estate")
	require.Equal(t, 3, p.VPTokens)
	require.Equal(t, 0, k.PileCounter("wild_hunt"))
	require.Equal(t, handBefore, totalInHand(p)) // no cards drawn in Estate mode

	// Empty Estate pile: the bot falls back to drawing (wiki would
	// allow choosing the Estate mode for no tokens).
	p2, o2, k2 := newTestPlayers()
	k2.Supply["estate"].Count = 0
	require.True(t, k2.AddPileCounter("wild_hunt", 5))
	p2.Deck = []string{"copper", "silver", "gold"}
	MustCard("wild_hunt").PlayAction(p2, o2, k2)
	require.Equal(t, 3, totalInHand(p2))
	require.Equal(t, 6, k2.PileCounter("wild_hunt"))
	require.Equal(t, 0, p2.VPTokens)
}

func TestTaxPileDebtSeedEventAndTakeOnGain(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("tax")
	p.TurnNumber = 1 // in-turn gain (setup gains at TurnNumber 0 are excluded)
	o.TurnNumber = 1

	// First in-turn gain lazily seeds 1 Debt per non-Gathering pile
	// and the gainer takes Silver's seeded Debt.
	require.True(t, p.Gain(k, "silver", 1))
	require.Equal(t, 1, p.Debt)
	require.Equal(t, 0, k.PileCounter("silver"))
	require.Equal(t, 1, k.PileCounter("gold"))
	// Gathering piles are never seeded (their Counter holds pile VP).
	require.Equal(t, 0, k.PileCounter("temple"))
	require.Equal(t, 0, k.PileCounter("wild_hunt"))

	// Buying Tax adds 2 Debt to one chosen pile (seeded 1 + 2 = 3).
	MustCard("tax").EventEffect(p, o, k)
	chosen := ""
	for id, pile := range k.Supply {
		if pile != nil && pile.Counter == 3 {
			require.Empty(t, chosen, "exactly one pile should hold the Tax Debt")
			chosen = id
		}
	}
	require.NotEmpty(t, chosen)
	// The next player to gain from that pile takes all 3 Debt.
	require.True(t, o.Gain(k, chosen, 1))
	require.Equal(t, 3, o.Debt)
	require.Equal(t, 0, k.PileCounter(chosen))

	// Tax ignores Gathering piles: gaining a Wild Hunt with VP on
	// its pile costs no Debt and leaves the counter untouched.
	require.True(t, k.AddPileCounter("wild_hunt", 2))
	require.True(t, p.Gain(k, "wild_hunt", 1))
	require.Equal(t, 1, p.Debt)
	require.Equal(t, 2, k.PileCounter("wild_hunt"))

	// Setup gains (TurnNumber 0, e.g. Initialize) seed but do not take.
	p2, _, k2 := newTestPlayers()
	k2.AddLandscape("tax")
	require.True(t, p2.Gain(k2, "silver", 1))
	require.Equal(t, 0, p2.Debt)
	require.Equal(t, 1, k2.PileCounter("silver"))
	require.Equal(t, 1, k2.PileCounter("gold"))
}

func TestArchiveSetAsideRoundtripViaDurationEffect(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "estate"}
	card := MustCard("archive")
	card.PlayAction(p, o, k)
	require.Equal(t, 1, p.Actions)
	require.Equal(t, 1, p.Hand["copper"]) // one into hand now
	require.Equal(t, []string{"silver", "gold"}, p.SetAside)
	require.Equal(t, []string{"archive"}, p.DurationMat)
	require.Equal(t, 0, p.NextTurnCards) // no next-turn draw approximation anymore
	require.Equal(t, []string{"estate"}, p.Deck)

	card.DurationEffect(p, o, k) // start of next turn: one more into hand
	require.Equal(t, 1, p.Hand["silver"])
	require.Equal(t, []string{"gold"}, p.SetAside)
	require.Equal(t, []string{"archive"}, p.DurationMat) // still one card to come

	card.DurationEffect(p, o, k) // start of the turn after: last card, mat entry dropped
	require.Equal(t, 1, p.Hand["gold"])
	require.Empty(t, p.SetAside)
	require.Empty(t, p.DurationMat)
}

func TestArchiveTwoCopiesDurationCounting(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "estate", "duchy", "province"}
	card := MustCard("archive")
	card.PlayAction(p, o, k)
	card.PlayAction(p, o, k)
	require.Equal(t, []string{"silver", "gold", "duchy", "province"}, p.SetAside)
	require.Equal(t, []string{"archive", "archive"}, p.DurationMat)

	fireDurationTurn := func() { // one DurationEffect firing per mat entry (snapshot)
		for _, id := range append([]string(nil), p.DurationMat...) {
			require.Equal(t, "archive", id)
			card.DurationEffect(p, o, k)
		}
	}
	fireDurationTurn() // next turn: one card from each Archive
	require.Equal(t, 1, p.Hand["silver"])
	require.Equal(t, 1, p.Hand["gold"])
	require.Equal(t, []string{"duchy", "province"}, p.SetAside)
	require.Equal(t, []string{"archive", "archive"}, p.DurationMat)

	fireDurationTurn() // turn after: the remaining cards, both entries dropped
	require.Equal(t, 1, p.Hand["duchy"])
	require.Equal(t, 1, p.Hand["province"])
	require.Empty(t, p.SetAside)
	require.Empty(t, p.DurationMat)
}

func TestTombWatchTrashAwardsVPToken(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("tomb")
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1}
	require.True(t, p.TrashCardFromHand(k, "copper", 1))
	require.Equal(t, 1, p.VPTokens) // +1VP per card trashed, paid immediately
	require.Equal(t, 0, MustCard("tomb").LandmarkScore(p, o, k))

	o.Hand = map[string]int{"estate": 1}
	o.Cards = map[string]int{"estate": 1}
	require.True(t, o.TrashCardFromHand(k, "estate", 1))
	require.Equal(t, 1, o.VPTokens) // each player earns for their own trashes
	require.Equal(t, 1, p.VPTokens)
}

// Wave-5 choice policy (Empires): Wild Hunt mode override forces the
// draw branch even when the default heuristic (pile >= 3VP with an
// Estate available) would cash in.
func TestWildHuntModeOverrideForcesDraw(t *testing.T) {
	p, o, k := newTestPlayers()
	require.True(t, k.AddPileCounter("wild_hunt", 3))
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "wild_hunt", Condition: always()}, Mode: "draw"},
	}
	p.Deck = []string{"copper", "silver", "gold", "estate", "duchy"}
	MustCard("wild_hunt").PlayAction(p, o, k)
	require.Equal(t, 3, totalInHand(p))             // drew 3 instead of cashing in
	require.Equal(t, 4, k.PileCounter("wild_hunt")) // 3VP kept + 1VP added by the draw mode
	require.Equal(t, 0, p.VPTokens)                 // pile VP not taken
	require.Equal(t, 0, p.Cards["estate"])          // no Estate gained

	// Converse: forcing "estate" below the default cash-in threshold
	// gains the Estate and takes whatever pile VP there is.
	p2, o2, k2 := newTestPlayers()
	require.True(t, k2.AddPileCounter("wild_hunt", 2))
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "wild_hunt", Condition: always()}, Mode: "estate"},
	}
	p2.Deck = []string{"copper", "silver", "gold"}
	MustCard("wild_hunt").PlayAction(p2, o2, k2)
	require.Equal(t, 1, p2.Cards["estate"])
	require.Equal(t, 2, p2.VPTokens)
	require.Equal(t, 0, k2.PileCounter("wild_hunt"))
	require.Equal(t, 0, totalInHand(p2)) // no cards drawn in Estate mode
}

// Wave-5 choice policy (Empires): Temple amount override 0 trashes
// nothing (the +1VP for playing Temple and the +1 pile VP still
// apply, per the printed text); amount 1 trashes exactly one card.
func TestTempleAmountOverrideZeroTrashesNothing(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p.Cards = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "temple", Condition: always()}, Amount: 0},
	}
	MustCard("temple").PlayAction(p, o, k)
	require.Equal(t, 1, p.VPTokens) // Temple's own +1VP still applies
	require.Equal(t, 3, totalInHand(p))
	require.Empty(t, k.Trash)
	require.Equal(t, 1, k.PileCounter("temple")) // pile still gains exactly 1VP per play

	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p2.Cards = map[string]int{"copper": 1, "estate": 1, "silver": 1}
	p2.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "temple", Condition: always()}, Amount: 1},
	}
	MustCard("temple").PlayAction(p2, o2, k2)
	require.Equal(t, 2, totalInHand(p2))
	require.Len(t, k2.Trash, 1)
	require.Equal(t, 1, k2.Trash["estate"]) // testPriorities trash order: estate before copper
}

// Wave-5 choice policy (Empires): Charm's mode selection point.
// Default "buy" pays +1 Buy/+$2 as before; a strategy choosing the
// "copy" mode string gets it back from ChooseMode, and the branch
// stays documented-unimplemented (no Coins/Buys) — see the Charm
// registration comment.
func TestCharmModeStringAndBuyDefault(t *testing.T) {
	card := MustCard("charm")
	require.Nil(t, card.PlayTreasure)
	require.NotNil(t, card.PlayTreasureFull)

	p, o, k := newTestPlayers()
	p.Coins, p.Buys = 0, 0
	card.PlayTreasureFull(p, o, k, 1) // no ModePriority entry: default "buy"
	require.Equal(t, 2, p.Coins)
	require.Equal(t, 1, p.Buys)

	p2, o2, k2 := newTestPlayers()
	p2.Coins, p2.Buys = 0, 0
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "charm", Condition: always()}, Mode: "copy"},
	}
	require.Equal(t, "copy", p2.ChooseMode("charm", o2, k2, "buy"))
	card.PlayTreasureFull(p2, o2, k2, 1)
	require.Equal(t, 0, p2.Coins) // documented-unimplemented branch: no pay-out
	require.Equal(t, 0, p2.Buys)
}

// Wave-5 choice policy (Empires): Crown defaults to replaying the
// best Treasure twice (treasure phase) and a forced "coins" mode
// pays +$2 instead in both phases.
func TestCrownModeOverrideCoinsAndDefaultReplay(t *testing.T) {
	card := MustCard("crown")
	require.Nil(t, card.PlayTreasure)
	require.NotNil(t, card.PlayTreasureFull)

	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"gold": 1}
	p.Cards = map[string]int{"gold": 1}
	card.PlayTreasureFull(p, o, k, 1) // default "replay": Gold played twice
	require.Equal(t, 6, p.Coins)
	require.Equal(t, 0, p.Hand["gold"])

	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"gold": 1}
	p2.Cards = map[string]int{"gold": 1}
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "crown", Condition: always()}, Mode: "coins"},
	}
	card.PlayTreasureFull(p2, o2, k2, 1)
	require.Equal(t, 2, p2.Coins)
	require.Equal(t, 1, p2.Hand["gold"]) // not replayed
	require.Empty(t, p2.CardsInPlay)

	// Same "coins" entry in the Action phase: +$2, Action not replayed.
	p3, o3, k3 := newTestPlayers()
	p3.Hand = map[string]int{"village": 1}
	p3.Cards = map[string]int{"village": 1}
	p3.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "crown", Condition: always()}, Mode: "coins"},
	}
	card.PlayAction(p3, o3, k3)
	require.Equal(t, 2, p3.Coins)
	require.Equal(t, 1, p3.Hand["village"])
	require.Equal(t, 0, p3.Actions)
}

// Wave-5 choice policy (Empires Events): Advance defaults to the
// trash-and-gain heuristic; a forced "pass" declines the may.
func TestAdvanceModeOverridePassAndDefaultTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"village": 1, "copper": 1}
	p.Cards = map[string]int{"village": 1, "copper": 1}
	MustCard("advance").EventEffect(p, o, k) // default "trash"
	require.Equal(t, 0, p.Hand["village"])
	require.Equal(t, 1, k.Trash["village"])
	require.Len(t, p.GainedThisTurn, 1)
	gained := MustCard(p.GainedThisTurn[0])
	require.True(t, gained.HasType(CardTypeAction))
	require.LessOrEqual(t, gained.Cost, 6)

	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"village": 1, "copper": 1}
	p2.Cards = map[string]int{"village": 1, "copper": 1}
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "advance", Condition: always()}, Mode: "pass"},
	}
	MustCard("advance").EventEffect(p2, o2, k2)
	require.Equal(t, 1, p2.Hand["village"])
	require.Empty(t, k2.Trash)
	require.Empty(t, p2.GainedThisTurn)
}

// Common-mechanics sweep (docs/common-mechanics.md §3/§5, MAJOR family):
// Advance's gain keeps the deleted empiresGainUpTo no-BuyPriority shape
// via a nil-owner ChooseGainUpToCost + Gain, so the most expensive
// eligible Action wins even when BuyPriority prefers a cheaper one
// (a priority-first GainUpToCost would gain Village here).
func TestAdvanceGainIgnoresBuyPriority(t *testing.T) {
	p, o, k := newTestPlayers()
	for _, pile := range k.Supply {
		pile.Count = 0
	}
	k.Supply["village"].Count = 10 // $3 Action, the BuyPriority pick
	k.Supply["smithy"].Count = 10  // $4 Action, the highest-cost fallback pick
	k.Supply["silver"].Count = 10  // not an Action: the Accept predicate excludes it
	p.Priorities.BuyPriority = []CardCondition{{CardID: "village", Condition: always()}}
	p.Hand = map[string]int{"moat": 1}
	p.Cards = map[string]int{"moat": 1}
	MustCard("advance").EventEffect(p, o, k)
	require.Equal(t, 0, p.Hand["moat"]) // the Action Advance trashes
	require.Equal(t, 1, k.Trash["moat"])
	require.Equal(t, 1, p.Cards["smithy"]) // $4 fallback, NOT the $3 Village priority pick
	require.Equal(t, 0, p.Cards["village"])
}

// Same MAJOR-family preservation for Banquet: highest-cost non-Victory
// card costing up to $5, ignoring BuyPriority (which prefers Silver).
func TestBanquetGainIgnoresBuyPriority(t *testing.T) {
	p, o, k := newTestPlayers()
	for _, pile := range k.Supply {
		pile.Count = 0
	}
	k.Supply["copper"].Count = 10
	k.Supply["silver"].Count = 10 // $3 non-Victory, the BuyPriority pick
	k.Supply["smithy"].Count = 10 // $4 non-Victory, the highest-cost fallback pick
	k.Supply["duchy"].Count = 10  // $5 Victory: the Accept predicate excludes it
	p.Priorities.BuyPriority = []CardCondition{{CardID: "silver", Condition: always()}}
	MustCard("banquet").EventEffect(p, o, k)
	require.Equal(t, 2, p.Cards["copper"]) // Banquet's two fixed Coppers
	require.Equal(t, 1, p.Cards["smithy"]) // $4 fallback, NOT the $3 Silver priority pick
	require.Equal(t, 0, p.Cards["silver"])
	require.Equal(t, 0, p.Cards["duchy"])
}

// Wave-5 choice policy (Empires Events): Annex defaults to keeping
// the 5 most valuable discard cards; an amount override keeps fewer.
func TestAnnexAmountOverrideAndDefaultKeepFive(t *testing.T) {
	discard := []string{"copper", "silver", "gold", "estate", "duchy", "copper", "silver"}

	p, o, k := newTestPlayers()
	p.Discard = append([]string(nil), discard...)
	for _, id := range p.Discard {
		p.Cards[id]++
	}
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "annex", Condition: always()}, Amount: 2},
	}
	MustCard("annex").EventEffect(p, o, k)
	require.Equal(t, 8, p.Debt)
	// Kept the 2 most valuable (Gold, Duchy); gained Duchy lands in discard.
	require.Equal(t, []string{"gold", "duchy", "duchy"}, p.Discard)
	require.Len(t, p.Deck, 5) // the rest shuffled into the deck
	require.Contains(t, p.Deck, "estate")

	p2, o2, k2 := newTestPlayers()
	p2.Discard = append([]string(nil), discard...)
	for _, id := range p2.Discard {
		p2.Cards[id]++
	}
	MustCard("annex").EventEffect(p2, o2, k2) // default: keep 5 most valuable
	require.Equal(t, 8, p2.Debt)
	require.Equal(t, []string{"gold", "duchy", "silver", "silver", "estate", "duchy"}, p2.Discard)
	require.Equal(t, []string{"copper", "copper"}, p2.Deck)
}

// Wave-6 pool Landmark (module text): Aqueduct moves 1VP from the
// Silver/Gold piles (the setup-seeded Treasure piles) into a pool on
// Treasure gains, and a Victory gain takes the whole pool. It is
// NOT a flat 2VP per Victory gained: a Victory gain with an empty
// pool pays nothing, and pool tokens left untaken do not score.
func TestAqueductPoolTokensAndScore(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("aqueduct")

	// Setup gains (TurnNumber still 0, as in Initialize) never fire.
	require.True(t, p.Gain(k, "silver", 1))
	require.Equal(t, 0, LandmarkTokenCount(p, "aqueduct_pool"))
	require.Equal(t, 0, MustCard("aqueduct").LandmarkScore(p, o, k))

	p.TurnNumber = 1
	o.TurnNumber = 1
	require.True(t, p.Gain(k, "silver", 1))
	require.True(t, p.Gain(k, "gold", 1))
	require.Equal(t, 2, LandmarkTokenCount(p, "aqueduct_pool"))
	require.Equal(t, 0, MustCard("aqueduct").LandmarkScore(p, o, k)) // pool not yet taken

	require.True(t, p.Gain(k, "estate", 1)) // Victory: take the whole pool
	require.Equal(t, 2, LandmarkTokenCount(p, "aqueduct"))
	require.Equal(t, 0, LandmarkTokenCount(p, "aqueduct_pool"))
	require.Equal(t, 2, MustCard("aqueduct").LandmarkScore(p, o, k))

	require.True(t, p.Gain(k, "duchy", 1)) // Victory with empty pool pays 0
	require.Equal(t, 2, LandmarkTokenCount(p, "aqueduct"))

	// Pools are per-player: the opponent's move/take is independent.
	require.True(t, o.Gain(k, "gold", 1))
	require.True(t, o.Gain(k, "province", 1))
	require.Equal(t, 1, LandmarkTokenCount(o, "aqueduct"))
	require.Equal(t, 2, LandmarkTokenCount(p, "aqueduct"))

	// Copper's pile is not setup-seeded, so gaining one moves nothing.
	require.True(t, p.Gain(k, "copper", 1))
	require.Equal(t, 0, LandmarkTokenCount(p, "aqueduct_pool"))
}

// Wave-6 pool Landmark (module text): Colonnade pays 2VP when you
// gain an Action card while a copy of that Action is in play — per
// copy gained. It is NOT a distinct-card-gained bonus.
func TestColonnadeCopyInPlayTokensAndScore(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("colonnade")
	p.TurnNumber = 1
	o.TurnNumber = 1
	p.CardsInPlay = []string{"village"}

	require.True(t, p.Gain(k, "village", 1)) // copy in play: +2
	require.Equal(t, 2, LandmarkTokenCount(p, "colonnade"))
	require.Equal(t, 2, MustCard("colonnade").LandmarkScore(p, o, k))

	require.True(t, p.Gain(k, "smithy", 1)) // no copy in play: +0
	require.Equal(t, 2, LandmarkTokenCount(p, "colonnade"))

	require.True(t, p.Gain(k, "village", 1)) // each gained copy pays again
	require.Equal(t, 4, LandmarkTokenCount(p, "colonnade"))

	p.CardsInPlay = append(p.CardsInPlay, "gold")
	require.True(t, p.Gain(k, "gold", 1)) // non-Action in play: +0
	require.Equal(t, 4, LandmarkTokenCount(p, "colonnade"))

	require.True(t, o.Gain(k, "village", 1)) // opponent has no Village in play
	require.Equal(t, 0, LandmarkTokenCount(o, "colonnade"))
}

// Wave-6 pool Landmarks (module texts): Basilica (+2 per gain while
// holding $2+, read at watch time), Battlefield (+2 per Victory
// gained) and Labyrinth (+2 on the second gain of a turn only), plus
// Defiled Shrine (move 1 per non-Gathering Action gained; a Curse
// gain takes the whole pool).
func TestEmpiresPoolLandmarksBasilicaBattlefieldLabyrinthDefiled(t *testing.T) {
	// Basilica.
	p, o, k := newTestPlayers()
	k.AddLandscape("basilica")
	p.TurnNumber, o.TurnNumber = 1, 1
	p.Coins = 3
	require.True(t, p.Gain(k, "copper", 1))
	require.Equal(t, 2, LandmarkTokenCount(p, "basilica"))
	require.Equal(t, 2, MustCard("basilica").LandmarkScore(p, o, k))
	p.Coins = 1
	require.True(t, p.Gain(k, "copper", 1)) // below $2: +0
	require.Equal(t, 2, LandmarkTokenCount(p, "basilica"))
	p.Coins = 2
	require.True(t, p.Gain(k, "silver", 1))
	require.Equal(t, 4, LandmarkTokenCount(p, "basilica"))

	// Battlefield.
	p2, o2, k2 := newTestPlayers()
	k2.AddLandscape("battlefield")
	p2.TurnNumber, o2.TurnNumber = 1, 1
	require.True(t, p2.Gain(k2, "duchy", 1)) // Victory: +2
	require.Equal(t, 2, LandmarkTokenCount(p2, "battlefield"))
	require.True(t, p2.Gain(k2, "copper", 1)) // non-Victory: +0
	require.Equal(t, 2, LandmarkTokenCount(p2, "battlefield"))
	require.True(t, p2.Gain(k2, "province", 1))
	require.Equal(t, 4, LandmarkTokenCount(p2, "battlefield"))
	require.Equal(t, 4, MustCard("battlefield").LandmarkScore(p2, o2, k2))
	require.True(t, o2.Gain(k2, "estate", 1))
	require.Equal(t, 2, LandmarkTokenCount(o2, "battlefield"))

	// Labyrinth: exactly the second gain of the turn pays.
	p3, o3, k3 := newTestPlayers()
	k3.AddLandscape("labyrinth")
	p3.TurnNumber = 1
	require.True(t, p3.Gain(k3, "silver", 1)) // first gain: +0
	require.Equal(t, 0, LandmarkTokenCount(p3, "labyrinth"))
	require.True(t, p3.Gain(k3, "copper", 1)) // second gain: +2
	require.Equal(t, 2, LandmarkTokenCount(p3, "labyrinth"))
	require.True(t, p3.Gain(k3, "gold", 1)) // third gain: +0
	require.Equal(t, 2, LandmarkTokenCount(p3, "labyrinth"))
	require.Equal(t, 2, MustCard("labyrinth").LandmarkScore(p3, o3, k3))
	p3.GainedThisTurn = nil // next turn (Cleanup resets this in play)
	require.True(t, p3.Gain(k3, "silver", 1))
	require.True(t, p3.Gain(k3, "copper", 1))
	require.Equal(t, 4, LandmarkTokenCount(p3, "labyrinth"))

	// Defiled Shrine.
	p4, o4, k4 := newTestPlayers()
	k4.AddLandscape("defiled_shrine")
	p4.TurnNumber, o4.TurnNumber = 1, 1
	require.True(t, p4.Gain(k4, "village", 1))
	require.True(t, p4.Gain(k4, "smithy", 1))
	require.Equal(t, 2, LandmarkTokenCount(p4, "defiled_shrine_pool"))
	require.Equal(t, 0, MustCard("defiled_shrine").LandmarkScore(p4, o4, k4))
	require.True(t, p4.Gain(k4, "temple", 1)) // Gathering pile: moves nothing
	require.Equal(t, 2, LandmarkTokenCount(p4, "defiled_shrine_pool"))
	require.True(t, p4.Gain(k4, "curse", 1)) // Curse take: sweep the pool
	require.Equal(t, 2, LandmarkTokenCount(p4, "defiled_shrine"))
	require.Equal(t, 0, LandmarkTokenCount(p4, "defiled_shrine_pool"))
	require.Equal(t, 2, MustCard("defiled_shrine").LandmarkScore(p4, o4, k4))
	require.True(t, p4.Gain(k4, "curse", 1)) // empty pool: +0
	require.Equal(t, 2, LandmarkTokenCount(p4, "defiled_shrine"))
	require.True(t, o4.Gain(k4, "village", 1))
	require.True(t, o4.Gain(k4, "curse", 1))
	require.Equal(t, 1, LandmarkTokenCount(o4, "defiled_shrine"))
	require.Equal(t, 2, LandmarkTokenCount(p4, "defiled_shrine"))
}

// Wave-6 HasCoinInText: Empires Action cards whose module text has a
// +$ amount. Bare $ amounts (cost limits/conditions) do not count.
func TestEmpiresHasCoinInTextFlags(t *testing.T) {
	for _, id := range []string{
		"catapult", "chariot_race", "farmers_market", "gladiator",
		"legionary", "emporium", "sacrifice", "villa", "opulent_castle",
	} {
		require.True(t, MustCard(id).HasType(CardTypeAction), id)
		require.True(t, MustCard(id).HasCoinInText, id)
	}
	// engineer/overlord: "up to $N" bare amounts. patrician: "$5 or
	// more" condition. crown: current module text has no +$ amount
	// (and it is a Treasure besides, so Capitalism ignores it).
	for _, id := range []string{"archive", "engineer", "overlord", "patrician", "crown", "wild_hunt"} {
		require.False(t, MustCard(id).HasCoinInText, id)
	}
}
