package core

import (
	"math/rand"
	"testing"
)

func setupHasPile(k *Kingdom, id string) bool {
	_, ok := k.Supply[id]
	return ok
}

func TestSetupClassificationHelpers(t *testing.T) {
	for _, id := range []string{"copper", "silver", "gold", "platinum", "estate", "duchy", "province", "colony", "curse"} {
		if !IsBasicSupplyCard(id) {
			t.Errorf("expected %q to be basic", id)
		}
	}
	for _, id := range []string{"potion", "cellar", "spoils", "horse", ""} {
		if IsBasicSupplyCard(id) {
			t.Errorf("expected %q not to be basic", id)
		}
	}

	// Representative non-supply IDs across every category.
	for _, id := range []string{
		"spoils", "madman", "mercenary", "horse",
		"abandoned_mine", "ruined_library", "ruined_market", "ruined_village", "survivors",
		"hovel", "necropolis", "overgrown_estate",
		"treasure_hunter", "warrior", "hero", "champion", "soldier", "fugitive", "disciple", "teacher",
		"imp", "ghost", "wish", "will_o_wisp", "zombie_apprentice", "zombie_mason", "zombie_spy", "bat", "werewolf",
		"cursed_gold", "goat", "haunted_mirror", "lucky_coin", "magic_lamp", "pasture", "pouch",
		"amphora", "doubloons", "endless_chalice", "figurehead", "hammer", "insignia", "jewels", "orb",
		"prize_goat", "puzzle_box", "sextant", "shield", "spell_scroll", "staff", "sword",
	} {
		if !NonSupplyPileIDs[id] {
			t.Errorf("expected %q in NonSupplyPileIDs", id)
		}
		if !IsCard(id) {
			t.Errorf("expected %q to be registered", id)
		}
	}
	if NonSupplyPileIDs["potion"] {
		t.Error("potion must not be in NonSupplyPileIDs (it is a required-extra pile)")
	}

	if !IsKnightCard("sir_destry") || !IsKnightCard("dame_anna") {
		t.Error("expected knight IDs to be recognised as knights")
	}
	if IsKnightCard("cellar") || IsKnightCard("not_a_card_xyz") {
		t.Error("expected non-knight/unknown IDs not to be knights")
	}
	if len(KnightPileIDs) != 10 {
		t.Fatalf("expected 10 KnightPileIDs, got %d", len(KnightPileIDs))
	}

	pool := KingdomPileIDs()
	seen := map[string]bool{}
	knightsInPool := 0
	for _, id := range pool {
		if seen[id] {
			t.Errorf("duplicate %q in KingdomPileIDs", id)
		}
		seen[id] = true
		if IsBasicSupplyCard(id) {
			t.Errorf("basic %q in KingdomPileIDs", id)
		}
		if NonSupplyPileIDs[id] {
			t.Errorf("non-supply %q in KingdomPileIDs", id)
		}
		if id == "potion" {
			t.Error("potion must not be a selectable Kingdom slot")
		}
		if IsKnightCard(id) {
			knightsInPool++
			if id != KnightsPileRepresentativeID {
				t.Errorf("expected only the Knights representative in pool, found %q", id)
			}
		}
	}
	if knightsInPool != 1 {
		t.Fatalf("expected exactly 1 collapsed Knights slot in pool, got %d", knightsInPool)
	}
	for _, id := range []string{"cellar", "witch", "cavalry"} {
		if !seen[id] {
			t.Errorf("expected selectable %q in KingdomPileIDs", id)
		}
	}
	// Sorted output.
	for i := 1; i < len(pool); i++ {
		if pool[i-1] > pool[i] {
			t.Fatalf("KingdomPileIDs not sorted at %d: %q > %q", i, pool[i-1], pool[i])
		}
	}
}

func TestRestrictToKingdomRemovesUnselectedAndKeepsBasics(t *testing.T) {
	k := NewKingdom(2)
	if !setupHasPile(k, "witch") || !setupHasPile(k, "cellar") {
		t.Fatal("precondition: NewKingdom auto-supply should contain witch and cellar")
	}
	k.RestrictToKingdom([]string{"witch"}, nil)

	if setupHasPile(k, "cellar") {
		t.Error("unselected kingdom pile cellar should be removed")
	}
	if !setupHasPile(k, "witch") {
		t.Error("selected pile witch should be kept")
	}
	for _, id := range []string{"copper", "silver", "gold", "platinum", "estate", "duchy", "province", "colony", "curse"} {
		if !setupHasPile(k, id) {
			t.Errorf("basic pile %q should be kept", id)
		}
	}
	// No required extras triggered by witch alone.
	for _, id := range []string{"potion", "spoils", "madman", "mercenary", "horse"} {
		if setupHasPile(k, id) {
			t.Errorf("extra pile %q should be removed without its trigger", id)
		}
	}
}

