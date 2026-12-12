package core

import "sort"

type SupplyPile struct {
	CardID string `json:"card_id"`
	Count  int    `json:"count"`
	// Counter is an optional per-pile counter (default 0), for shared
	// pile state such as Farmers' Market / Temple / Wild Hunt gathering
	// VP, Tax, and landmark/VP pools. Use Kingdom.AddPileCounter /
	// PileCounter; it is independent of Count (supply copies left) and
	// is never decremented by RemoveFromSupply.
	Counter int `json:"counter"`
}

type GameOverState int

const (
	GameNotOver GameOverState = iota
	GameOver
)

type Kingdom struct {
	Supply       map[string]*SupplyPile `json:"supply"`
	Trash        map[string]int         `json:"trash"`
	EmptyPilesTo int                    `json:"empty_piles_to_end"`
	GameState    GameOverState          `json:"game_state"`
	// OrderedQueues holds the ordered-pile groups (Knights, Ruins,
	// Loot, Empires split piles): group ID -> queue, FRONT (index 0)
	// = top = the only buyable/gainable card. Queued groups have no
	// Supply entries; see ordered.go (InitOrderedPiles, PileAvailable,
	// PileCountFor). Empty map until InitOrderedPiles collapses the
	// per-card piles, so kingdoms that never call it behave as before.
	OrderedQueues map[string][]string `json:"ordered_queues"`
	// BaneID is the Bane card chosen at setup when Young Witch is in
	// the kingdom (setupYoungWitchBane in game.go: a seeded $2/$3
	// Kingdom card outside the 10 selected piles, with its own pile
	// in Supply). It is only a record plus the extra pile: Young
	// Witch's effect is unchanged and never reads BaneID. Empty when
	// Young Witch was not selected (or no $2/$3 candidate existed).
	BaneID string `json:"bane_id"`
	// Boons and Hexes are the per-kingdom Boon/Hex decks (card IDs), lazily
	// populated by ensureBoonHexDecks from BoonDeckIDs/HexDeckIDs on first
	// DrawBoon/DrawHex. Landscapes holds the landscape card IDs in this
	// game (Events, Projects, Landmarks, Ways, Prophecies), in the order
	// they were added via AddLandscape; landscapes never get supply
	// piles. ActivatedProphecies holds the IDs of prophecies already
	// activated (once per kingdom; see Player.AdvanceSun).
	Boons               []string `json:"boons"`
	Hexes               []string `json:"hexes"`
	Landscapes          []string `json:"landscapes"`
	ActivatedProphecies []string `json:"activated_prophecies"`
	// Traits (Wave 6, Plunder) maps a supply pile ID to the trait ID
	// attached to that pile for the whole game (empty until
	// selectTraitsForGame assigns any; see game.go). A trait's cost
	// modifier is read through EffectiveCost; its gain/buy effects fire
	// from fireTraitGain/fireTraitBuy below. Keys are normalized
	// (lowercase) pile IDs; for Empires split piles the trait is
	// recorded under BOTH halves (wiki: a trait on a split pile affects
	// all of its cards).
	Traits     map[string]string `json:"traits"`
	hookDepth  int
	boonDeckOK bool
	hexDeckOK  bool
}

func NewKingdom(numPlayers int) *Kingdom {
	k := &Kingdom{Supply: map[string]*SupplyPile{}, Trash: map[string]int{}, EmptyPilesTo: 3, GameState: GameNotOver, OrderedQueues: map[string][]string{}, Boons: []string{}, Hexes: []string{}, Landscapes: []string{}, ActivatedProphecies: []string{}, Traits: map[string]string{}}
	k.Initialize(numPlayers)
	return k
}

func (k *Kingdom) addSupply(cardID string, count int) {
	k.Supply[cardID] = &SupplyPile{CardID: cardID, Count: count}
}

