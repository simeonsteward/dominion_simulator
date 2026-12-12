package core

import "testing"

// Renaissance tests. Effects follow the wiki texts verified in
// cards_renaissance.go. Phase-3 self-hooks (OnGain/OnTrash/Cleanup/
// Duration/PlayTreasureFull) and Phase-4 Wave-3 hooks (WatchGain/
// WatchTrash observers, TurnStart/EndOfBuy/OnShuffle project effects)
// are asserted directly and through the central paths; the Wave-6
// plug-in (Citadel WatchPlay replay, Capitalism HasCoinInText flags,
// Fleet registration) is covered at the end of this file. Remaining
// omissions (Artifacts, Patron reveals by other cards) are noted
// inline.

func TestRenaissanceActingTroupeVillagersAndSelfTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["acting_troupe"] = 1
	p.Cards["acting_troupe"] = 1
	MustCard("acting_troupe").PlayAction(p, o, k)
	// Wiki: +4 Villagers, trash this.
	if p.Villagers != 4 {
		t.Fatalf("expected 4 Villagers, got %d", p.Villagers)
	}
	if p.Hand["acting_troupe"] != 0 || p.Cards["acting_troupe"] != 0 {
		t.Fatalf("expected Acting Troupe trashed from hand/owned, hand=%d cards=%d", p.Hand["acting_troupe"], p.Cards["acting_troupe"])
	}
	if k.Trash["acting_troupe"] != 1 {
		t.Fatalf("expected Acting Troupe in trash, got %d", k.Trash["acting_troupe"])
	}
}

func TestRenaissanceDucatTreasure(t *testing.T) {
	p, _, _ := newTestPlayers()
	card := MustCard("ducat")
	if card.Cost != 2 || !card.HasType(CardTypeTreasure) {
		t.Fatalf("expected Ducat $2 Treasure, got cost=%d types=%v", card.Cost, card.Types)
	}
	// Wiki on-play: +1 Coffers, +1 Buy, no Coin. (On-gain Copper trash is
	// asserted in TestRenaissanceDucatOnGainTrashesCopper below.)
	card.PlayTreasure(p, 1)
	if p.Coins != 0 || p.Coffers != 1 || p.Buys != 1 {
		t.Fatalf("expected +0 coins +1 Coffers +1 Buy, got coins=%d coffers=%d buys=%d", p.Coins, p.Coffers, p.Buys)
	}
}

func TestRenaissancePriest(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	MustCard("priest").PlayAction(p, o, k)
	// Wiki: +$2, trash a card from hand. The rest-of-turn +$2 per later
	// trash (WatchTrashEffect) does not pay for this first trash —
	// Priest is not in CardsInPlay yet during its own PlayAction.
	// See TestRenaissancePriestWatchTrashBonus below.
	if p.Coins != 2 {
		t.Fatalf("expected +2 coins, got %d", p.Coins)
	}
	if p.Hand["copper"] != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("expected copper trashed, hand=%d trash=%d", p.Hand["copper"], k.Trash["copper"])
	}
}

func TestRenaissanceScholarDiscardsAndDrawsSeven(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"estate": 1}
	p.Cards["estate"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	MustCard("scholar").PlayAction(p, o, k)
	// Wiki: discard your hand, +7 Cards.
	if totalInHand(p) != 7 || p.Hand["copper"] != 7 {
		t.Fatalf("expected hand of 7 coppers, got %v", p.Hand)
	}
	foundEstate := false
	for _, id := range p.Discard {
		if id == "estate" {
			foundEstate = true
		}
	}
	if !foundEstate {
		t.Fatalf("expected discarded estate in discard pile, got %v", p.Discard)
	}
}

func TestRenaissanceSwashbucklerCoffersAndGold(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p.Discard = []string{"estate"}
	p.Coffers = 3
	MustCard("swashbuckler").PlayAction(p, o, k)
	// Wiki: +3 Cards; discard non-empty afterwards => +1 Coffers; at
	// >=4 Coffers take Treasure Chest (approximated here as one Gold).
	if totalInHand(p) != 3 {
		t.Fatalf("expected to draw 3, hand=%v", p.Hand)
	}
	if p.Coffers != 4 {
		t.Fatalf("expected 4 Coffers, got %d", p.Coffers)
	}
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected one Gold from Treasure Chest approximation, got %d", p.Cards["gold"])
	}
}

func TestRenaissanceTreasurerGainsTreasureFromTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Trash["gold"] = 1
	MustCard("treasurer").PlayAction(p, o, k)
	// Wiki: +$3, choose one — gain a Treasure from the trash to hand.
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins, got %d", p.Coins)
	}
	if p.Hand["gold"] != 1 || k.Trash["gold"] != 0 {
		t.Fatalf("expected gold moved trash->hand, hand=%d trash=%d", p.Hand["gold"], k.Trash["gold"])
	}
}

func TestRenaissanceRecruiterVillagesPerCost(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	p.Cards["silver"] = 2
	p.Deck = []string{"silver", "silver"}
	MustCard("recruiter").PlayAction(p, o, k)
	// Wiki: +2 Cards, trash a card from hand, +1 Villager per $1 it
	// costs (Silver $3 => 3 Villagers).
	if p.Villagers != 3 {
		t.Fatalf("expected 3 Villagers, got %d", p.Villagers)
	}
	if p.Hand["silver"] != 1 || k.Trash["silver"] != 1 {
		t.Fatalf("expected one silver drawn+kept and one trashed, hand=%v trash=%d", p.Hand, k.Trash["silver"])
	}
}

func TestRenaissanceSeerKeepsTwoToFourCostCards(t *testing.T) {
	p, o, k := newTestPlayers()
	// +1 Card draw takes copper; reveal then shows silver ($3), estate
	// ($2), province ($8). $2-$4 go to hand; province returns on top.
	p.Deck = []string{"copper", "silver", "estate", "province", "gold"}
	MustCard("seer").PlayAction(p, o, k)
	if p.Actions != 1 {
		t.Fatalf("expected +1 Action, got %d", p.Actions)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || p.Hand["estate"] != 1 {
		t.Fatalf("expected copper drawn and silver+estate kept, hand=%v", p.Hand)
	}
	if len(p.Deck) == 0 || p.Deck[0] != "province" {
		t.Fatalf("expected province put back on top, deck=%v", p.Deck)
	}
}

func TestRenaissanceDucatOnGainTrashesCopper(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	if !p.Gain(k, "ducat", 1) {
		t.Fatal("gain Ducat failed")
	}
	// Wiki on-gain: may trash a Copper from hand (heuristic: always take
	// it when held). The gained Ducat itself is owned/discarded normally.
	if p.Hand["copper"] != 0 || p.Cards["copper"] != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("expected Copper trashed on gain, hand=%d cards=%d trash=%d", p.Hand["copper"], p.Cards["copper"], k.Trash["copper"])
	}
	if p.Cards["ducat"] != 1 {
		t.Fatalf("expected gained Ducat owned, Cards[ducat]=%d", p.Cards["ducat"])
	}
}