func TestRestrictToKingdomPotionOnlyWithPotionCard(t *testing.T) {
	// apothecary has PotionCost 1 (cards_alchemy.go).
	if MustCard("apothecary").PotionCost <= 0 {
		t.Fatal("precondition: apothecary should cost a potion")
	}
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"apothecary"}, nil)
	if !setupHasPile(k, "potion") {
		t.Error("potion pile should be kept when a potion-cost card is selected")
	}

	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"witch"}, nil)
	if setupHasPile(k2, "potion") {
		t.Error("potion pile should be removed when no potion-cost card is selected")
	}
}

func TestRestrictToKingdomSpoilsRuinsOnlyWithLooter(t *testing.T) {
	// marauder is a Looter (cards_darkages.go).
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"marauder"}, nil)
	for _, id := range []string{"spoils", "abandoned_mine", "ruined_library", "ruined_market", "ruined_village", "survivors"} {
		if !setupHasPile(k, id) {
			t.Errorf("looter selection should keep %q", id)
		}
	}

	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"witch"}, nil)
	for _, id := range []string{"spoils", "abandoned_mine", "survivors"} {
		if setupHasPile(k2, id) {
			t.Errorf("without a looter, %q should be removed", id)
		}
	}
}

func TestRestrictToKingdomAllKnightsWithOneKnight(t *testing.T) {
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"sir_destry"}, nil)
	for _, id := range KnightPileIDs {
		if !setupHasPile(k, id) {
			t.Errorf("selecting one knight should keep all knight piles, missing %q", id)
		}
	}
	if setupHasPile(k, "witch") {
		t.Error("unrelated pile witch should be removed")
	}

	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"witch"}, nil)
	if setupHasPile(k2, "sir_destry") {
		t.Error("without a knight selection, knight piles should be removed")
	}
}

func TestRestrictToKingdomTravellerStagesWithPage(t *testing.T) {
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"page"}, nil)
	if !setupHasPile(k, "page") {
		t.Fatal("page should be kept")
	}
	for _, id := range TravellerStageIDs {
		if !setupHasPile(k, id) {
			t.Errorf("selecting page should keep traveller stage %q", id)
		}
	}

	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"peasant"}, nil)
	for _, id := range TravellerStageIDs {
		if !setupHasPile(k2, id) {
			t.Errorf("selecting peasant should keep traveller stage %q", id)
		}
	}

	k3 := NewKingdom(2)
	k3.RestrictToKingdom([]string{"witch"}, nil)
	if setupHasPile(k3, "champion") {
		t.Error("without page/peasant, traveller stages should be removed")
	}
}

func TestRestrictToKingdomHermitUrchinAndHorseGainers(t *testing.T) {
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"hermit", "urchin", "cavalry"}, nil)
	if !setupHasPile(k, "madman") {
		t.Error("hermit should keep madman")
	}
	if !setupHasPile(k, "mercenary") {
		t.Error("urchin should keep mercenary")
	}
	if !setupHasPile(k, "horse") {
		t.Error("cavalry (horse gainer) should keep horse")
	}

	// camel_train exiles supply cards; it does not gain horses.
	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"camel_train"}, nil)
	if setupHasPile(k2, "horse") {
		t.Error("camel_train should not keep the horse pile")
	}
	if HorseGainerIDs["camel_train"] {
		t.Error("camel_train must not be in HorseGainerIDs")
	}
	for _, id := range []string{"cavalry", "groom", "paddock", "scrap", "sleigh", "supplies", "hostelry", "livery"} {
		if !HorseGainerIDs[id] {
			t.Errorf("expected %q in HorseGainerIDs", id)
		}
	}
}

