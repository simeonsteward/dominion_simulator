package core

// Kingdom setup / selection (Wave 2).
//
// NewKingdom (supply.go) intentionally keeps its pre-existing behaviour:
// it puts a pile for every registered card (~540) in the Supply so all
// existing callers and tests keep working unchanged. Faithful Dominion
// games instead choose 10 Kingdom piles plus the Basic piles plus any
// required extra piles (Potion, Spoils/Ruins, the Knights pile, Madman,
// Mercenary, Horse, Traveller stages, ...).
//
// This file implements that restriction as POST-CONSTRUCTION operations
// only: RestrictToKingdom prunes a Kingdom built by NewKingdom, and
// InitializeVariant builds a starting deck with an Heirloom / Shelters.
// Nothing here changes NewKingdom/Initialize, so the default game is
// unchanged until a caller opts in.
//
// Intended RunGame wiring point (integration step, not done here):
//
//	k := NewKingdom(numPlayers)
//	selected := SelectKingdomForSeed(seed, nil, 10) // nil pool => KingdomPileIDs(), n<=0 => 10
//	k.RestrictToKingdom(selected, extras)           // extras: heirloom/shelters/loot/etc. piles to keep
//	for each player: player.Initialize(k)           // or InitializeVariant(k, heirloom, shelters)
//
// RestrictToKingdom must be called right after NewKingdom and before
// any play (and before InitializeVariant if heirloom/shelters are to be
// gained from their piles: pass those IDs in extras, otherwise the piles
// are deleted and the variant falls back). It only deletes Supply
// entries; it does not touch EmptyPilesTo or GameState.
//
// Deferred (documented here, deliberately NOT implemented):
//
//   - Shuffled mixed piles for Knights and Ruins. Knights is one pile of
//     the 10 distinct Knights (1 copy each, shuffled); Ruins is one pile
//     of the 5 Ruins shuffled. The current model (SupplyPile in
//     supply.go) is count-only: {CardID string, Count int}, with no
//     ordering, so each Knight/Ruin is its own pile of 10 and the player
//     chooses which specific card to gain/buy. RestrictToKingdom keeps
//     ALL Knight piles when Knights is chosen (see below) to approximate
//     the single pile.
//   - Split piles: implemented in ordered.go (one selectable slot per
//     pair — KingdomPileIDs holds only the top card, RestrictToKingdom
//     keeps the bottom as a required extra, InitOrderedPiles builds the
//     [top x5, bottom x5] queue). PurchasePhase, chooseBuyUpToCost and
//     gainByExactCost gate on PileAvailable.
//   - Grouped Loot pile (Plunder Loot is one pile of 2 copies x 15 Loot
//     types, shuffled; gaining Loot takes the top card). Needs the
//     ordered pile type; Gain(k, "loot", 1) would pop the top Loot ID.
//   - Bane card for Young Witch: implemented in game.go
//     (setupYoungWitchBane, called in RunGame after Restrict):
//     Kingdom.BaneID (supply.go) records a seeded $2/$3 pick outside
//     the selected 10, with its own pile of 10 in Supply.
//
// What would be needed for all of the above: replace/augment SupplyPile
// with an ordered pile, e.g. type OrderedPile struct { Cards []string }
// (front = top), where PileCount == len(Cards), gaining pops the front
// card(s) regardless of the requested ID for mixed piles, empty-pile
// detection is len == 0, and JSON/printing reveals only the top card
// (or the top segment for split piles). RestrictToKingdom/Initialize
// would then construct the shuffled Knight/Ruin/Loot piles and the
// Bane pile at setup time.

import (
	"errors"
	"math/rand"
	"sort"
	"strings"
)

// normalizeSetupID lowercases and trims a card ID. Registry and Supply
// keys are all lowercase (RegisterCard lowercases), so selection inputs
// are normalized to match them.
func normalizeSetupID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

// basicSupplyPileIDs is the explicit list of Basic piles. Potion is
// deliberately NOT here: it is a purchasable extra pile kept only when
// needed (see RestrictToKingdom), not a Basic.
var basicSupplyPileIDs = map[string]bool{
	"copper":   true,
	"silver":   true,
	"gold":     true,
	"platinum": true,
	"estate":   true,
	"duchy":    true,
	"province": true,
	"colony":   true,
	"curse":    true,
}