func TestRenaissanceLackeysOnGainVillagers(t *testing.T) {
	p, _, k := newTestPlayers()
	if !p.Gain(k, "lackeys", 1) {
		t.Fatal("gain Lackeys failed")
	}
	// Wiki on-gain: +2 Villagers.
	if p.Villagers != 2 || p.Cards["lackeys"] != 1 {
		t.Fatalf("expected 2 Villagers and Lackeys owned, villagers=%d cards=%d", p.Villagers, p.Cards["lackeys"])
	}
}

func TestRenaissanceSilkMerchantOnGainAndOnTrashTokens(t *testing.T) {
	p, _, k := newTestPlayers()
	if !p.Gain(k, "silk_merchant", 1) {
		t.Fatal("gain Silk Merchant failed")
	}
	// Wiki on-gain: +1 Coffers, +1 Villager.
	if p.Coffers != 1 || p.Villagers != 1 {
		t.Fatalf("expected +1 Coffers/+1 Villager on gain, coffers=%d villagers=%d", p.Coffers, p.Villagers)
	}
	// Wiki on-trash: same tokens. Simulate a second owned copy in hand
	// being trashed by another card's effect.
	p.Hand["silk_merchant"] = 1
	p.Cards["silk_merchant"] = 2
	if !p.TrashCardFromHand(k, "silk_merchant", 1) {
		t.Fatal("trash Silk Merchant failed")
	}
	if p.Coffers != 2 || p.Villagers != 2 || k.Trash["silk_merchant"] != 1 {
		t.Fatalf("expected +1 Coffers/+1 Villager on trash, coffers=%d villagers=%d trash=%d", p.Coffers, p.Villagers, k.Trash["silk_merchant"])
	}
}

func TestRenaissanceSpicesOnGainCoffers(t *testing.T) {
	p, _, k := newTestPlayers()
	if !p.Gain(k, "spices", 1) {
		t.Fatal("gain Spices failed")
	}
	// Wiki on-gain: +2 Coffers.
	if p.Coffers != 2 || p.Cards["spices"] != 1 {
		t.Fatalf("expected 2 Coffers and Spices owned, coffers=%d cards=%d", p.Coffers, p.Cards["spices"])
	}
}

func TestRenaissanceExperimentOnGainGainsSecondCopyOnly(t *testing.T) {
	p, _, k := newTestPlayers()
	before := k.Supply["experiment"].Count
	if !p.Gain(k, "experiment", 1) {
		t.Fatal("gain Experiment failed")
	}
	// Wiki on-gain: gain another Experiment (that doesn't come with
	// another). Kingdom.hookDepth suppresses the nested gain's own
	// OnGainEffect, so exactly 2 copies total are gained.
	if p.Cards["experiment"] != 2 {
		t.Fatalf("expected exactly 2 Experiments owned, got %d", p.Cards["experiment"])
	}
	if got := k.Supply["experiment"].Count; got != before-2 {
		t.Fatalf("expected supply to drop by 2 (%d -> %d), got %d", before, before-2, got)
	}
}

func TestRenaissanceImproveCleanupTrashesActionAndGainsExact(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"smithy", "improve"}
	p.Cards["smithy"] = 1
	p.Cards["improve"] = 1
	// Play is now coin-only; the trash/gain happens at Clean-up.
	MustCard("improve").PlayAction(p, o, k)
	if p.Coins != 2 || k.Trash["smithy"] != 0 {
		t.Fatalf("expected +$2 and no play-time trash, coins=%d trash=%d", p.Coins, k.Trash["smithy"])
	}
	MustCard("improve").CleanupEffect(p, o, k)
	// Wiki Clean-up: trash an Action in play (heuristic: highest cost,
	// Smithy $4) to gain a card costing exactly $1 more ($5).
	if k.Trash["smithy"] != 1 || p.Cards["smithy"] != 0 {
		t.Fatalf("expected Smithy trashed at cleanup, trash=%d cards=%d", k.Trash["smithy"], p.Cards["smithy"])
	}
	for _, id := range p.CardsInPlay {
		if id == "smithy" {
			t.Fatalf("expected Smithy removed from play, inPlay=%v", p.CardsInPlay)
		}
	}
	if len(p.GainedThisTurn) != 1 {
		t.Fatalf("expected exactly one gained card, GainedThisTurn=%v", p.GainedThisTurn)
	}
	gained := p.GainedThisTurn[0]
	if MustCard(gained).Cost != 5 || p.Cards[gained] != 1 {
		t.Fatalf("expected a $5 card gained (Smithy $4 + $1), gained=%s cost=%d cards=%d", gained, MustCard(gained).Cost, p.Cards[gained])
	}
}

func TestRenaissanceImproveCleanupTrashesItselfWhenAlone(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"improve"}
	p.Cards["improve"] = 1
	MustCard("improve").CleanupEffect(p, o, k)
	// Wiki expressly allows trashing the Improve itself: $3 -> gain $4.
	if k.Trash["improve"] != 1 || p.Cards["improve"] != 0 {
		t.Fatalf("expected Improve trashed at cleanup, trash=%d cards=%d", k.Trash["improve"], p.Cards["improve"])
	}
	if len(p.GainedThisTurn) != 1 || MustCard(p.GainedThisTurn[0]).Cost != 4 {
		t.Fatalf("expected a $4 card gained (Improve $3 + $1), GainedThisTurn=%v", p.GainedThisTurn)
	}
}

func TestRenaissanceScepterReplaysActionInPlay(t *testing.T) {
	card := MustCard("scepter")
	if card.Cost != 5 || !card.HasType(CardTypeTreasure) || !card.HasType(CardTypeCommand) {
		t.Fatalf("expected Scepter $5 Treasure-Command, got cost=%d types=%v", card.Cost, card.Types)
	}
	if card.PlayTreasureFull == nil {
		t.Fatal("expected Scepter to use PlayTreasureFull")
	}
	// Replay branch: most recent non-Command Action still in play
	// (Smithy: +3 Cards) is played once more instead of +$2.
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"smithy"}
	p.Cards["smithy"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	card.PlayTreasureFull(p, o, k, 1)
	if p.Hand["copper"] != 3 || p.Coins != 0 {
		t.Fatalf("expected Smithy replayed (+3 Cards, no coins), hand=%v coins=%d", p.Hand, p.Coins)
	}
	// Per-copy semantics: quantity 2 replays the Action twice.
	p2, o2, k2 := newTestPlayers()
	p2.CardsInPlay = []string{"smithy"}
	p2.Cards["smithy"] = 1
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	card.PlayTreasureFull(p2, o2, k2, 2)
	if p2.Hand["copper"] != 6 || p2.Coins != 0 {
		t.Fatalf("expected Smithy replayed twice for 2 copies, hand=%v coins=%d", p2.Hand, p2.Coins)
	}
	// Fallback branch: no Action in play -> +$2 per copy.
	p3, o3, k3 := newTestPlayers()
	card.PlayTreasureFull(p3, o3, k3, 2)
	if p3.Coins != 4 {
		t.Fatalf("expected +$2 per copy with no Action in play, coins=%d", p3.Coins)
	}
}