func TestRestrictToKingdomKeepsExtras(t *testing.T) {
	k := NewKingdom(2)
	// Heirloom + shelters are not selectable slots; passing them as
	// extras keeps their piles for InitializeVariant.
	k.RestrictToKingdom([]string{"witch"}, []string{"goat", "hovel", "necropolis"})
	for _, id := range []string{"goat", "hovel", "necropolis", "witch"} {
		if !setupHasPile(k, id) {
			t.Errorf("extras/selected pile %q should be kept", id)
		}
	}
	// Other heirlooms/shelters not passed are removed.
	if setupHasPile(k, "pouch") || setupHasPile(k, "overgrown_estate") {
		t.Error("heirloom/shelters not in extras should be removed")
	}
}

func TestRandomKingdomSelectionSizeDupFreeDeterministic(t *testing.T) {
	pool := KingdomPileIDs()
	sel := RandomKingdomSelection(rand.New(rand.NewSource(42)), pool, 10)
	if len(sel) != 10 {
		t.Fatalf("expected 10 selected, got %d", len(sel))
	}
	seen := map[string]bool{}
	for _, id := range sel {
		if seen[id] {
			t.Errorf("duplicate %q in selection", id)
		}
		seen[id] = true
		if IsKnightCard(id) && id != KnightsPileRepresentativeID {
			t.Errorf("selection should contain at most the Knights representative, found %q", id)
		}
	}

	// Same seed => same selection (exact order).
	sel2 := RandomKingdomSelection(rand.New(rand.NewSource(42)), pool, 10)
	if len(sel2) != len(sel) {
		t.Fatalf("same-seed selections differ in length: %d vs %d", len(sel), len(sel2))
	}
	for i := range sel {
		if sel[i] != sel2[i] {
			t.Fatalf("same-seed selection differs at %d: %q vs %q", i, sel[i], sel2[i])
		}
	}

	// n capped at pool size; n<=0 defaults to 10.
	small := RandomKingdomSelection(rand.New(rand.NewSource(1)), []string{"witch", "cellar"}, 99)
	if len(small) != 2 {
		t.Fatalf("expected selection capped at pool size 2, got %d", len(small))
	}
	def := RandomKingdomSelection(rand.New(rand.NewSource(1)), nil, 0)
	if len(def) != 10 {
		t.Fatalf("expected default pool/n=10 selection of 10, got %d", len(def))
	}
}

func TestKingdomSelectionForSeedDeterministicAndDefaults(t *testing.T) {
	a := SelectKingdomForSeed(7, nil, 10)
	b := SelectKingdomForSeed(7, nil, 10)
	if len(a) != 10 || len(b) != 10 {
		t.Fatalf("expected 10 piles each, got %d and %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("seed 7 selection differs at %d: %q vs %q", i, a[i], b[i])
		}
	}
	// Default pool + default n.
	c := SelectKingdomForSeed(7, nil, 0)
	if len(c) != 10 {
		t.Fatalf("expected n<=0 to default to 10, got %d", len(c))
	}
	for i := range a {
		if a[i] != c[i] {
			t.Fatalf("seed 7 with explicit n=10 differs from default n at %d", i)
		}
	}
	// Explicit pool is honoured.
	d := SelectKingdomForSeed(7, []string{"witch", "cellar", "moat"}, 2)
	if len(d) != 2 {
		t.Fatalf("expected 2 from explicit small pool, got %d", len(d))
	}
}

func TestSetupPileCount(t *testing.T) {
	k := NewKingdom(2)
	if k.PileCount("copper") <= 0 {
		t.Error("expected copper pile count > 0")
	}
	if k.PileCount("not_a_card_xyz") != 0 {
		t.Error("expected 0 for absent pile")
	}
	var nilK *Kingdom
	if nilK.PileCount("copper") != 0 {
		t.Error("expected 0 for nil kingdom")
	}
	delete(k.Supply, "copper")
	if k.PileCount("copper") != 0 {
		t.Error("expected 0 after pile removal")
	}
}

func TestInitializeVariantHeirloom(t *testing.T) {
	p, _, k := newTestPlayers()
	if err := p.InitializeVariant(k, "goat", nil); err != nil {
		t.Fatalf("InitializeVariant with goat heirloom failed: %v", err)
	}
	if p.Cards["goat"] != 7 {
		t.Errorf("expected 7 goats, got %d", p.Cards["goat"])
	}
	if p.Cards["copper"] != 0 {
		t.Errorf("expected 0 coppers with heirloom, got %d", p.Cards["copper"])
	}
	if p.Cards["estate"] != 3 {
		t.Errorf("expected 3 estates, got %d", p.Cards["estate"])
	}
	if k.PileCount("goat") != 3 {
		t.Errorf("expected goat pile reduced 10->3, got %d", k.PileCount("goat"))
	}
	total := 0
	for _, n := range p.Cards {
		total += n
	}
	if total != 10 {
		t.Errorf("expected 10-card starting deck, got %d", total)
	}
}