// IsBasicSupplyCard reports whether id is one of the 9 Basic piles:
// copper, silver, gold, platinum, estate, duchy, province, colony, curse.
func IsBasicSupplyCard(id string) bool {
	return basicSupplyPileIDs[normalizeSetupID(id)]
}

// NonSupplyPileIDs lists registered cards that are already in the
// registry but are NOT standalone selectable Kingdom piles: they are
// extra piles, starting-deck replacements, or cards only obtained via
// another card's effect. KingdomPileIDs excludes all of these.
//
// Potion is intentionally absent: it is a purchasable pile handled by
// the required-extras rule in RestrictToKingdom (kept iff a selected
// card costs a Potion), and KingdomPileIDs excludes it separately for
// the same reason. Knights (dame_*/sir_*) are also absent: they count
// as the single Knights pile, handled below.
var NonSupplyPileIDs = map[string]bool{
	// Dark Ages extras gained by other cards / setup.
	"spoils":    true,
	"madman":    true,
	"mercenary": true,
	"horse":     true,
	// Ruins (5).
	"abandoned_mine": true,
	"ruined_library": true,
	"ruined_market":  true,
	"ruined_village": true,
	"survivors":      true,
	// Shelters (3) — starting-deck replacements, see InitializeVariant.
	"hovel":            true,
	"necropolis":       true,
	"overgrown_estate": true,
	// Traveller stages (8). page/peasant are the selectable base cards.
	"treasure_hunter": true,
	"warrior":         true,
	"hero":            true,
	"champion":        true,
	"soldier":         true,
	"fugitive":        true,
	"disciple":        true,
	"teacher":         true,
	// Nocturne extras gained via other cards (Fate/Doom/Night effects).
	"imp":               true,
	"ghost":             true,
	"wish":              true,
	"will_o_wisp":       true,
	"zombie_apprentice": true,
	"zombie_mason":      true,
	"zombie_spy":        true,
	"bat":               true,
	"werewolf":          true,
	// Heirlooms (7) — starting-deck replacements for the Coppers.
	"cursed_gold":    true,
	"goat":           true,
	"haunted_mirror": true,
	"lucky_coin":     true,
	"magic_lamp":     true,
	"pasture":        true,
	"pouch":          true,
	// Plunder Loot (15) — in this engine each is its own pile; in the
	// real game they form one grouped Loot pile (deferred, see header).
	"amphora":         true,
	"doubloons":       true,
	"endless_chalice": true,
	"figurehead":      true,
	"hammer":          true,
	"insignia":        true,
	"jewels":          true,
	"orb":             true,
	"prize_goat":      true,
	"puzzle_box":      true,
	"sextant":         true,
	"shield":          true,
	"spell_scroll":    true,
	"staff":           true,
	"sword":           true,
}

// KnightPileIDs lists every registered Knight card. In the real game
// the 10 Knights form ONE shuffled pile occupying one of the 10 Kingdom
// slots; here each Knight currently has its own Supply pile (see the
// deferred note in the file header). KingdomPileIDs therefore includes
// only KnightsPileRepresentativeID from this list (so Knights count as
// one selectable slot), while RestrictToKingdom keeps ALL of these
// piles whenever any Knight is selected.
var KnightPileIDs = []string{
	"dame_anna",
	"dame_josephine",
	"dame_molly",
	"dame_natalie",
	"dame_sylvia",
	"sir_bailey",
	"sir_destry",
	"sir_martin",
	"sir_michael",
	"sir_vander",
}

// KnightsPileRepresentativeID is the single Knight ID included in
// KingdomPileIDs(): the alphabetically first Knight. Its presence in a
// selection means "the Knights pile was chosen" (one of the 10 slots),
// not that only Dame Anna is available — RestrictToKingdom keeps every
// pile in KnightPileIDs in that case.
const KnightsPileRepresentativeID = "dame_anna"

// RuinsPileIDs lists the 5 Ruins cards (also in NonSupplyPileIDs).
// Kept as a slice for the Looter required-extra rule in
// RestrictToKingdom.
var RuinsPileIDs = []string{
	"abandoned_mine",
	"ruined_library",
	"ruined_market",
	"ruined_village",
	"survivors",
}