func TestRenaissanceCargoShipDurationDrawsNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"silver", "copper", "copper"}
	MustCard("cargo_ship").PlayAction(p, o, k)
	// On play: +$2 and a DurationMat entry (no NextTurnCards any more).
	if p.Coins != 2 || p.NextTurnCards != 0 || len(p.DurationMat) != 1 || p.DurationMat[0] != "cargo_ship" {
		t.Fatalf("expected +$2, DurationMat=[cargo_ship], NextTurnCards=0; got coins=%d next=%d mat=%v", p.Coins, p.NextTurnCards, p.DurationMat)
	}
	// DurationEffect (start of next turn): draw 1 (documented approx of
	// putting the set-aside gained card into hand) and remove the entry.
	MustCard("cargo_ship").DurationEffect(p, o, k)
	if p.Hand["silver"] != 1 || len(p.DurationMat) != 0 {
		t.Fatalf("expected Silver drawn and mat cleared, hand=%v mat=%v", p.Hand, p.DurationMat)
	}
	// Through a real Turn: the entry fires at turn start and the retained
	// copy is discarded at that turn's Clean-up.
	p2, o2, k2 := newTestPlayers()
	p2.DurationMat = []string{"cargo_ship"}
	p2.CardsInPlay = []string{"cargo_ship"}
	p2.Cards["cargo_ship"] = 1
	p2.Deck = []string{"estate", "estate", "estate", "estate", "estate", "estate", "estate", "estate"}
	p2.Turn(o2, k2)
	if len(p2.DurationMat) != 0 {
		t.Fatalf("expected DurationMat cleared after Turn, got %v", p2.DurationMat)
	}
	found := false
	for _, id := range p2.Discard {
		if id == "cargo_ship" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Cargo Ship discarded at next Clean-up, discard=%v inPlay=%v", p2.Discard, p2.CardsInPlay)
	}
}

func TestRenaissanceResearchDurationDrawsTrashedCostCount(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["silver"] = 1
	p.Cards["silver"] = 1
	p.Deck = []string{"estate", "estate", "estate", "estate", "estate", "estate"}
	MustCard("research").PlayAction(p, o, k)
	// +1 Action, trash Silver ($3): mat holds one entry per set-aside
	// card, and NextTurnCards is no longer used.
	if p.Actions != 1 || p.Hand["silver"] != 0 || k.Trash["silver"] != 1 {
		t.Fatalf("expected +1 Action and Silver trashed, actions=%d hand=%v trash=%d", p.Actions, p.Hand, k.Trash["silver"])
	}
	if p.NextTurnCards != 0 || len(p.DurationMat) != 3 {
		t.Fatalf("expected 3 DurationMat entries and NextTurnCards=0, mat=%v next=%d", p.DurationMat, p.NextTurnCards)
	}
	for _, id := range append([]string(nil), p.DurationMat...) {
		if id != "research" {
			t.Fatalf("expected only research mat entries, got %v", p.DurationMat)
		}
		MustCard("research").DurationEffect(p, o, k)
	}
	if p.Hand["estate"] != 3 || len(p.DurationMat) != 0 {
		t.Fatalf("expected 3 cards drawn (one per entry) and mat cleared, hand=%v mat=%v", p.Hand, p.DurationMat)
	}
}

func TestRenaissanceProjectsRegistered(t *testing.T) {
	expected := map[string]int{
		"academy": 5, "barracks": 6, "canal": 7, "capitalism": 5,
		"cathedral": 3, "citadel": 8, "city_gate": 3, "crop_rotation": 6,
		"exploration": 4, "fair": 4, "fleet": 5, "guildhall": 5,
		"innovation": 6, "pageant": 3, "piazza": 5, "road_network": 5,
		"sewers": 3, "silos": 4, "sinister_plot": 4, "star_chart": 3,
	}
	_, _, k := newTestPlayers()
	if len(expected) != 20 {
		t.Fatal("test table must list all 20 Renaissance Projects")
	}
	for id, cost := range expected {
		card := MustCard(id)
		if card.Cost != cost || !card.HasType(CardTypeProject) {
			t.Fatalf("project %s: expected $%d Project, got cost=%d types=%v", id, cost, card.Cost, card.Types)
		}
		if card.ProjectEffect != nil {
			t.Fatalf("project %s: expected nil ProjectEffect (no one-shot buy effect), got non-nil", id)
		}
		if _, ok := k.Supply[id]; ok {
			t.Fatalf("project %s: landscapes must not get a supply pile", id)
		}
		// Fidelity lock-in: 17 projects carry a Wave-3 ongoing hook;
		// Citadel carries the Wave-6 WatchPlayEffect; Capitalism and
		// Fleet are engine-driven (PlayTreasures / RunGame) and carry
		// no card hook at all (see their registration comments).
		hasOngoing := card.TurnStartEffect != nil || card.EndOfBuyEffect != nil ||
			card.OnShuffleEffect != nil || card.WatchGainEffect != nil || card.WatchTrashEffect != nil
		switch id {
		case "capitalism", "fleet":
			if hasOngoing || card.WatchPlayEffect != nil {
				t.Fatalf("project %s: expected no ongoing card hook (engine-driven), got one", id)
			}
		case "citadel":
			if card.WatchPlayEffect == nil {
				t.Fatalf("project %s: expected WatchPlayEffect (Wave-6 replay), got none", id)
			}
			if hasOngoing {
				t.Fatalf("project %s: expected no Wave-3 ongoing hook alongside WatchPlayEffect", id)
			}
		default:
			if !hasOngoing {
				t.Fatalf("project %s: expected a Wave-3 ongoing hook, got none", id)
			}
		}
	}
}

func TestRenaissanceProjectBuyFair(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("fair")
	p.Priorities.BuyPriority = nil
	p.Priorities.ProjectBuyPriority = []CardCondition{{CardID: "fair", Condition: func(_ *Player, _ *Player, _ *Kingdom) bool { return true }}}
	p.Coins = 10
	p.Buys = 2
	if p.HasProject("fair") {
		t.Fatal("project must not be owned before buying")
	}
	p.PurchasePhase(o, k)
	// Fair costs $4 and is bought once per player via the landscape path:
	// -$4, -1 Buy, ownership recorded. The ongoing +1 Buy/turn is the
	// TurnStartEffect asserted in TestRenaissanceFairAndBarracksTurnStart
	// — no buy-time refund is faked here.
	if !p.HasProject("fair") || len(p.Projects) != 1 || p.Projects[0] != "fair" {
		t.Fatalf("expected Fair owned once, Projects=%v", p.Projects)
	}
	if p.Coins != 6 || p.Buys != 1 {
		t.Fatalf("expected Coins=6 Buys=1 after buying Fair, got Coins=%d Buys=%d", p.Coins, p.Buys)
	}
	p.PurchasePhase(o, k)
	if p.Coins != 6 || p.Buys != 1 || len(p.Projects) != 1 {
		t.Fatalf("repeat project buy changed state: Coins=%d Buys=%d Projects=%v", p.Coins, p.Buys, p.Projects)
	}
}