func (k *Kingdom) Initialize(numPlayers int) {
	// Boon/Hex decks start empty and are lazily populated from
	// BoonDeckIDs/HexDeckIDs by ensureBoonHexDecks; Landscapes and
	// ActivatedProphecies start empty (landscapes are added per game via
	// AddLandscape at setup). Nil-guarded so Initialize can be called on
	// a Kingdom constructed without NewKingdom.
	if k.Boons == nil {
		k.Boons = []string{}
	}
	if k.Hexes == nil {
		k.Hexes = []string{}
	}
	if k.Landscapes == nil {
		k.Landscapes = []string{}
	}
	if k.ActivatedProphecies == nil {
		k.ActivatedProphecies = []string{}
	}
	if k.OrderedQueues == nil {
		k.OrderedQueues = map[string][]string{}
	}
	if k.Traits == nil {
		k.Traits = map[string]string{}
	}
	numVictoryCards := 8
	if numPlayers > 2 {
		numVictoryCards = 12
	}

	k.addSupply("curse", (numPlayers-1)*10)
	k.addSupply("copper", 60)
	k.addSupply("silver", 40)
	k.addSupply("gold", 30)
	k.addSupply("estate", numVictoryCards)
	k.addSupply("duchy", numVictoryCards)
	k.addSupply("province", numVictoryCards)
	k.addSupply("cellar", 10)
	k.addSupply("moat", 10)
	k.addSupply("harbinger", 10)
	k.addSupply("merchant", 10)
	k.addSupply("vassal", 10)
	k.addSupply("chancellor", 10)
	k.addSupply("woodcutter", 10)
	k.addSupply("smithy", 10)
	k.addSupply("village", 10)
	k.addSupply("workshop", 10)
	k.addSupply("bureaucrat", 10)
	k.addSupply("gardens", numVictoryCards)
	k.addSupply("militia", 10)
	k.addSupply("moneylender", 10)
	k.addSupply("poacher", 10)
	k.addSupply("remodel", 10)
	k.addSupply("spy", 10)
	k.addSupply("thief", 10)
	k.addSupply("feast", 10)
	k.addSupply("throne_room", 10)
	k.addSupply("bandit", 10)
	k.addSupply("council_room", 10)
	k.addSupply("chapel", 10)
	k.addSupply("library", 10)
	k.addSupply("mine", 10)
	k.addSupply("adventurer", 10)
	k.addSupply("sentry", 10)
	k.addSupply("witch", 10)
	k.addSupply("artisan", 10)
	k.addSupply("laboratory", 10)
	k.addSupply("market", 10)
	k.addSupply("festival", 10)
	k.addSupply("courtyard", 10)
	k.addSupply("lurker", 10)
	k.addSupply("pawn", 10)
	k.addSupply("masquerade", 10)
	k.addSupply("shanty_town", 10)
	k.addSupply("steward", 10)
	k.addSupply("swindler", 10)
	k.addSupply("wishing_well", 10)
	k.addSupply("baron", 10)
	k.addSupply("bridge", 10)
	k.addSupply("conspirator", 10)
	k.addSupply("diplomat", 10)
	k.addSupply("ironworks", 10)
	k.addSupply("mill", 10)
	k.addSupply("mining_village", 10)
	k.addSupply("secret_passage", 10)
	k.addSupply("courtier", 10)
	k.addSupply("duke", numVictoryCards)
	k.addSupply("minion", 10)
	k.addSupply("patrol", 10)
	k.addSupply("replace", 10)
	k.addSupply("torturer", 10)
	k.addSupply("trading_post", 10)
	k.addSupply("upgrade", 10)
	k.addSupply("harem", numVictoryCards)
	k.addSupply("nobles", numVictoryCards)
	k.addSupply("lighthouse", 10)
	k.addSupply("pearl_diver", 10)
	k.addSupply("ambassador", 10)
	k.addSupply("fishing_village", 10)
	k.addSupply("lookout", 10)
	k.addSupply("smugglers", 10)
	k.addSupply("warehouse", 10)
	k.addSupply("caravan", 10)
	k.addSupply("cutpurse", 10)
	k.addSupply("salvager", 10)
	k.addSupply("sea_hag", 10)
	k.addSupply("treasure_map", 10)
	k.addSupply("bazaar", 10)
	k.addSupply("explorer", 10)
	k.addSupply("merchant_ship", 10)
	k.addSupply("tactician", 10)
	k.addSupply("wharf", 10)
	k.addSupply("island", numVictoryCards)
	k.addSupply("haven", 10)
	k.addSupply("navigator", 10)
	k.addSupply("pirate_ship", 10)
	k.addSupply("ghost_ship", 10)
	k.addSupply("platinum", 12)
	k.addSupply("colony", numVictoryCards)
	k.addSupply("loan", 10)
	k.addSupply("trade_route", 10)
	k.addSupply("watchtower", 10)
	k.addSupply("bishop", 10)
	k.addSupply("monument", 10)
	k.addSupply("quarry", 10)
	k.addSupply("talisman", 10)
	k.addSupply("workers_village", 10)
	k.addSupply("city", 10)
	k.addSupply("contraband", 10)
	k.addSupply("counting_house", 10)
	k.addSupply("mint", 10)
	k.addSupply("mountebank", 10)
	k.addSupply("rabble", 10)
	k.addSupply("vault", 10)
	k.addSupply("venture", 10)
	k.addSupply("goons", 10)
	k.addSupply("grand_market", 10)
	k.addSupply("hoard", 10)
	k.addSupply("bank", 10)
	k.addSupply("expand", 10)
	k.addSupply("forge", 10)
	k.addSupply("kings_court", 10)
	k.addSupply("peddler", 10)
	k.addSupply("hamlet", 10)
	k.addSupply("fortune_teller", 10)
	k.addSupply("menagerie", 10)
	k.addSupply("farming_village", 10)
	k.addSupply("horse_traders", 10)
	k.addSupply("remake", 10)
	k.addSupply("tournament", 10)
	k.addSupply("young_witch", 10)
	k.addSupply("harvest", 10)
	k.addSupply("horn_of_plenty", 10)
	k.addSupply("hunting_party", 10)
	k.addSupply("jester", 10)
	k.addSupply("fairgrounds", numVictoryCards)
	k.addSupply("crossroads", 10)
	k.addSupply("duchess", 10)
	k.addSupply("fools_gold", 10)
	k.addSupply("develop", 10)
	k.addSupply("oasis", 10)
	k.addSupply("oracle", 10)
	k.addSupply("scheme", 10)
	k.addSupply("tunnel", numVictoryCards)
	k.addSupply("jack_of_all_trades", 10)
	k.addSupply("noble_brigand", 10)
	k.addSupply("nomad_camp", 10)
	k.addSupply("silk_road", numVictoryCards)
	k.addSupply("spice_merchant", 10)
	k.addSupply("trader", 10)
	k.addSupply("cache", 10)
	k.addSupply("cartographer", 10)
	k.addSupply("embassy", 10)
	k.addSupply("haggler", 10)
	k.addSupply("highway", 10)
	k.addSupply("ill_gotten_gains", 10)
	k.addSupply("inn", 10)
	k.addSupply("mandarin", 10)
	k.addSupply("margrave", 10)
	k.addSupply("stables", 10)
	k.addSupply("border_village", 10)
	k.addSupply("farmland", numVictoryCards)

	// Auto-add a pile for every registered card not already present, so
	// expansion cards are gainable without editing this list. Default is
	// 10 copies (numVictoryCards for Victory cards), with overrides for
	// non-supply / special piles. Landscape cards (Event, Project,
	// Landmark, Way, Prophecy types) are skipped entirely: landscapes
	// never get supply piles (they are bought/used via Kingdom.Landscapes,
	// see AddLandscape and PurchasePhase).
	overrides := map[string]int{
		"potion":    20,
		"spoils":    30,
		"madman":    20,
		"mercenary": 20,
		"horse":     30,
	}
	registeredIDs := make([]string, 0, len(cardRegistry))
	for cardID := range cardRegistry {
		registeredIDs = append(registeredIDs, cardID)
	}
	sort.Strings(registeredIDs)
	for _, cardID := range registeredIDs {
		if _, present := k.Supply[cardID]; present {
			continue
		}
		card := cardRegistry[cardID]
		if card.HasType(CardTypeEvent) || card.HasType(CardTypeProject) || card.HasType(CardTypeLandmark) || card.HasType(CardTypeWay) || card.HasType(CardTypeProphecy) || card.HasType(CardTypeTrait) {
			continue
		}
		if count, ok := overrides[cardID]; ok {
			k.addSupply(cardID, count)
			continue
		}
		if card.HasType(CardTypeVictory) {
			k.addSupply(cardID, numVictoryCards)
			continue
		}
		k.addSupply(cardID, 10)
	}
}