// TravellerStageIDs lists the 8 Traveller stages in exchange-chain
// order (page -> treasure_hunter -> warrior -> hero -> champion and
// peasant -> soldier -> fugitive -> disciple -> teacher). Also in
// NonSupplyPileIDs. RestrictToKingdom keeps all of them when page or
// peasant (or any stage) is selected.
var TravellerStageIDs = []string{
	"treasure_hunter",
	"warrior",
	"hero",
	"champion",
	"soldier",
	"fugitive",
	"disciple",
	"teacher",
}

// HorseGainerIDs is the set of selectable cards whose presence requires
// the Horse pile. Built from the actual horse-gaining code in
// cards_menagerie_expansion.go:
//
//   - cavalry: PlayAction calls menagerieGainHorses(owner, kingdom, 2)
//   - groom: PlayAction calls menagerieGainHorses(owner, kingdom, 1)
//     when the card it gains is an Action
//   - paddock: PlayAction calls menagerieGainHorses(owner, kingdom, 2)
//   - scrap: the benefits list includes menagerieGainHorses(owner, kingdom, 1)
//   - sleigh: PlayAction calls menagerieGainHorses(owner, kingdom, 2)
//   - supplies: PlayTreasure puts a "horse" on the deck / increments
//     Cards["horse"] (it does not decrement the pile in the current
//     approximation, but the printed card gains a Horse)
//   - hostelry / livery: their printed on-gain Horse effects are
//     documented in the file but omitted because the engine has no
//     on-gain hook; they are included so the Horse pile exists for a
//     faithful setup (and for when those hooks land)
//
// camel_train is deliberately excluded: its PlayAction exiles a supply
// card and never gains a Horse.
var HorseGainerIDs = map[string]bool{
	"cavalry":  true,
	"groom":    true,
	"paddock":  true,
	"scrap":    true,
	"sleigh":   true,
	"supplies": true,
	"hostelry": true,
	"livery":   true,
}

// NocturneKingdomIDs lists the 33 Nocturne Kingdom cards registered in
// cards_nocturne.go (the Fate/Doom/Night/Victory/plain kingdom piles,
// including werewolf; excluding the 7 Heirlooms and the Nocturne
// extras such as imp/ghost/wish/zombies/bat). RunGame's setup
// (setupStartingDecks in game.go) uses it for the Heirloom rule: if
// any selected pile is in this set, a seeded Heirloom replaces the
// starting Coppers.
var NocturneKingdomIDs = []string{
	"bard",
	"blessed_village",
	"cemetery",
	"changeling",
	"cobbler",
	"conclave",
	"crypt",
	"cursed_village",
	"den_of_sin",
	"devils_workshop",
	"druid",
	"exorcist",
	"faithful_hound",
	"fool",
	"ghost_town",
	"guardian",
	"idol",
	"leprechaun",
	"monastery",
	"necromancer",
	"night_watchman",
	"pixie",
	"pooka",
	"raider",
	"sacred_grove",
	"secret_cave",
	"shepherd",
	"skulk",
	"tormentor",
	"tracker",
	"tragic_hero",
	"vampire",
	"werewolf",
}

// DarkAgeKingdomIDs lists the Dark Ages Kingdom cards registered in
// cards_darkages.go, excluding the Knights (one pile), the Ruins, the
// Shelters, and the Spoils/Madman/Mercenary extras. RunGame's setup
// (setupStartingDecks in game.go) uses it for the Shelter rule: if any
// selected pile is in this set and a seeded flip succeeds, the
// Shelters replace the starting Estates.
var DarkAgeKingdomIDs = []string{
	"altar",
	"armory",
	"band_of_misfits",
	"bandit_camp",
	"beggar",
	"catacombs",
	"count",
	"counterfeit",
	"cultist",
	"death_cart",
	"feodum",
	"forager",
	"fortress",
	"graverobber",
	"hermit",
	"hunting_grounds",
	"ironmonger",
	"junk_dealer",
	"marauder",
	"market_square",
	"mystic",
	"pillage",
	"poor_house",
	"procession",
	"rats",
	"rebuild",
	"rogue",
	"sage",
	"scavenger",
	"squire",
	"storeroom",
	"urchin",
	"vagrant",
	"wandering_minstrel",
}