func TestRenaissanceCathedralTrashesAtTurnStart(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"cathedral"}
	p.Hand = map[string]int{"estate": 1, "copper": 2, "silver": 1}
	p.Cards["estate"] = 1
	p.Cards["copper"] = 2
	p.Cards["silver"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	// Through a real Turn: the owned project's TurnStartEffect fires
	// after DurationEffects and before the Action phase.
	p.Turn(o, k)
	// Wiki: at the start of your turn, (mandatory) trash a card from
	// hand — heuristic choice picks the Estate here.
	if k.Trash["estate"] != 1 || p.Cards["estate"] != 0 {
		t.Fatalf("expected Cathedral to trash Estate at turn start, trash=%d cards=%d", k.Trash["estate"], p.Cards["estate"])
	}
}

func TestRenaissanceFairAndBarracksTurnStart(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Buys = 1
	MustCard("fair").TurnStartEffect(p, o, k)
	// Wiki Fair: at the start of your turn, +1 Buy.
	if p.Buys != 2 {
		t.Fatalf("expected Fair +1 Buy at turn start, Buys=%d", p.Buys)
	}
	p2, o2, k2 := newTestPlayers()
	p2.Actions = 1
	MustCard("barracks").TurnStartEffect(p2, o2, k2)
	// Wiki Barracks: at the start of your turn, +1 Action.
	if p2.Actions != 2 {
		t.Fatalf("expected Barracks +1 Action at turn start, Actions=%d", p2.Actions)
	}
}

func TestRenaissanceAcademyVillagerOnActionGain(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"academy"}
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("gain Smithy failed")
	}
	// Wiki Academy: when you gain an Action card, +1 Villager.
	if p.Villagers != 1 {
		t.Fatalf("expected 1 Villager after gaining an Action, got %d", p.Villagers)
	}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("gain Copper failed")
	}
	if p.Villagers != 1 {
		t.Fatalf("expected no Villager for a non-Action gain, got %d", p.Villagers)
	}
	// Another player's gain does not pay the project owner.
	if !o.Gain(k, "smithy", 1) {
		t.Fatal("opponent gain Smithy failed")
	}
	if p.Villagers != 1 {
		t.Fatalf("expected opponent gain to not pay Academy owner, Villagers=%d", p.Villagers)
	}
}

func TestRenaissanceGuildhallCoffersOnTreasureGain(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Projects = []string{"guildhall"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("gain Silver failed")
	}
	// Wiki Guildhall: when you gain a Treasure, +1 Coffers.
	if p.Coffers != 1 {
		t.Fatalf("expected 1 Coffers after gaining a Treasure, got %d", p.Coffers)
	}
	if !p.Gain(k, "estate", 1) {
		t.Fatal("gain Estate failed")
	}
	if p.Coffers != 1 {
		t.Fatalf("expected no Coffers for a non-Treasure gain, got %d", p.Coffers)
	}
}

func TestRenaissanceSewersTrashesAnotherCardOnTrash(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Projects = []string{"sewers"}
	p.Hand = map[string]int{"copper": 3, "estate": 1, "silver": 1}
	p.Cards["copper"] = 3
	p.Cards["estate"] = 1
	p.Cards["silver"] = 1
	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("trash Copper failed")
	}
	// Wiki Sewers: when you trash a card other than with this, you may
	// trash a card from your hand. (It is a second trash, not a draw —
	// the heuristic trashes the Estate.) The Sewers-caused trash does
	// not re-trigger Sewers (hookDepth guard), so exactly two cards
	// are trashed.
	if k.Trash["copper"] != 1 || k.Trash["estate"] != 1 {
		t.Fatalf("expected Copper + Sewers-trashed Estate in trash, trash=%v", k.Trash)
	}
	if p.Hand["copper"] != 2 || p.Hand["estate"] != 0 || p.Hand["silver"] != 1 {
		t.Fatalf("expected hand copper=2 estate=0 silver=1, hand=%v", p.Hand)
	}
}

func TestRenaissanceCanalCostReductionViaTurnStart(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"canal"}
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "smithy", Condition: always}}
	p.Coins = 3
	p.Buys = 1
	MustCard("canal").TurnStartEffect(p, o, k)
	// Wiki Canal: during your turns, cards cost $1 less (not below $0).
	// Cleanup resets CostReduction each turn; TurnStart re-adds it.
	if p.CostReduction != 1 {
		t.Fatalf("expected Canal CostReduction=1 after TurnStart, got %d", p.CostReduction)
	}
	// Smithy costs $4 raw — unaffordable with $3 — but $3 with Canal,
	// and PurchasePhase subtracts CostReduction from the buy cost.
	p.PurchasePhase(o, k)
	if p.Cards["smithy"] != 1 || p.Coins != 0 {
		t.Fatalf("expected Smithy bought for $3 with Canal, cards=%d coins=%d", p.Cards["smithy"], p.Coins)
	}
}

func TestRenaissancePageantEndOfBuyCoffers(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"pageant"}
	p.Priorities = &PlayerPriorities{Name: "p"}
	p.Coins = 1
	p.Buys = 1
	p.PurchasePhase(o, k)
	// Wiki Pageant: at the end of your Buy phase, you may pay $1 for
	// +1 Coffers (heuristic: always pay). EndOfBuy fires inside
	// PurchasePhase on its normal exit path.
	if p.Coins != 0 || p.Coffers != 1 {
		t.Fatalf("expected Pageant to convert $1 to 1 Coffers, coins=%d coffers=%d", p.Coins, p.Coffers)
	}
	// With no unspent coin, nothing is paid.
	p2, o2, k2 := newTestPlayers()
	p2.Projects = []string{"pageant"}
	p2.Priorities = &PlayerPriorities{Name: "p2"}
	p2.Coins = 0
	p2.Buys = 1
	p2.PurchasePhase(o2, k2)
	if p2.Coins != 0 || p2.Coffers != 0 {
		t.Fatalf("expected Pageant to do nothing with $0, coins=%d coffers=%d", p2.Coins, p2.Coffers)
	}
}

func TestRenaissanceStarChartMovesHighestCostToTop(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Deck = []string{"copper", "estate", "province", "silver"}
	// Direct OnShuffleEffect call (opponent nil, as in shuffle()).
	MustCard("star_chart").OnShuffleEffect(p, nil, k)
	// Wiki Star Chart: when you shuffle, you may pick one card to go
	// on top — heuristic picks the highest-cost card (Province $8).
	if len(p.Deck) != 4 || p.Deck[0] != "province" {
		t.Fatalf("expected Province on top of a 4-card deck, deck=%v", p.Deck)
	}
	// Empty deck: no panic, no change.
	p2, _, _ := newTestPlayers()
	MustCard("star_chart").OnShuffleEffect(p2, nil, nil)
	if len(p2.Deck) != 0 {
		t.Fatalf("expected empty deck unchanged, deck=%v", p2.Deck)
	}
}