func (k *Kingdom) RemoveFromSupply(cardID string, n int) bool {
	// Ordered groups first: a queued card can only be removed from
	// the front of its queue (see ordered.go). Queue membership wins
	// over any stray Supply pile for the same ID.
	if _, queued := k.orderedGroupOf(cardID); queued {
		return k.removeFromQueue(cardID, n)
	}
	pile, ok := k.Supply[cardID]
	if !ok || pile.Count < n {
		return false
	}
	pile.Count -= n
	if pile.Count == 0 {
		if cardID == "province" {
			k.GameState = GameOver
		} else {
			k.EmptyPilesTo--
			if k.EmptyPilesTo <= 0 {
				k.GameState = GameOver
			}
		}
	}
	return true
}

func (k *Kingdom) AddTrash(cardID string, n int) {
	k.Trash[cardID] += n
}

func (k *Kingdom) RemoveFromTrash(cardID string, n int) bool {
	if k.Trash[cardID] < n {
		return false
	}
	k.Trash[cardID] -= n
	return true
}

// AddLandscape adds a landscape card ID to the game's landscapes
// (Kingdom.Landscapes), preserving insertion order and ignoring
// duplicates. Unknown (unregistered) IDs are ignored, so Landscapes only
// ever holds registered cards added through this helper. No supply pile
// is created: landscapes never have piles (see Initialize).
func (k *Kingdom) AddLandscape(id string) {
	if k == nil || !IsCard(id) || k.IsLandscape(id) {
		return
	}
	k.Landscapes = append(k.Landscapes, id)
}