// HeirloomPileIDs lists the 7 Heirloom cards (also in
// NonSupplyPileIDs), sorted. setupStartingDecks picks one seeded from
// this list when a Nocturne Kingdom card is in the game.
var HeirloomPileIDs = []string{
	"cursed_gold",
	"goat",
	"haunted_mirror",
	"lucky_coin",
	"magic_lamp",
	"pasture",
	"pouch",
}

// ShelterPileIDs lists the 3 Shelter cards (also in
// NonSupplyPileIDs). setupStartingDecks uses all three, in this
// order, when the Shelter rule fires.
var ShelterPileIDs = []string{
	"hovel",
	"necropolis",
	"overgrown_estate",
}

// splitBottomPileIDs are the bottom cards of the Empires split piles
// (splitPilePairs in ordered.go, top card first): rocks, plunder,
// fortune, emporium, bustling_village. They are not separate
// selectable slots: KingdomPileIDs holds only each pair's top card,
// and RestrictToKingdom keeps the bottom pile as a required extra
// whenever the top is selected (or passed as an extra).
var splitBottomPileIDs = map[string]bool{
	"rocks":            true,
	"plunder":          true,
	"fortune":          true,
	"emporium":         true,
	"bustling_village": true,
}

// IsKnightCard reports whether id is a registered Knight card (via the
// CardTypeKnight registry type, not the static KnightPileIDs list, so
// it stays correct if more Knights are ever registered). Unknown IDs
// return false.
func IsKnightCard(id string) bool {
	id = normalizeSetupID(id)
	if !IsCard(id) {
		return false
	}
	return MustCard(id).HasType(CardTypeKnight)
}