func TestRenaissancePriestWatchTrashBonus(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"priest": 1, "estate": 1, "copper": 2}
	p.Cards["priest"] = 1
	p.Cards["estate"] = 1
	p.Cards["copper"] = 2
	MustCard("priest").PlayAction(p, o, k)
	// +$2 and the mandatory trash (Estate); the bonus has NOT paid for
	// the mandatory trash (Priest not in play yet during PlayAction).
	if p.Coins != 2 || k.Trash["estate"] != 1 {
		t.Fatalf("expected +$2 and Estate trashed with no bonus yet, coins=%d trash=%v", p.Coins, k.Trash)
	}
	// Simulate PlayActionFromHand's move: Priest is now in play.
	p.Hand["priest"]--
	p.CardsInPlay = append(p.CardsInPlay, "priest")
	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("trash Copper failed")
	}
	// Wiki Priest: for the rest of this turn, when you trash a card,
	// +$2 — via the WatchTrashEffect (CardsInPlay watcher).
	if p.Coins != 4 {
		t.Fatalf("expected +$2 Priest bonus on later trash, coins=%d", p.Coins)
	}
	// A Priest merely in hand (not played) pays nothing.
	p2, _, k2 := newTestPlayers()
	p2.Hand = map[string]int{"priest": 1, "copper": 1}
	p2.Cards["priest"] = 1
	p2.Cards["copper"] = 1
	if !p2.TrashCardFromHand(k2, "copper", 1) {
		t.Fatal("trash Copper (hand Priest) failed")
	}
	if p2.Coins != 0 {
		t.Fatalf("expected no bonus for an unplayed Priest in hand, coins=%d", p2.Coins)
	}
}

func TestRenaissanceInnovationPlaysFirstActionGainedFree(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Projects = []string{"innovation"}
	p.Actions = 0 // Buy-phase-like: the free play must not need an Action
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("gain Smithy failed")
	}
	// Wiki Innovation: the first time you gain an Action card in each
	// of your turns, you may set it aside; if you do, play it. The
	// gained Smithy (in the discard pile from Gain) is set aside and
	// played for free: +3 Cards, ends in play, no Action spent.
	if p.Hand["copper"] != 3 {
		t.Fatalf("expected Innovation to play Smithy (+3 Cards), hand=%v", p.Hand)
	}
	inPlay := 0
	for _, id := range p.CardsInPlay {
		if id == "smithy" {
			inPlay++
		}
	}
	if inPlay != 1 || p.Actions != 0 {
		t.Fatalf("expected Smithy in play once, Actions unchanged; inPlay=%v actions=%d", p.CardsInPlay, p.Actions)
	}
	for _, id := range p.Discard {
		if id == "smithy" {
			t.Fatalf("expected gained Smithy moved out of discard, discard=%v", p.Discard)
		}
	}
	// A second Action gain this turn does not trigger Innovation again.
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("second gain Smithy failed")
	}
	inPlay = 0
	for _, id := range p.CardsInPlay {
		if id == "smithy" {
			inPlay++
		}
	}
	if inPlay != 1 || p.Cards["smithy"] != 2 {
		t.Fatalf("expected second Smithy gained unplayed, inPlay=%v cards=%d", p.CardsInPlay, p.Cards["smithy"])
	}
	// Reserve wrap lane (docs/common-mechanics.md §3/§5): Innovation's
	// free play in renaissancePlayGainedCardFree is PlayCardFromHandFree
	// plus the explicit CallReserve("after_action") wrap, preserving
	// the deleted helper's reserve firing — a Coin of the Realm on the
	// Tavern mat is called (+2 Actions, leaves the mat) even though
	// the play itself spent and needed no Action.
	p2, _, k2 := newTestPlayers()
	p2.Projects = []string{"innovation"}
	p2.Actions = 0 // Buy-phase-like, as above
	p2.TavernMat = []string{"coin_of_the_realm"}
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	if !p2.Gain(k2, "smithy", 1) {
		t.Fatal("gain Smithy for reserve-wrap case failed")
	}
	inPlay = 0
	for _, id := range p2.CardsInPlay {
		if id == "smithy" {
			inPlay++
		}
	}
	if p2.Hand["copper"] != 3 || inPlay != 1 || p2.Actions != 2 || len(p2.TavernMat) != 0 {
		t.Fatalf("expected Innovation reserve wrap to call Coin of the Realm (+2 Actions, mat empty), hand=%v inPlay=%v actions=%d tavernMat=%v", p2.Hand, p2.CardsInPlay, p2.Actions, p2.TavernMat)
	}
}

func TestRenaissanceRoadNetworkDrawsOnOpponentVictoryGain(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Projects = []string{"road_network"}
	o.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "duchy", Condition: always}}
	p.Coins = 5
	p.Buys = 1
	p.PurchasePhase(o, k)
	// Wiki Road Network: when another player gains a Victory card,
	// +1 Card (for the Road Network owner). The buy path knows both
	// players, so the opponent's project watcher fires.
	if p.Cards["duchy"] != 1 {
		t.Fatalf("expected Duchy bought, cards=%d", p.Cards["duchy"])
	}
	if o.Hand["copper"] != 1 {
		t.Fatalf("expected Road Network owner to draw 1, hand=%v", o.Hand)
	}
	// The owner's own Victory gain does not pay Road Network.
	q, _, k2 := newTestPlayers()
	q.Projects = []string{"road_network"}
	q.Deck = []string{"copper", "copper", "copper"}
	if !q.Gain(k2, "duchy", 1) {
		t.Fatal("gain Duchy failed")
	}
	if totalInHand(q) != 0 {
		t.Fatalf("expected no draw on own Victory gain, hand=%v", q.Hand)
	}
}

func TestRenaissanceExplorationEndOfBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"exploration"}
	MustCard("exploration").EndOfBuyEffect(p, o, k)
	// Wiki Exploration: at the end of your Buy phase, if you didn't
	// gain any cards during it, +1 Coffers and +1 Villager. (No buys
	// recorded in BoughtThisTurn, which EndOfBuy still sees intact.)
	if p.Coffers != 1 || p.Villagers != 1 {
		t.Fatalf("expected +1 Coffers/+1 Villager with no buys, coffers=%d villagers=%d", p.Coffers, p.Villagers)
	}
	p2, o2, k2 := newTestPlayers()
	p2.BoughtThisTurn = []string{"silver"}
	MustCard("exploration").EndOfBuyEffect(p2, o2, k2)
	if p2.Coffers != 0 || p2.Villagers != 0 {
		t.Fatalf("expected no Exploration tokens after buying, coffers=%d villagers=%d", p2.Coffers, p2.Villagers)
	}
}

func TestRenaissanceSinisterPlotAccumulatesThenDraws(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"sinister_plot"}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	countMarkers := func() int {
		n := 0
		for _, id := range p.SetAside {
			if id == "sinister_plot_token" {
				n++
			}
		}
		return n
	}
	effect := MustCard("sinister_plot").TurnStartEffect
	effect(p, o, k)
	effect(p, o, k)
	// Wiki Sinister Plot: add a token here, or remove your tokens for
	// +1 Card each. Heuristic: accumulate to 3 tokens (stored as
	// SetAside markers), drawing nothing meanwhile.
	if countMarkers() != 2 || totalInHand(p) != 0 {
		t.Fatalf("expected 2 tokens and no draw yet, markers=%d hand=%v setAside=%v", countMarkers(), p.Hand, p.SetAside)
	}
	effect(p, o, k) // 2 < 3: add third token
	effect(p, o, k) // 3 >= threshold: remove all, draw 3
	if countMarkers() != 0 || p.Hand["copper"] != 3 {
		t.Fatalf("expected tokens spent for +3 Cards, markers=%d hand=%v setAside=%v", countMarkers(), p.Hand, p.SetAside)
	}
}