// AddPileCounter adds n to the pile counter of id's supply pile and
// reports whether a pile existed. It returns false for a nil kingdom or
// a missing pile (landscapes never have piles) and otherwise always
// succeeds: n may be negative, and the counter is not clamped — callers
// own the accounting (e.g. Farmers' Market increments as it is played
// and is taken/reset when someone gains it). IDs are normalized to
// lowercase like the other setup helpers.
func (k *Kingdom) AddPileCounter(id string, n int) bool {
	if k == nil || k.Supply == nil {
		return false
	}
	pile, ok := k.Supply[normalizeSetupID(id)]
	if !ok || pile == nil {
		return false
	}
	pile.Counter += n
	return true
}

// PileCounter returns the pile counter of id's supply pile, or 0 for a
// nil kingdom or a missing pile. See AddPileCounter.
func (k *Kingdom) PileCounter(id string) int {
	if k == nil || k.Supply == nil {
		return 0
	}
	pile, ok := k.Supply[normalizeSetupID(id)]
	if !ok || pile == nil {
		return 0
	}
	return pile.Counter
}

// IsLandscape reports whether id is one of this game's landscapes
// (Kingdom.Landscapes). A nil kingdom has no landscapes.
func (k *Kingdom) IsLandscape(id string) bool {
	if k == nil {
		return false
	}
	for _, landscapeID := range k.Landscapes {
		if landscapeID == id {
			return true
		}
	}
	return false
}

// TraitOf returns the trait ID attached to pileID in this kingdom
// (Kingdom.Traits, Wave 6) and whether one is attached. IDs are
// normalized to lowercase. A nil kingdom, a nil Traits map, or an
// empty recorded trait ID all report no trait.
func (k *Kingdom) TraitOf(pileID string) (string, bool) {
	if k == nil || len(k.Traits) == 0 {
		return "", false
	}
	traitID, ok := k.Traits[normalizeSetupID(pileID)]
	if !ok || traitID == "" {
		return "", false
	}
	return traitID, true
}