func TestInitializeVariantShelters(t *testing.T) {
	p, _, k := newTestPlayers()
	if err := p.InitializeVariant(k, "", []string{"hovel", "necropolis"}); err != nil {
		t.Fatalf("InitializeVariant with shelters failed: %v", err)
	}
	if p.Cards["hovel"] != 1 || p.Cards["necropolis"] != 1 {
		t.Errorf("expected 1 hovel + 1 necropolis, got hovel=%d necropolis=%d", p.Cards["hovel"], p.Cards["necropolis"])
	}
	if p.Cards["estate"] != 1 {
		t.Errorf("expected remaining slot to be 1 estate, got %d", p.Cards["estate"])
	}
	if p.Cards["copper"] != 7 {
		t.Errorf("expected 7 coppers without heirloom, got %d", p.Cards["copper"])
	}

	// Full shelter set: no estates.
	p2, _, k2 := newTestPlayers()
	if err := p2.InitializeVariant(k2, "", []string{"hovel", "necropolis", "overgrown_estate"}); err != nil {
		t.Fatalf("InitializeVariant with 3 shelters failed: %v", err)
	}
	if p2.Cards["estate"] != 0 || p2.Cards["overgrown_estate"] != 1 {
		t.Errorf("expected 0 estates + 1 overgrown_estate, got estate=%d overgrown=%d", p2.Cards["estate"], p2.Cards["overgrown_estate"])
	}
}

func TestInitializeVariantFallbackAndErrors(t *testing.T) {
	// Unknown heirloom falls back to coppers.
	p, _, k := newTestPlayers()
	if err := p.InitializeVariant(k, "not_a_card_xyz", nil); err != nil {
		t.Fatalf("unknown heirloom should fall back to copper, got error: %v", err)
	}
	if p.Cards["copper"] != 7 || p.Cards["estate"] != 3 {
		t.Errorf("expected 7 copper + 3 estate fallback, got copper=%d estate=%d", p.Cards["copper"], p.Cards["estate"])
	}

	// Heirloom pile removed by Restrict (not passed as extras) also
	// falls back to coppers.
	p2, _, k2 := newTestPlayers()
	k2.RestrictToKingdom([]string{"witch"}, nil)
	if setupHasPile(k2, "goat") {
		t.Fatal("precondition: goat pile should be restricted away")
	}
	if err := p2.InitializeVariant(k2, "goat", nil); err != nil {
		t.Fatalf("absent heirloom pile should fall back to copper, got error: %v", err)
	}
	if p2.Cards["copper"] != 7 {
		t.Errorf("expected 7 coppers fallback, got %d", p2.Cards["copper"])
	}

	// Ungainable shelter slot falls back to an estate (deck stays 10).
	p3, _, k3 := newTestPlayers()
	if err := p3.InitializeVariant(k3, "", []string{"not_a_card_xyz", "hovel"}); err != nil {
		t.Fatalf("InitializeVariant with bad shelter failed: %v", err)
	}
	if p3.Cards["hovel"] != 1 || p3.Cards["estate"] != 2 {
		t.Errorf("expected 1 hovel + 2 estates, got hovel=%d estate=%d", p3.Cards["hovel"], p3.Cards["estate"])
	}

	// Copper failure (no copper pile) returns an error.
	p4, _, k4 := newTestPlayers()
	delete(k4.Supply, "copper")
	if err := p4.InitializeVariant(k4, "", nil); err == nil {
		t.Error("expected error when copper pile is absent and no heirloom given")
	}

	// Heirloom pile present but with fewer than 7 copies: Gain fails
	// atomically and an error is returned (no partial gain).
	p5, _, k5 := newTestPlayers()
	k5.Supply["goat"].Count = 3
	if err := p5.InitializeVariant(k5, "goat", nil); err == nil {
		t.Error("expected error when heirloom pile has fewer than 7 copies")
	}
	if p5.Cards["goat"] != 0 {
		t.Errorf("expected no partial heirloom gain, got %d", p5.Cards["goat"])
	}
}