func TestRenaissancePiazzaRevealsAndPlaysTopActionFree(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Projects = []string{"piazza"}
	p.Actions = 1
	p.Deck = []string{"smithy", "copper", "copper", "copper", "copper"}
	MustCard("piazza").TurnStartEffect(p, o, k)
	// Wiki Piazza: reveal the top card; if it's an Action, play it.
	// The play is free: Smithy draws 3 and no Action is spent
	// (canonical PlayCardFromHandFree; the old helper spent then
	// refunded one via PlayActionFromHand — same net count).
	if p.Hand["copper"] != 3 || len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "smithy" || p.Actions != 1 {
		t.Fatalf("expected free Smithy play (+3 Cards, no Action spent), hand=%v inPlay=%v actions=%d", p.Hand, p.CardsInPlay, p.Actions)
	}
	// Reserve wrap lane (docs/common-mechanics.md §3/§5): Piazza's
	// explicit CallReserve("after_action") after PlayCardFromHandFree
	// preserves the deleted renaissancePlayFromHandFree reserve
	// firing — a Coin of the Realm on the Tavern mat is called
	// (+2 Actions, leaves the mat) exactly once.
	pr, orr, kr := newTestPlayers()
	pr.Actions = 1
	pr.TavernMat = []string{"coin_of_the_realm"}
	pr.Deck = []string{"smithy", "copper", "copper", "copper", "copper"}
	MustCard("piazza").TurnStartEffect(pr, orr, kr)
	if pr.Hand["copper"] != 3 || len(pr.CardsInPlay) != 1 || pr.CardsInPlay[0] != "smithy" || pr.Actions != 3 || len(pr.TavernMat) != 0 {
		t.Fatalf("expected reserve wrap to call Coin of the Realm once (+2 Actions, mat empty), hand=%v inPlay=%v actions=%d tavernMat=%v", pr.Hand, pr.CardsInPlay, pr.Actions, pr.TavernMat)
	}
	// Move-first ordering lane (APPROVED DEVIATION, §3/§5): canonical
	// PlayCardFromHandFree appends to CardsInPlay BEFORE the effect,
	// so Conspirator counts itself. With one Action already in play
	// the old effect-before-move order saw 1 Action (no rider); the
	// canonical order sees 2 and the rider pays (+$2, draw 1, +1 Action).
	pc, oc, kc := newTestPlayers()
	pc.Actions = 1
	pc.CardsInPlay = []string{"smithy"}
	pc.Deck = []string{"conspirator", "copper", "copper"}
	MustCard("piazza").TurnStartEffect(pc, oc, kc)
	if pc.Coins != 2 || pc.Hand["copper"] != 1 || pc.Actions != 2 || len(pc.CardsInPlay) != 2 || pc.CardsInPlay[1] != "conspirator" {
		t.Fatalf("expected move-first Conspirator rider (+$2, draw, +1 Action), coins=%d hand=%v actions=%d inPlay=%v", pc.Coins, pc.Hand, pc.Actions, pc.CardsInPlay)
	}
	// A non-Action top card returns to the top, unplayed.
	p2, o2, k2 := newTestPlayers()
	p2.Actions = 1
	p2.Deck = []string{"copper", "silver"}
	MustCard("piazza").TurnStartEffect(p2, o2, k2)
	if len(p2.Deck) != 2 || p2.Deck[0] != "copper" || totalInHand(p2) != 0 {
		t.Fatalf("expected Copper left on top unplayed, deck=%v hand=%v", p2.Deck, p2.Hand)
	}
}

func TestRenaissanceSilosCityGateCropRotationTurnStart(t *testing.T) {
	// Silos: discard any number of Coppers, draw that many (heuristic:
	// all Coppers, discarded before drawing).
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 2, "estate": 1}
	p.Cards["copper"] = 2
	p.Cards["estate"] = 1
	p.Deck = []string{"silver", "silver", "copper"}
	MustCard("silos").TurnStartEffect(p, o, k)
	coppersInDiscard := 0
	for _, id := range p.Discard {
		if id == "copper" {
			coppersInDiscard++
		}
	}
	if p.Hand["copper"] != 0 || p.Hand["silver"] != 2 || p.Hand["estate"] != 1 || coppersInDiscard != 2 {
		t.Fatalf("expected 2 Coppers discarded for 2 draws, hand=%v discard=%v", p.Hand, p.Discard)
	}
	// City Gate: +1 Card, then put a card from your hand onto your
	// deck (heuristic: the weakest card, here the Estate).
	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"silver": 1, "estate": 1}
	p2.Cards["silver"] = 1
	p2.Cards["estate"] = 1
	p2.Deck = []string{"copper", "gold"}
	MustCard("city_gate").TurnStartEffect(p2, o2, k2)
	if len(p2.Deck) != 2 || p2.Deck[0] != "estate" || p2.Hand["silver"] != 1 || p2.Hand["copper"] != 1 || p2.Hand["estate"] != 0 {
		t.Fatalf("expected drawn Copper kept and Estate topdecked, deck=%v hand=%v", p2.Deck, p2.Hand)
	}
	// Crop Rotation: discard a Victory card for +2 Cards (heuristic:
	// the lowest-cost Victory, here the Estate, not the Duchy).
	p3, o3, k3 := newTestPlayers()
	p3.Hand = map[string]int{"estate": 1, "duchy": 1, "copper": 1}
	p3.Cards["estate"] = 1
	p3.Cards["duchy"] = 1
	p3.Cards["copper"] = 1
	p3.Deck = []string{"copper", "copper", "copper", "copper"}
	MustCard("crop_rotation").TurnStartEffect(p3, o3, k3)
	if p3.Hand["estate"] != 0 || p3.Hand["duchy"] != 1 || p3.Hand["copper"] != 3 {
		t.Fatalf("expected Estate discarded for +2 Cards, hand=%v", p3.Hand)
	}
}

// Wave-5B choice-policy tests (choices.go): each override below must
// change exactly one decision, while the pre-Wave-5 tests above pin
// the defaults (no May/Mode entries) bit-for-bit.