// EffectiveCost returns the coin cost of cardID in this kingdom: its
// printed Cost plus the TraitCostMod of the trait attached to its pile
// (Kingdom.Traits), clamped at 0. With no trait (or an unregistered
// trait ID) it is exactly the printed Cost. The trait modifier applies
// to the coin cost only: PotionCost and DebtCost are never adjusted
// here (callers keep using the card's own PotionCost/DebtCost fields,
// mirroring the wiki Cheap FAQ: "This doesn't reduce non-[] like [P]
// and [D]"). Unknown card IDs return 0 rather than panicking, and a
// nil kingdom returns the printed cost. Player-level CostReduction is
// NOT included: PurchasePhase subtracts it afterwards, i.e.
// max(0, EffectiveCost(id) - p.CostReduction).
func (k *Kingdom) EffectiveCost(cardID string) int {
	id := normalizeSetupID(cardID)
	if !IsCard(id) {
		return 0
	}
	card := MustCard(id)
	if k == nil {
		return card.Cost
	}
	traitID, ok := k.TraitOf(id)
	if !ok || !IsCard(traitID) {
		return card.Cost
	}
	cost := card.Cost + MustCard(traitID).TraitCostMod
	if cost < 0 {
		return 0
	}
	return cost
}

// fireTraitGain invokes the TraitGainEffect of the trait attached to
// gainedID's pile, once per gained copy (n), guarded by k.hookDepth
// exactly like fireOnGain (see hooks.go): while any On*/Watch*/Trait*
// hook is firing, nested trait firings are skipped (the gain itself
// still lands). No trait, an unregistered trait, or a nil effect
// fires nothing. Called from gainInternal and the GainTo* paths after
// OnGainEffect and WatchGainEffect.
func fireTraitGain(k *Kingdom, owner, opponent *Player, gainedID string, n int) {
	if k == nil || owner == nil || k.hookDepth > 0 || n <= 0 {
		return
	}
	traitID, ok := k.TraitOf(gainedID)
	if !ok || !IsCard(traitID) {
		return
	}
	fn := MustCard(traitID).TraitGainEffect
	if fn == nil {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	for i := 0; i < n; i++ {
		fn(owner, opponent, k, gainedID)
	}
}

// fireTraitBuy invokes the TraitBuyEffect of the trait attached to
// boughtID's pile, once per buy, guarded by k.hookDepth like
// fireOnBuy. Called from PurchasePhase alongside OnBuyEffect (after
// it and the buy watchers). See fireTraitGain for the guard contract.
func fireTraitBuy(k *Kingdom, owner, opponent *Player, boughtID string) {
	if k == nil || owner == nil || k.hookDepth > 0 {
		return
	}
	traitID, ok := k.TraitOf(boughtID)
	if !ok || !IsCard(traitID) {
		return
	}
	fn := MustCard(traitID).TraitBuyEffect
	if fn == nil {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	fn(owner, opponent, k, boughtID)
}

// Wave-7 trait-step dispatch (see the Trait*Hand/Shuffle/PostDraw/Play
// fields in card.go and docs/mechanics-hooks.md "Wave 7").
//
// Guard policy, uniform for all five steps: SKIP the whole batch when
// the kingdom is nil or k.hookDepth > 0 at entry; do NOT increment
// hookDepth while firing. These are phase/play steps analogous to
// DurationEffect/CleanupEffect/PlayAction (unguarded in the existing
// policy), not On*/Watch* triggers, so gains/draws/discards inside
// them fire their own hooks normally. Only TraitGainEffect /
// TraitBuyEffect (above) increment hookDepth during their firing, like
// the other On* hooks. A nil kingdom resolves to no trait (TraitOf),
// so steps with a nil kingdom (public Cleanup(), a shuffle outside
// Turn-driven play) fire nothing.

type traitStepSelector func(*Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string)

// traitStepFnFor resolves pileID's trait card and returns its selected
// trait-step field (nil when the pile is untraited, the trait is
// unregistered, or the field is nil).
func traitStepFnFor(k *Kingdom, pileID string, selectFn traitStepSelector) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
	traitID, ok := k.TraitOf(pileID)
	if !ok || !IsCard(traitID) {
		return nil
	}
	return selectFn(MustCard(traitID))
}

// fireTraitHandStep is the shared per-copy hand scanner behind
// TraitTurnStartHandEffect and TraitCleanupHandEffect: distinct hand
// IDs are visited sorted (SortedHandIDs snapshot), and each traited
// ID fires once per copy present in the snapshot taken before any
// firing. Effects may mutate the hand freely; the firing list (and
// per-copy counts) do not change.
func fireTraitHandStep(p, opponent *Player, k *Kingdom, selectFn traitStepSelector) {
	if p == nil || k == nil || k.hookDepth > 0 {
		return
	}
	ids := SortedHandIDs(p)
	counts := make(map[string]int, len(ids))
	for _, cardID := range ids {
		counts[cardID] = p.Hand[cardID]
	}
	for _, cardID := range ids {
		fn := traitStepFnFor(k, cardID, selectFn)
		if fn == nil {
			continue
		}
		for i := 0; i < counts[cardID]; i++ {
			fn(p, opponent, k, cardID)
		}
	}
}

// fireTraitTurnStartHandEffects runs TraitTurnStartHandEffect per
// traited hand copy. Turn calls it after DurationEffects and the
// landscape TurnStartEffects, before CallReserve("turn_start").
func (p *Player) fireTraitTurnStartHandEffects(opponent *Player, kingdom *Kingdom) {
	fireTraitHandStep(p, opponent, kingdom, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		return c.TraitTurnStartHandEffect
	})
}