// KingdomPileIDs returns the sorted IDs of selectable Kingdom piles:
// every registered card except the Basic piles (IsBasicSupplyCard),
// the NonSupplyPileIDs, potion (a required-extra purchasable pile, not
// a selectable slot), and landscape-typed cards (Event/Project/
// Landmark/Way/Prophecy/Trait — landscapes and Plunder Traits never
// get supply piles, matching Kingdom.Initialize in supply.go; traits
// are attached to piles at setup instead (selectTraitsForGame in
// game.go). The 10 Knights collapse to the
// single representative KnightsPileRepresentativeID (see its doc), so
// the Knights pile occupies exactly one selectable slot. Each Empires
// split pile likewise occupies one slot: only its TOP card is
// returned (splitBottomPileIDs are excluded), and selecting the top
// keeps the bottom pile via RestrictToKingdom's required-extra rule.
func KingdomPileIDs() []string {
	ids := make([]string, 0, len(cardRegistry))
	for id := range cardRegistry {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	knightRepresentativeTaken := false
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if IsBasicSupplyCard(id) || NonSupplyPileIDs[id] || id == "potion" || splitBottomPileIDs[id] {
			continue
		}
		card := cardRegistry[id]
		if card.HasType(CardTypeEvent) || card.HasType(CardTypeProject) ||
			card.HasType(CardTypeLandmark) || card.HasType(CardTypeWay) ||
			card.HasType(CardTypeProphecy) || card.HasType(CardTypeTrait) {
			continue
		}
		if card.HasType(CardTypeKnight) {
			if knightRepresentativeTaken {
				continue
			}
			knightRepresentativeTaken = true
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// PileCount returns the number of copies left in the supply pile for
// id, or 0 if the Kingdom is nil or has no such pile.
func (k *Kingdom) PileCount(id string) int {
	if k == nil || k.Supply == nil {
		return 0
	}
	pile, ok := k.Supply[normalizeSetupID(id)]
	if !ok || pile == nil {
		return 0
	}
	return pile.Count
}

// RestrictToKingdom prunes k.Supply (built by NewKingdom with a pile
// for every registered card) down to a faithful game setup: the Basic
// piles, the selected Kingdom piles, the required extras implied by
// the selection, and any caller-supplied extras. Every other pile is
// deleted from the Supply map. It does not affect EmptyPilesTo or
// GameState. Call it right after NewKingdom, before any play.
//
// selected is the chosen Kingdom pile IDs (typically 10, from
// RandomKingdomSelection / SelectKingdomForSeed over KingdomPileIDs()).
// extras are additional pile IDs to keep that are not selectable slots
// — e.g. an Heirloom and/or Shelter piles for InitializeVariant, or
// Loot/Nocturne-extra piles a caller wants present. IDs are matched
// case-insensitively; unknown IDs are ignored (they match no pile).
//
// Required extras are computed over selected ∪ extras:
//
//   - potion: if any selected card has PotionCost > 0, or "potion" is listed
//   - spoils + all 5 Ruins: if any selected card HasType(CardTypeLooter)
//   - all Knight piles: if any selected card HasType(CardTypeKnight)
//     (including the Knights representative, dame_anna). This
//     approximates the single shuffled Knights pile.
//   - madman: if "hermit" is selected
//   - mercenary: if "urchin" is selected
//   - horse: if any selected card is in HorseGainerIDs
//   - all 8 Traveller stages: if "page" or "peasant" is selected (or
//     any stage itself is listed, since the exchange chain needs the
//     following stages)
//   - the bottom card of each Empires split pile: if its TOP card is
//     selected (KingdomPileIDs holds only tops, so a split pile is one
//     selectable slot; InitOrderedPiles then forms the [top x5,
//     bottom x5] queue from the two piles)
//
// Shelters, Heirlooms, Traveller stages, Nocturne extras and Loot are
// otherwise kept ONLY if explicitly listed in selected or extras.
func (k *Kingdom) RestrictToKingdom(selected []string, extras []string) {
	if k == nil || k.Supply == nil {
		return
	}

	// Effective ID set for trigger detection (selected + extras,
	// normalized, de-duplicated), in first-seen order.
	effective := make([]string, 0, len(selected)+len(extras))
	seen := map[string]bool{}
	for _, list := range [][]string{selected, extras} {
		for _, raw := range list {
			id := normalizeSetupID(raw)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			effective = append(effective, id)
		}
	}

	keep := map[string]bool{}
	for id := range basicSupplyPileIDs {
		keep[id] = true
	}
	for _, id := range effective {
		keep[id] = true
	}

	needPotion := seen["potion"]
	needLooter := false
	needKnight := false
	needHorse := false
	needTravellerStages := false
	for _, id := range effective {
		if HorseGainerIDs[id] {
			needHorse = true
		}
		switch id {
		case "page", "peasant":
			needTravellerStages = true
		}
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.PotionCost > 0 {
			needPotion = true
		}
		if card.HasType(CardTypeLooter) {
			needLooter = true
		}
		if card.HasType(CardTypeKnight) {
			needKnight = true
		}
	}
	for _, id := range TravellerStageIDs {
		if seen[id] {
			needTravellerStages = true
		}
	}

	if needPotion {
		keep["potion"] = true
	}
	if needLooter {
		keep["spoils"] = true
		for _, id := range RuinsPileIDs {
			keep[id] = true
		}
	}
	if needKnight {
		// Keep every Knight pile currently in supply (dynamic, via
		// IsKnightCard), plus the known list for completeness.
		for id := range k.Supply {
			if IsKnightCard(id) {
				keep[id] = true
			}
		}
		for _, id := range KnightPileIDs {
			keep[id] = true
		}
	}
	if seen["hermit"] {
		keep["madman"] = true
	}
	if seen["urchin"] {
		keep["mercenary"] = true
	}
	if needHorse {
		keep["horse"] = true
	}
	if needTravellerStages {
		for _, id := range TravellerStageIDs {
			keep[id] = true
		}
	}
	// Split piles are one selectable slot (the top card): selecting a
	// top keeps its bottom pile so InitOrderedPiles can form the
	// ordered queue. Computed over selected ∪ extras like every
	// required-extra rule above; a bottom listed directly is already
	// kept as an effective ID.
	for _, pair := range splitPilePairs {
		if seen[pair[0]] {
			keep[pair[1]] = true
		}
	}

	for id := range k.Supply {
		if !keep[id] {
			delete(k.Supply, id)
		}
	}
}

// RandomKingdomSelection returns a random selection of n distinct IDs
// from pool: a shuffled copy of pool (de-duplicated, IDs normalized to
// lowercase) truncated to n. Deterministic given rng. If pool is
// nil/empty it defaults to KingdomPileIDs(); if n <= 0 it defaults to
// 10; n is capped at the number of distinct pool IDs. A nil rng falls
// back to rand.New(rand.NewSource(1)) so the call never panics.
func RandomKingdomSelection(rng *rand.Rand, pool []string, n int) []string {
	if len(pool) == 0 {
		pool = KingdomPileIDs()
	}
	if n <= 0 {
		n = 10
	}
	seen := map[string]bool{}
	distinct := make([]string, 0, len(pool))
	for _, raw := range pool {
		id := normalizeSetupID(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		distinct = append(distinct, id)
	}
	if n > len(distinct) {
		n = len(distinct)
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	shuffled := append([]string(nil), distinct...)
	rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	return append([]string(nil), shuffled[:n]...)
}

// SelectKingdomForSeed returns the selection for a fixed seed:
// RandomKingdomSelection with rand.New(rand.NewSource(seed)). The same
// seed (and the same pool, in the same order) always gives the same
// selection — this is the reproducibility hook for replay/parity
// goals. With a nil/empty pool the default KingdomPileIDs() pool is
// used (sorted, so the result is stable), and n <= 0 means 10.
func SelectKingdomForSeed(seed int64, pool []string, n int) []string {
	return RandomKingdomSelection(rand.New(rand.NewSource(seed)), pool, n)
}

// InitializeVariant is Initialize (player.go) with starting-deck
// variants: an optional Heirloom replacing the 7 starting Coppers, and
// up to 3 optional Shelters replacing starting Estates.
//
//   - Coppers: if heirloomID is non-empty, a registered card, and its
//     pile is present in k, gain 7 copies of it via Gain; otherwise
//     gain 7 Coppers (mirroring Initialize). If that gain fails (e.g.
//     the requested Heirloom pile has fewer than 7 copies, or the
//     Copper pile is empty/absent), an error is returned, like
//     Initialize. Note the auto-supply Heirloom piles hold only 10
//     copies, so a second player requesting the same Heirloom will
//     fail — pass extras / adjust pile counts if a caller needs more.
//   - Shelters: the first 3 entries of shelterIDs are considered, in
//     order. Each entry that is a registered card with a non-empty pile
//     in k is gained (1 copy via Gain). Slots not filled by a gained
//     Shelter (including entries that could not be gained) are filled
//     with Estates via addToDiscard, mirroring Initialize's bypass of
//     the supply for the starting Estates, so the deck always totals
//     10 cards (7 + 3).
//   - Cleanup() is called last, exactly like Initialize, so the player
//     starts with a drawn hand and cleared gain tracking.
//
// RestrictToKingdom must keep the heirloom/shelters piles (pass them
// in its extras) for the Gains here to succeed; otherwise the heirloom
// falls back to Coppers and each shelter slot falls back to an Estate.
func (p *Player) InitializeVariant(k *Kingdom, heirloomID string, shelterIDs []string) error {
	if p == nil {
		return errors.New("player.InitializeVariant.NilPlayer")
	}
	if k == nil {
		return errors.New("player.InitializeVariant.NilKingdom")
	}
	if p.Hand == nil {
		p.Hand = map[string]int{}
	}
	if p.Cards == nil {
		p.Cards = map[string]int{}
	}

	heirloomID = normalizeSetupID(heirloomID)
	if heirloomID != "" && IsCard(heirloomID) && k.PileCount(heirloomID) > 0 {
		if !p.Gain(k, heirloomID, 7) {
			return errors.New("player.InitializeVariant.FailedToGainHeirloom")
		}
	} else if !p.Gain(k, "copper", 7) {
		return errors.New("player.InitializeVariant.FailedToGainCopper")
	}

	gainedShelters := 0
	for i, raw := range shelterIDs {
		if i >= 3 {
			break
		}
		id := normalizeSetupID(raw)
		if id != "" && IsCard(id) && k.PileCount(id) > 0 && p.Gain(k, id, 1) {
			gainedShelters++
		}
	}
	if remaining := 3 - gainedShelters; remaining > 0 {
		// Estates are not taken from the supply (mirrors Initialize).
		p.addToDiscard("estate", remaining)
	}
	p.Cleanup()
	return nil
}