func TestRenaissanceTreasurerChoicePolicyModeOverride(t *testing.T) {
	// Mode "trash_treasure" forces the trash-a-Treasure branch even
	// though the default heuristic would gain the Gold from the trash.
	p, o, k := newTestPlayers()
	k.Trash["gold"] = 1
	p.Hand["silver"] = 1
	p.Cards["silver"] = 1
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "treasurer", Condition: always()}, Mode: "trash_treasure"},
	}
	MustCard("treasurer").PlayAction(p, o, k)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins, got %d", p.Coins)
	}
	if p.Hand["silver"] != 0 || p.Cards["silver"] != 0 || k.Trash["silver"] != 1 {
		t.Fatalf("expected Silver trashed from hand under trash_treasure override, hand=%v cards=%v trash=%v", p.Hand, p.Cards, k.Trash)
	}
	if p.Hand["gold"] != 0 || k.Trash["gold"] != 1 {
		t.Fatalf("expected Gold to stay in trash under trash_treasure override, hand=%v trash=%v", p.Hand, k.Trash)
	}

	// Mode "key" is the third printed option: a no-op here (Artifacts
	// are not implemented), so neither Treasure moves.
	p2, o2, k2 := newTestPlayers()
	k2.Trash["gold"] = 1
	p2.Hand["silver"] = 1
	p2.Cards["silver"] = 1
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "treasurer", Condition: always()}, Mode: "key"},
	}
	MustCard("treasurer").PlayAction(p2, o2, k2)
	if p2.Coins != 3 || p2.Hand["silver"] != 1 || p2.Hand["gold"] != 0 || k2.Trash["gold"] != 1 || k2.Trash["silver"] != 0 {
		t.Fatalf("expected key mode to move nothing but +$3, coins=%d hand=%v trash=%v", p2.Coins, p2.Hand, k2.Trash)
	}
}

func TestRenaissanceBorderGuardChoicePolicyKeepOverrideByID(t *testing.T) {
	// Revealed: Estate (top) then Smithy. The heuristic keeps the
	// Smithy (Action first); a ModePriority entry naming "estate"
	// (mode as card ID) keeps the Estate instead.
	p, o, k := newTestPlayers()
	p.Actions = 1
	p.Deck = []string{"estate", "smithy"}
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "border_guard", Condition: always()}, Mode: "estate"},
	}
	MustCard("border_guard").PlayAction(p, o, k)
	if p.Actions != 2 {
		t.Fatalf("expected +1 Action, Actions=%d", p.Actions)
	}
	if p.Hand["estate"] != 1 || p.Hand["smithy"] != 0 {
		t.Fatalf("expected Estate kept under ID-mode override, hand=%v", p.Hand)
	}
	if len(p.Discard) != 1 || p.Discard[0] != "smithy" {
		t.Fatalf("expected Smithy discarded under ID-mode override, discard=%v", p.Discard)
	}

	// An ID that is not one of the revealed cards falls back to the
	// heuristic pick (Smithy kept, Estate discarded).
	p2, o2, k2 := newTestPlayers()
	p2.Deck = []string{"estate", "smithy"}
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "border_guard", Condition: always()}, Mode: "province"},
	}
	MustCard("border_guard").PlayAction(p2, o2, k2)
	if p2.Hand["smithy"] != 1 || p2.Hand["estate"] != 0 {
		t.Fatalf("expected heuristic Smithy kept for non-revealed mode ID, hand=%v", p2.Hand)
	}
	if len(p2.Discard) != 1 || p2.Discard[0] != "estate" {
		t.Fatalf("expected Estate discarded for non-revealed mode ID, discard=%v", p2.Discard)
	}
}

func TestRenaissancePageantChoicePolicyMayDeny(t *testing.T) {
	// MayPriority deny: Pageant does not pay the $1 even with Coins
	// available (the always-pay default is pinned by
	// TestRenaissancePageantEndOfBuyCoffers).
	p, o, k := newTestPlayers()
	p.Projects = []string{"pageant"}
	p.Coins = 1
	p.Priorities.MayPriority = []CardCondition{
		{CardID: "pageant", Condition: neverCond()},
	}
	MustCard("pageant").EndOfBuyEffect(p, o, k)
	if p.Coins != 1 || p.Coffers != 0 {
		t.Fatalf("expected denied Pageant to keep $1 and gain no Coffers, coins=%d coffers=%d", p.Coins, p.Coffers)
	}
}

func TestRenaissanceSewersChoicePolicyMayDeny(t *testing.T) {
	// MayPriority deny: the triggering trash still happens, but
	// Sewers' second trash does not (the always-take default is
	// pinned by TestRenaissanceSewersTrashesAnotherCardOnTrash).
	p, _, k := newTestPlayers()
	p.Projects = []string{"sewers"}
	p.Hand = map[string]int{"copper": 3, "estate": 1, "silver": 1}
	p.Cards["copper"] = 3
	p.Cards["estate"] = 1
	p.Cards["silver"] = 1
	p.Priorities.MayPriority = []CardCondition{
		{CardID: "sewers", Condition: neverCond()},
	}
	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("trash Copper failed")
	}
	if k.Trash["copper"] != 1 || k.Trash["estate"] != 0 || len(k.Trash) != 1 {
		t.Fatalf("expected only the triggering Copper trashed under Sewers deny, trash=%v", k.Trash)
	}
	if p.Hand["copper"] != 2 || p.Hand["estate"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected hand copper=2 estate=1 silver=1 under Sewers deny, hand=%v", p.Hand)
	}
}

func TestRenaissanceImproveChoicePolicyMayDeny(t *testing.T) {
	// MayPriority deny: Improve's Clean-up trash/gain does not happen
	// (the always-take default is pinned by
	// TestRenaissanceImproveCleanupTrashesActionAndGainsExact).
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"smithy", "improve"}
	p.Cards["smithy"] = 1
	p.Cards["improve"] = 1
	p.Priorities.MayPriority = []CardCondition{
		{CardID: "improve", Condition: neverCond()},
	}
	MustCard("improve").PlayAction(p, o, k)
	MustCard("improve").CleanupEffect(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("expected +$2 on play, got %d", p.Coins)
	}
	if k.Trash["smithy"] != 0 || p.Cards["smithy"] != 1 {
		t.Fatalf("expected Smithy kept under Improve deny, trash=%d cards=%d", k.Trash["smithy"], p.Cards["smithy"])
	}
	if len(p.CardsInPlay) != 2 || p.CardsInPlay[0] != "smithy" || p.CardsInPlay[1] != "improve" {
		t.Fatalf("expected both cards still in play under Improve deny, inPlay=%v", p.CardsInPlay)
	}
	if len(p.GainedThisTurn) != 0 {
		t.Fatalf("expected no gain under Improve deny, gained=%v", p.GainedThisTurn)
	}
}

// Wave-6 plug-in tests (Phase 6B): Citadel WatchPlay replay,
// Capitalism HasCoinInText flags + PlayTreasures sample, and the
// Fleet registration (engine RunGame flow is tested by the
// coordinator's fleetExtraTurns tests; here we assert the
// registration and that a full RunGame completes).