// fireTraitCleanupHandEffects runs TraitCleanupHandEffect per traited
// hand copy. cleanup calls it after CleanupEffects and the
// GainedThisTurn/BoughtThisTurn reset, before the hand discard.
func (p *Player) fireTraitCleanupHandEffects(opponent *Player, kingdom *Kingdom) {
	fireTraitHandStep(p, opponent, kingdom, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		return c.TraitCleanupHandEffect
	})
}

// fireTraitShuffleEffects runs TraitShuffleEffect once per DISTINCT
// traited pile ID present in the deck after the shuffle (sorted).
// shuffle() calls it after the merge/shuffle/Shadow partition and
// after owned Projects' OnShuffleEffects, with opponent nil and
// kingdom = the player's lastKingdom (nil outside Turn-driven play
// fires nothing). The distinct-ID list is snapshotted first; effects
// manipulate the deck themselves (Fated: move one copy to the top or
// bottom).
func (p *Player) fireTraitShuffleEffects() {
	if p == nil || p.lastKingdom == nil || p.lastKingdom.hookDepth > 0 {
		return
	}
	k := p.lastKingdom
	seen := map[string]bool{}
	var ids []string
	for _, cardID := range p.Deck {
		if seen[cardID] {
			continue
		}
		seen[cardID] = true
		if traitStepFnFor(k, cardID, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
			return c.TraitShuffleEffect
		}) != nil {
			ids = append(ids, cardID)
		}
	}
	sort.Strings(ids)
	for _, cardID := range ids {
		if fn := traitStepFnFor(k, cardID, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
			return c.TraitShuffleEffect
		}); fn != nil {
			fn(p, nil, k, cardID)
		}
	}
}

// fireTraitPostDrawEffects runs TraitPostDrawEffect once per traited
// copy in discardedFromPlay (the copies discarded from play during
// this cleanup, in discard order). cleanup calls it after the
// cleanup draw. Effects typically locate the copy in owner.Discard
// (Tireless topdecks it after the draw; Reckless can return it to its
// pile).
func fireTraitPostDrawEffects(p, opponent *Player, k *Kingdom, discardedFromPlay []string) {
	if p == nil || k == nil || k.hookDepth > 0 {
		return
	}
	for _, cardID := range discardedFromPlay {
		if fn := traitStepFnFor(k, cardID, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
			return c.TraitPostDrawEffect
		}); fn != nil {
			fn(p, opponent, k, cardID)
		}
	}
}

// fireTraitPlayEffect runs the TraitPlayEffect of playedID's trait
// once, if the played pile is traited. noteActionPlayed calls it
// after fireWatchPlay and before the caller's CallReserve
// ("after_action").
func fireTraitPlayEffect(p, opponent *Player, k *Kingdom, playedID string) {
	if p == nil || k == nil || k.hookDepth > 0 {
		return
	}
	if fn := traitStepFnFor(k, playedID, func(c *Card) func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		return c.TraitPlayEffect
	}); fn != nil {
		fn(p, opponent, k, playedID)
	}
}