func TestRenaissanceCitadelReplaysFirstActionOnly(t *testing.T) {
	card := MustCard("citadel")
	if card.Cost != 8 || !card.HasType(CardTypeProject) {
		t.Fatalf("expected Citadel $8 Project, got cost=%d types=%v", card.Cost, card.Types)
	}
	if card.WatchPlayEffect == nil {
		t.Fatal("expected Citadel to register WatchPlayEffect")
	}
	// First Action (Smithy) is replayed once by the direct PlayAction
	// re-invocation: +3 Cards twice while spending only the one
	// Action for the hand play (Smithy itself grants no Action).
	// A second, different Action (Village) is not replayed.
	p, o, k := newTestPlayers()
	p.Projects = []string{"citadel"}
	p.Hand["smithy"] = 1
	p.Hand["village"] = 1
	p.Cards["smithy"] = 1
	p.Cards["village"] = 1
	p.Actions = 2
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("play first Smithy failed")
	}
	// Wiki Citadel: first Action played again afterwards.
	if p.Hand["copper"] != 6 || p.Actions != 1 || len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "smithy" {
		t.Fatalf("expected Smithy replayed once (+3 Cards twice, one Action spent), hand=%v actions=%d inPlay=%v", p.Hand, p.Actions, p.CardsInPlay)
	}
	if p.FirstActionPlayedID != "smithy" {
		t.Fatalf("expected FirstActionPlayedID=smithy, got %q", p.FirstActionPlayedID)
	}
	if !p.PlayActionFromHand("village", o, k) {
		t.Fatal("play Village failed")
	}
	// Second Action: no replay (Village's +1 Card/+2 Actions apply
	// exactly once, net of the one Action spent playing it).
	if p.Hand["copper"] != 7 || p.Actions != 2 || len(p.CardsInPlay) != 2 || p.CardsInPlay[1] != "village" {
		t.Fatalf("expected Village not replayed, hand=%v actions=%d inPlay=%v", p.Hand, p.Actions, p.CardsInPlay)
	}

	// A second play of the SAME card as the first Action must not
	// replay again (FirstActionPlayedID is an ID; the in-play
	// occurrence guard distinguishes the plays).
	p2, o2, k2 := newTestPlayers()
	p2.Projects = []string{"citadel"}
	p2.Hand["smithy"] = 2
	p2.Cards["smithy"] = 2
	p2.Actions = 2
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	if !p2.PlayActionFromHand("smithy", o2, k2) {
		t.Fatal("play first Smithy (same-ID case) failed")
	}
	if p2.Hand["copper"] != 6 {
		t.Fatalf("expected first Smithy replayed (+6 Cards total), hand=%v", p2.Hand)
	}
	if !p2.PlayActionFromHand("smithy", o2, k2) {
		t.Fatal("play second Smithy (same-ID case) failed")
	}
	// Second Smithy draws only its own +3 Cards (6 + 3 = 9).
	if p2.Hand["copper"] != 9 || len(p2.CardsInPlay) != 2 {
		t.Fatalf("expected second Smithy not replayed, hand=%v inPlay=%v", p2.Hand, p2.CardsInPlay)
	}

	// Only the Citadel owner's own first Action replays: an opponent
	// owning Citadel does not replay (or draw from) the actor's play.
	p3, o3, k3 := newTestPlayers()
	o3.Projects = []string{"citadel"}
	p3.Hand["smithy"] = 1
	p3.Cards["smithy"] = 1
	p3.Actions = 1
	p3.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	o3.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	if !p3.PlayActionFromHand("smithy", o3, k3) {
		t.Fatal("play Smithy against opponent Citadel failed")
	}
	if p3.Hand["copper"] != 3 || totalInHand(o3) != 0 {
		t.Fatalf("expected no replay from opponent Citadel, actor hand=%v opponent hand=%v", p3.Hand, o3.Hand)
	}
}

func TestRenaissanceCapitalismHasCoinInTextFlagsAndPlayTreasures(t *testing.T) {
	// HasCoinInText is set exactly on the Renaissance Actions whose
	// local wiki module text contains a +$ amount (verified per
	// card in .wiki-cache/modules/Module_<Card>.txt):
	// cargo_ship +$2, flag_bearer +$2, improve +$2, patron +$2,
	// priest +$2, treasurer +$3. All Treasures (ducat, spices,
	// scepter) and every other Action (incl. inventor: bare amounts
	// only) must be false.
	positive := map[string]bool{
		"cargo_ship": true, "flag_bearer": true, "improve": true,
		"patron": true, "priest": true, "treasurer": true,
	}
	all := []string{
		"acting_troupe", "border_guard", "cargo_ship", "ducat",
		"experiment", "flag_bearer", "hideout", "improve", "inventor",
		"lackeys", "mountain_village", "old_witch", "patron", "priest",
		"recruiter", "research", "scholar", "sculptor", "seer",
		"silk_merchant", "spices", "swashbuckler", "treasurer",
		"villain", "scepter",
	}
	if len(all) != 25 {
		t.Fatalf("test table must list all 25 Renaissance Kingdom cards, got %d", len(all))
	}
	for _, id := range all {
		if got := MustCard(id).HasCoinInText; got != positive[id] {
			t.Fatalf("card %s: HasCoinInText=%v, want %v", id, got, positive[id])
		}
	}

	// Project owned: a HasCoinInText Action in hand plays as a
	// Treasure in PlayTreasures (Flag Bearer: +$2 from its normal
	// play effect), at no Action cost, without recording a first
	// Action played.
	p, o, k := newTestPlayers()
	p.Projects = []string{"capitalism"}
	p.Hand["flag_bearer"] = 1
	p.Cards["flag_bearer"] = 1
	p.Actions = 1
	p.PlayTreasures(o, k)
	if p.Coins != 2 || p.Hand["flag_bearer"] != 0 || len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "flag_bearer" {
		t.Fatalf("expected Flag Bearer played as Treasure (+$2), coins=%d hand=%v inPlay=%v", p.Coins, p.Hand, p.CardsInPlay)
	}
	if p.Actions != 1 || p.FirstActionPlayedID != "" {
		t.Fatalf("expected Capitalism play to spend no Action and set no first Action, actions=%d first=%q", p.Actions, p.FirstActionPlayedID)
	}

	// Without the project, the same Action stays in hand.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["flag_bearer"] = 1
	p2.Cards["flag_bearer"] = 1
	p2.PlayTreasures(o2, k2)
	if p2.Coins != 0 || p2.Hand["flag_bearer"] != 1 || len(p2.CardsInPlay) != 0 {
		t.Fatalf("expected no Capitalism play without the project, coins=%d hand=%v inPlay=%v", p2.Coins, p2.Hand, p2.CardsInPlay)
	}
}

func TestRenaissanceFleetRegistrationAndRunGameSmoke(t *testing.T) {
	card := MustCard("fleet")
	if card.Cost != 5 || !card.HasType(CardTypeProject) {
		t.Fatalf("expected Fleet $5 Project, got cost=%d types=%v", card.Cost, card.Types)
	}
	if card.ProjectEffect != nil {
		t.Fatalf("expected Fleet nil ProjectEffect, got non-nil")
	}
	// Fleet's extra round is engine RunGame flow via
	// fleetExtraTurns/HasProject("fleet") (coordinator-tested);
	// here we only assert a full game still completes with the
	// registration in place.
	if _, err := RunGame(42, true, testPriorities(), testPriorities()); err != nil {
		t.Fatalf("expected RunGame to complete (Fleet smoke), got error: %v", err)
	}
}
