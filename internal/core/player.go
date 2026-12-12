package core

import (
	"errors"
	"math/rand"
)

type CompiledCondition func(player, opponent *Player, kingdom *Kingdom) bool

type CardCondition struct {
	CardID    string
	Condition CompiledCondition
}

type PlayerPriorities struct {
	Name                 string
	BuyPriority          []CardCondition
	ActionPlayPriority   []CardCondition
	TreasurePlayPriority []CardCondition
	// Phase-2 mechanics foundation: NightPlayPriority is used by
	// NightPhase (falling back to Night entries in ActionPlayPriority when
	// empty). EventBuyPriority/ProjectBuyPriority are used by the
	// landscape buy path in PurchasePhase (after the card-buy loop; see
	// PurchasePhase). All zero-value compatible.
	NightPlayPriority  []CardCondition
	EventBuyPriority   []CardCondition
	ProjectBuyPriority []CardCondition
	// SpendFavors (Wave 3): when true, PurchasePhase spends 1 favor per
	// ally landscape with a FavorEffect (once per ally per phase) and
	// calls it. Zero value false preserves all existing behaviour.
	SpendFavors bool
	// Legacy priority lists kept for backward compatibility.
	DiscardPriority []CardCondition
	TrashPriority   []CardCondition
	// Explicit intent-aware priorities.
	MandatoryDiscardPriority  []CardCondition
	BeneficialDiscardPriority []CardCondition
	MandatoryTrashPriority    []CardCondition
	BeneficialTrashPriority   []CardCondition
	// Wave 5 choice policy (see choices.go): strategy overrides for
	// per-card "may" toggles, mode choices, and amount choices. All
	// zero-value compatible: nil means no overrides and the engine's
	// default policy applies everywhere.
	MayPriority    []CardCondition
	ModePriority   []ModeChoice
	AmountPriority []AmountChoice
}

type Player struct {
	Deck          []string
	CardsInPlay   []string
	Discard       []string
	Hand          map[string]int
	Cards         map[string]int
	Name          string
	TurnNumber    int
	Actions       int
	Buys          int
	Coins         int
	VPTokens      int
	MerchantBonus int
	Potions       int
	Debt          int
	Coffers       int
	Villagers     int
	Favors        int
	Exile         []string
	// SetAside holds cards set aside by duration-style effects (Gear,
	// Archive, Crypt, Haven): a dedicated zone separate from Exile.
	// Cards (owned total) is unchanged by moves to/from SetAside; see
	// SetAsideFromHand / TakeFromSetAside.
	SetAside  []string
	TavernMat []string
	// ExtraTurns (Wave 3): number of extra turns queued for this player;
	// RunGame consumes one after each of this player's turns and keeps
	// the same player current. SkipNextTurn makes RunGame skip this
	// player's next turn (no Turn call, TurnNumber unchanged).
	// NoBuyThisTurn blocks all buys in the current turn's PurchasePhase
	// (debt/coffers/favors still resolve, end-of-buy still fires); it is
	// cleared by cleanup at the end of that turn. PendingNoBuy is the
	// contract for granters (e.g. Mission): set it together with
	// ExtraTurns++; RunGame copies it into NoBuyThisTurn when the extra
	// turn starts, so cleanup clearing the CURRENT turn's flag does not
	// eat the extra turn's no-buy.
	ExtraTurns    int
	SkipNextTurn  bool
	NoBuyThisTurn bool
	PendingNoBuy  bool
	// lastKingdom is the kingdom association recorded at Turn start for
	// contexts without a kingdom parameter (shuffle's OnShuffleEffect).
	lastKingdom *Kingdom
	// snapshotHook/snapshotIndex are the game-logging fields (see
	// gamelog.go + docs/game-logging.md): runGame sets snapshotIndex
	// (0 for p1, 1 for p2) on both players and snapshotHook only when
	// RunGameWithLog supplies an emit func. Both are zero-value safe:
	// a nil hook makes Turn's emit point a no-op.
	snapshotHook  func(TurnSnapshot)
	snapshotIndex int
	// DurationMat holds card IDs kept in play across Cleanup (one entry per
	// kept copy). DurationEffect fires for each entry at Turn start;
	// Cleanup retains that many copies of each ID in CardsInPlay.
	DurationMat    []string
	GainedThisTurn []string
	BoughtThisTurn []string
	JourneyFaceUp  bool
	// OverpayCap caps the overpayment in PurchasePhase: a negative value
	// (-1, set by NewPlayer) means unlimited (all leftover coins, the
	// pre-existing behaviour); >=0 caps the overpaid amount at that many
	// coins, so 0 means never overpay. Note a zero-value Player{} literal
	// therefore means cap 0 ("never overpay"), not unlimited — game/sim
	// code constructs players via NewPlayer.
	OverpayCap int
	// Projects holds the IDs of project landscape cards this player has
	// bought (each at most once; see HasProject). Projects are not cards
	// gained into the deck: buying one appends here and fires its
	// ProjectEffect once.
	Projects []string
	// SunTokens is this player's sun-token count, accumulated via
	// AdvanceSun. Tokens are not spent or reset when a prophecy
	// activates; plug-in prophecies encode their own conditions via
	// SunCost thresholds.
	SunTokens int
	// FirstActionPlayedID (Wave 6) is the ID of the first Action card
	// played this turn via PlayActionFromHand (or a shadow-from-deck
	// play), or "" before any such play. It is set BEFORE WatchPlay
	// watchers fire (Citadel pattern: the watcher checks whether the
	// just-played card is the first action) and reset at Turn start
	// and in cleanup. Night plays and Capitalism buy-phase plays do
	// not set it (see WatchPlayEffect in card.go).
	FirstActionPlayedID string
	// Nocturne State flags (Wave 6): Deluded/Envious are independent
	// state-things a player can hold simultaneously (set them via
	// GainState); Miserable/TwiceMiserable are the misery states
	// (TwiceMiserable implies Miserable semantics — VP prefers the
	// Twice penalty); LostInTheWoods is only read by plug-in effects
	// (Fool) this wave. Engine read sites: Deluded shortens the
	// cleanup draw to 3 while still held at cleanup, Envious discounts
	// Silver/Gold treasure plays by $1 per copy,
	// Miserable/TwiceMiserable subtract VP in VP(). Wave 7 buy-phase
	// returns: Deluded is returned at PurchasePhase entry (blocking
	// Action buys that phase) and Envious at endOfBuyPhase — the drawn
	// Deluded hand correctly happens at the END of the gaining turn,
	// before the next buy phase returns the state.
	Deluded        bool
	Envious        bool
	Miserable      bool
	TwiceMiserable bool
	LostInTheWoods bool
	// LandmarkTokens (Wave 6) holds this player's per-landmark token
	// counts (landmark ID -> count), lazily initialized by
	// AddLandmarkToken (see landscapes.go). Nil means no tokens.
	LandmarkTokens  map[string]int
	CostReduction   int
	NextTurnCards   int
	NextTurnActions int
	NextTurnBuys    int
	NextTurnCoins   int
	Priorities      *PlayerPriorities
	Rng             *rand.Rand
}

func NewPlayer(name string, p *PlayerPriorities, rng *rand.Rand) *Player {
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	return &Player{Hand: map[string]int{}, Cards: map[string]int{}, Name: name, Priorities: p, Rng: rng, JourneyFaceUp: true, OverpayCap: -1}
}

func (p *Player) addToDiscard(cardID string, n int) {
	for i := 0; i < n; i++ {
		p.Discard = append(p.Discard, cardID)
		p.GainedThisTurn = append(p.GainedThisTurn, cardID)
	}
	p.Cards[cardID] += n
}

func (p *Player) Initialize(k *Kingdom) error {
	if !p.Gain(k, "copper", 7) {
		return errors.New("player.Initialize.FailedToGainCopper")
	}
	// Estates are not taken from the supply
	p.addToDiscard("estate", 3)
	p.Cleanup()
	return nil
}

func (p *Player) shuffle() {
	p.Deck = append(p.Deck, p.Discard...)
	p.Discard = nil
	p.Rng.Shuffle(len(p.Deck), func(i, j int) { p.Deck[i], p.Deck[j] = p.Deck[j], p.Deck[i] })
	// Shadow cards go face-down to the bottom of the deck (stable
	// partition: relative order within each group is preserved). Unknown
	// IDs are treated as non-shadow and never panic.
	var others, shadows []string
	for _, cardID := range p.Deck {
		if IsCard(cardID) && MustCard(cardID).HasType(CardTypeShadow) {
			shadows = append(shadows, cardID)
		} else {
			others = append(others, cardID)
		}
	}
	p.Deck = append(others, shadows...)
	// Wave 3: owned Projects' OnShuffleEffects run after the shuffle and
	// Shadow partition (Star Chart pattern). opponent is nil and
	// kingdom is lastKingdom (nil outside Turn-driven play); see
	// fireOnShuffleProjectEffects in landscapes.go.
	p.fireOnShuffleProjectEffects()
	// Wave 7: traited cards' TraitShuffleEffects (Fated) run after the
	// Project shuffle step, once per distinct traited pile ID now in
	// the deck; the effect moves one copy itself (top/bottom).
	p.fireTraitShuffleEffects()
}

func (p *Player) Draw(n int) {
	for n > 0 {
		if len(p.Deck) == 0 {
			if len(p.Discard) == 0 {
				return
			}
			p.shuffle()
		}
		card := p.Deck[0]
		p.Deck = p.Deck[1:]
		p.Hand[card]++
		n--
	}
}

func (p *Player) Gain(k *Kingdom, cardID string, n int) bool {
	return p.gainInternal(k, cardID, n, nil)
}

// gainInternal is Gain with an explicit opponent for the OnGainEffect
// hook. Standalone Gain passes nil (documented); PurchasePhase passes the
// real opponent.
func (p *Player) gainInternal(k *Kingdom, cardID string, n int, opponent *Player) bool {
	if !k.RemoveFromSupply(cardID, n) {
		return false
	}
	p.addToDiscard(cardID, n)
	fireOnGain(k, p, opponent, cardID, n)
	// Wave 3: observer watchers fire after the gained card's own
	// OnGainEffect (once per unique watcher per gain call; see
	// observers.go). Suppressed while a hook is firing (hookDepth).
	fireWatchGain(k, p, opponent, cardID)
	// Wave 6: the gained pile's trait (if any) fires last, once per
	// gained copy, guarded like the other hooks (see supply.go).
	fireTraitGain(k, p, opponent, cardID, n)
	return true
}

// Cleanup runs turn cleanup with no opponent/kingdom context (hook
// implementations for CleanupEffect receive nil for both; see cleanup).
func (p *Player) Cleanup() {
	p.cleanup(nil, nil)
}

// cleanup is Cleanup with opponent/kingdom context for CleanupEffect.
// Turn calls this with the real opponent and kingdom.
//
// Wave-3 order (see docs/mechanics-hooks.md):
//  1. Traveller exchange on the live CardsInPlay.
//  2. CleanupEffects for the non-retained in-play copies, with
//     GainedThisTurn/BoughtThisTurn still intact. DurationMat snapshot
//     counts decide retention (exactly n of m >= n copies are retained
//     and skip their CleanupEffect); DurationMat itself is unchanged
//     here. Effects iterate a snapshot but may mutate the LIVE
//     CardsInPlay/Hand/Deck/Discard (e.g. remove their own copy to
//     topdeck/exile/trash it) — those mutations are honoured below.
//  3. Reset GainedThisTurn/BoughtThisTurn to nil.
//     3b. (Wave 7) TraitCleanupHandEffects for traited hand copies
//     (Friendly/Patient), once per copy, BEFORE the hand discard — a
//     copy an effect moves out of Hand (topdeck/set-aside) survives.
//  4. Discard the live Hand, then discard the LIVE CardsInPlay remainder
//     minus the retained copies. A copy removed/topdecked/exiled by a
//     CleanupEffect therefore does not also land in the discard pile.
//     The copies discarded from play here are collected in order.
//  5. Draw 5 and reset Actions/Buys/Coins/MerchantBonus/CostReduction
//     and NoBuyThisTurn (the no-buy flag belongs to the ending turn;
//     PendingNoBuy for a queued extra turn is untouched).
//     5b. (Wave 7) TraitPostDrawEffects for the step-4 copies (Tireless
//     topdecking happens AFTER the draw, per its FAQ; the effect
//     finds its copy in the discard pile).
//
// The hand discard does not fire OnDiscardEffect, as before.
func (p *Player) cleanup(opponent *Player, kingdom *Kingdom) {
	// Traveller exchange, before CardsInPlay are discarded below. Each
	// traveller in play is exchanged for the next traveller: ownership
	// (Cards) moves from the old to the new card and the entry in
	// CardsInPlay is replaced, so the upgraded card reaches Discard
	// exactly once via the normal CardsInPlay discard. champion and
	// teacher are terminal (no entry as a key) and are not exchanged.
	// This is a plain string-map lookup: no MustCard call is made, so
	// unregistered IDs in CardsInPlay cannot panic here.
	travellerExchange := map[string]string{
		"page":            "treasure_hunter",
		"peasant":         "soldier",
		"soldier":         "fugitive",
		"fugitive":        "disciple",
		"disciple":        "teacher",
		"treasure_hunter": "warrior",
		"warrior":         "hero",
		"hero":            "champion",
	}
	for i, cardID := range p.CardsInPlay {
		next, ok := travellerExchange[cardID]
		if !ok {
			continue
		}
		if p.Cards != nil {
			p.Cards[cardID]--
			p.Cards[next]++
		}
		p.CardsInPlay[i] = next
	}
	// DurationMat retention counts (snapshot before CleanupEffects, so
	// effects modifying DurationMat do not change this cleanup's
	// retention). fireKeep decides which snapshot copies skip their
	// CleanupEffect; keep is preserved for the live remainder below.
	keep := map[string]int{}
	for _, cardID := range p.DurationMat {
		keep[cardID]++
	}
	fireKeep := map[string]int{}
	for cardID, count := range keep {
		fireKeep[cardID] = count
	}
	inPlay := append([]string(nil), p.CardsInPlay...)
	for _, cardID := range inPlay {
		if fireKeep[cardID] > 0 {
			fireKeep[cardID]--
			continue
		}
		if IsCard(cardID) {
			if fn := MustCard(cardID).CleanupEffect; fn != nil {
				fn(p, opponent, kingdom)
			}
		}
	}
	// Tracking resets only AFTER CleanupEffects, so Hermit-style
	// "bought/gained nothing this turn" checks work inside the hook.
	// Every Cleanup resets them (Initialize's fresh player included:
	// its gains are recorded, no CleanupEffects run, tracking cleared).
	p.GainedThisTurn = nil
	p.BoughtThisTurn = nil
	// Wave 7 step 3b: TraitCleanupHandEffects (Friendly/Patient) run
	// now — after CleanupEffects and the tracking reset above, before
	// the hand discard. Per traited hand copy (snapshot); effects may
	// move their copy out of Hand so it survives step 4. A nil kingdom
	// (public Cleanup()) fires nothing.
	p.fireTraitCleanupHandEffects(opponent, kingdom)
	// Discard the live hand (copies an effect moved into/out of Hand are
	// honoured), then the live in-play remainder minus retained copies.
	for cardID, count := range p.Hand {
		for i := 0; i < count; i++ {
			p.Discard = append(p.Discard, cardID)
		}
	}
	p.Hand = map[string]int{}
	var retained []string
	// Wave 7 TraitPostDrawEffect snapshot: the copies discarded from
	// play in this step (discard order). Retained copies and copies a
	// CleanupEffect already moved out of play are excluded.
	var discardedFromPlay []string
	for _, cardID := range p.CardsInPlay {
		if keep[cardID] > 0 {
			keep[cardID]--
			retained = append(retained, cardID)
			continue
		}
		p.Discard = append(p.Discard, cardID)
		discardedFromPlay = append(discardedFromPlay, cardID)
	}
	p.CardsInPlay = retained
	// Wave 6 (Deluded state): a Deluded player draws only 3 cards in
	// cleanup instead of 5. Wave 7: the flag is normally returned at
	// the next PurchasePhase entry (see there), so this draw-3 only
	// applies when Deluded is still held at cleanup — i.e. gained
	// after this turn's buy phase (or on the opponent's turn before
	// this turn's buy phase has returned it ... see PurchasePhase:
	// the hand drawn here at the END of the gaining turn is the one
	// played next turn, whose buy phase then returns Deluded).
	drawCount := 5
	if p.Deluded {
		drawCount = 3
	}
	p.Draw(drawCount)
	// Wave 7 step 5b: TraitPostDrawEffects (Tireless) fire AFTER the
	// cleanup draw, once per copy discarded from play above.
	fireTraitPostDrawEffects(p, opponent, kingdom, discardedFromPlay)
	p.Actions = 1
	p.Buys = 1
	p.Coins = 0
	p.MerchantBonus = 0
	p.CostReduction = 0
	// Wave 6: first-action tracking belongs to the ending turn.
	p.FirstActionPlayedID = ""
	// The no-buy flag applies to the turn that just ended.
	p.NoBuyThisTurn = false
}

func (p *Player) PlayTreasureFromHand(cardID string, n int) bool {
	return p.playTreasureFromHand(cardID, n, nil, nil)
}

// playTreasureFromHand is PlayTreasureFromHand with opponent/kingdom
// context for PlayTreasureFull. PlayTreasures threads the real values;
// direct PlayTreasureFromHand calls pass nil for both.
func (p *Player) playTreasureFromHand(cardID string, n int, opponent *Player, kingdom *Kingdom) bool {
	card := MustCard(cardID)
	if !card.HasType(CardTypeTreasure) || p.Hand[cardID] < n {
		return false
	}
	if card.PlayTreasureFull != nil {
		card.PlayTreasureFull(p, opponent, kingdom, n)
	} else if card.PlayTreasure != nil {
		card.PlayTreasure(p, n)
	}
	if cardID == "silver" && n > 0 && p.MerchantBonus > 0 {
		p.Coins += p.MerchantBonus
		p.MerchantBonus = 0
	}
	// Wave 6 (Envious state): each Silver/Gold copy played gives $1
	// less (floor $0 total coins, never negative from this alone).
	// Other treasures (Copper, Platinum, Capital, ...) are unaffected.
	// Applies in playTreasureFromHand only — Capitalism plays of
	// Action cards are not Silver/Gold plays.
	if p.Envious && n > 0 && (cardID == "silver" || cardID == "gold") {
		p.Coins -= n
		if p.Coins < 0 {
			p.Coins = 0
		}
	}
	p.Hand[cardID] -= n
	for i := 0; i < n; i++ {
		p.CardsInPlay = append(p.CardsInPlay, cardID)
	}
	return true
}

func (p *Player) PlayActionFromHand(cardID string, opponent *Player, kingdom *Kingdom) bool {
	card := MustCard(cardID)
	if p.Actions < 1 || !card.HasType(CardTypeAction) || p.Hand[cardID] < 1 {
		return false
	}
	if card.PlayAction != nil {
		card.PlayAction(p, opponent, kingdom)
	}
	p.Actions--
	p.Hand[cardID]--
	p.CardsInPlay = append(p.CardsInPlay, cardID)
	// Wave 6: record the first action, fire play watchers, then the
	// reserve step (see noteActionPlayed). Watchers include the
	// owner's Projects zone (Citadel) and see the updated
	// FirstActionPlayedID.
	p.noteActionPlayed(cardID, opponent, kingdom)
	// Reserve cards on the Tavern mat may trigger after any action play.
	p.CallReserve("after_action", opponent, kingdom)
	return true
}

// noteActionPlayed is the Wave-6 post-play bookkeeping shared by
// PlayActionFromHand and shadow-from-deck plays, in this order:
//  1. if no action has been recorded yet this turn, record cardID in
//     FirstActionPlayedID (before watchers fire, so a watcher such as
//     Citadel can tell this play is the turn's first);
//  2. fire WatchPlay watchers (observers.go; hookDepth-guarded);
//  3. (Wave 7) fire the played pile's TraitPlayEffect, if traited
//     (Inspiring/Reckless extend this play's instructions here).
//
// The caller then runs CallReserve("after_action"). Night plays and
// Capitalism buy-phase plays deliberately do not call this.
func (p *Player) noteActionPlayed(cardID string, opponent *Player, kingdom *Kingdom) {
	if p.FirstActionPlayedID == "" {
		p.FirstActionPlayedID = cardID
	}
	fireWatchPlay(kingdom, p, opponent, cardID)
	fireTraitPlayEffect(p, opponent, kingdom, cardID)
}

func (p *Player) ActionPhase(opponent *Player, kingdom *Kingdom) {
	for p.Actions >= 1 {
		played := false
		for _, priority := range p.Priorities.ActionPlayPriority {
			if p.Hand[priority.CardID] >= 1 && priority.Condition(p, opponent, kingdom) {
				if p.PlayActionFromHand(priority.CardID, opponent, kingdom) {
					played = true
					break
				}
			}
		}
		if played {
			continue
		}
		// No hand action was playable: a Shadow action on top of the deck
		// may be played (see tryPlayShadowFromDeck).
		if p.tryPlayShadowFromDeck(opponent, kingdom) {
			continue
		}
		break
	}
}

// tryPlayShadowFromDeck plays the deck's top card if it is a Shadow Action
// and some ActionPlayPriority entry for that ID has a true Condition
// (a matching priority entry is required; with no matching entry the card
// is not played). Each successful play consumes one deck card and one
// Action, so the ActionPhase loop is naturally bounded.
func (p *Player) tryPlayShadowFromDeck(opponent *Player, kingdom *Kingdom) bool {
	if p.Actions < 1 || len(p.Deck) == 0 {
		return false
	}
	top := p.Deck[0]
	if !IsCard(top) {
		return false
	}
	card := MustCard(top)
	if !card.HasType(CardTypeShadow) || !card.HasType(CardTypeAction) {
		return false
	}
	allowed := false
	for _, priority := range p.Priorities.ActionPlayPriority {
		if priority.CardID == top && priority.Condition(p, opponent, kingdom) {
			allowed = true
			break
		}
	}
	if !allowed {
		return false
	}
	p.Deck = p.Deck[1:]
	p.Actions--
	p.CardsInPlay = append(p.CardsInPlay, top)
	if card.PlayAction != nil {
		card.PlayAction(p, opponent, kingdom)
	}
	// Wave 6: a shadow play is an Action-phase play like any other:
	// record/fire play watchers exactly as PlayActionFromHand does.
	p.noteActionPlayed(top, opponent, kingdom)
	p.CallReserve("after_action", opponent, kingdom)
	return true
}

// CallReserve invokes the ReserveEffect of every distinct TavernMat entry
// snapshot with the given trigger ("turn_start" / "after_action"). Entries
// whose cards are unknown or have no ReserveEffect are skipped. Effects
// may modify TavernMat (typically removing their own copy); CallReserve
// does not auto-remove anything and iterates a snapshot.
func (p *Player) CallReserve(trigger string, opponent *Player, kingdom *Kingdom) {
	snapshot := append([]string(nil), p.TavernMat...)
	for _, cardID := range snapshot {
		if !IsCard(cardID) {
			continue
		}
		if fn := MustCard(cardID).ReserveEffect; fn != nil {
			fn(p, opponent, kingdom, trigger)
		}
	}
}

// PlayNightFromHand plays one Night card from hand: it requires the Night
// type, consumes no Action, moves the card hand -> CardsInPlay, and calls
// the card's PlayAction effect if set (mirroring PlayActionFromHand's
// effect-then-move order). It does not trigger CallReserve("after_action")
// (that hook is for actions only). Unknown IDs return false instead of
// panicking, so priority scans can probe safely.
func (p *Player) PlayNightFromHand(cardID string, opponent *Player, kingdom *Kingdom) bool {
	if !IsCard(cardID) {
		return false
	}
	card := MustCard(cardID)
	if !card.HasType(CardTypeNight) || p.Hand[cardID] < 1 {
		return false
	}
	if card.PlayAction != nil {
		card.PlayAction(p, opponent, kingdom)
	}
	p.Hand[cardID]--
	p.CardsInPlay = append(p.CardsInPlay, cardID)
	return true
}

// NightPhase plays Night cards from hand, repeating until no priority
// entry plays. It uses NightPlayPriority if non-empty; otherwise it falls
// back to the ActionPlayPriority entries whose cards are Night type
// (compatibility for strategies that list Night cards as actions).
func (p *Player) NightPhase(opponent *Player, kingdom *Kingdom) {
	if p.Priorities == nil {
		return
	}
	priorities := p.Priorities.NightPlayPriority
	if len(priorities) == 0 {
		for _, priority := range p.Priorities.ActionPlayPriority {
			if IsCard(priority.CardID) && MustCard(priority.CardID).HasType(CardTypeNight) {
				priorities = append(priorities, priority)
			}
		}
	}
	for {
		played := false
		for _, priority := range priorities {
			if p.Hand[priority.CardID] >= 1 && priority.Condition(p, opponent, kingdom) {
				if p.PlayNightFromHand(priority.CardID, opponent, kingdom) {
					played = true
					break
				}
			}
		}
		if !played {
			break
		}
	}
}

// playAsTreasure plays n copies of cardID "as a Treasure" for the
// Capitalism project (Wave 6): it bypasses the Treasure-type check in
// playTreasureFromHand, moves the copies hand -> in play, and invokes
// the card's PlayAction once per copy (that effect is where the
// printed +$ comes from; there is no extra treasure-coin bonus, and
// no Action is consumed). It requires HasCoinInText and an owned
// "capitalism" project, an Action card that is not already a
// Treasure, and n copies in hand; otherwise it returns false without
// mutating anything. Capitalism plays do not fire WatchPlay watchers
// and do not set FirstActionPlayedID (they are buy-phase plays, not
// Action-phase plays; see docs/mechanics-hooks.md Wave 6).
func (p *Player) playAsTreasure(cardID string, n int, opponent *Player, kingdom *Kingdom) bool {
	if p == nil || n <= 0 || !IsCard(cardID) {
		return false
	}
	card := MustCard(cardID)
	if !card.HasCoinInText || card.HasType(CardTypeTreasure) || !card.HasType(CardTypeAction) {
		return false
	}
	if !p.HasProject("capitalism") || p.Hand[cardID] < n {
		return false
	}
	for i := 0; i < n; i++ {
		if card.PlayAction != nil {
			card.PlayAction(p, opponent, kingdom)
		}
	}
	p.Hand[cardID] -= n
	for i := 0; i < n; i++ {
		p.CardsInPlay = append(p.CardsInPlay, cardID)
	}
	return true
}

func (p *Player) PlayTreasures(opponent *Player, kingdom *Kingdom) {
	// Nil-Priorities guard (Wave 6): the treasure-priority loop needs
	// priorities, but the Capitalism step below only needs
	// HasProject/HasCoinInText, so a nil-Priorities player can still
	// play Capitalism actions instead of panicking.
	if p.Priorities != nil {
		for _, priority := range p.Priorities.TreasurePlayPriority {
			n := p.Hand[priority.CardID]
			if n > 0 && priority.Condition(p, opponent, kingdom) {
				_ = p.playTreasureFromHand(priority.CardID, n, opponent, kingdom)
			}
		}
	}
	// Wave 6 (Capitalism project): after the normal treasures, play
	// every Action card in hand whose text has a +$ amount
	// (HasCoinInText) as a Treasure, alphabetically by card ID
	// (SortedHandIDs over a snapshot), every copy, at no Action cost.
	// Cards drawn into hand by an earlier Capitalism play are not in
	// the snapshot and wait for the next buy phase.
	if p.HasProject("capitalism") {
		for _, cardID := range SortedHandIDs(p) {
			if !IsCard(cardID) {
				continue
			}
			card := MustCard(cardID)
			if !card.HasCoinInText || card.HasType(CardTypeTreasure) || !card.HasType(CardTypeAction) {
				continue
			}
			if n := p.Hand[cardID]; n > 0 {
				_ = p.playAsTreasure(cardID, n, opponent, kingdom)
			}
		}
	}
}

// endOfBuyPhase is the Wave-3 end-of-buy step: owned Projects'
// EndOfBuyEffects, then CallReserve("end_of_buy", ...) (Wine Merchant).
// It runs exactly once per PurchasePhase call, on every exit path
// (debt-blocked, no-buy, nil priorities, and normal completion) — the
// buy phase still ends even when nothing could be bought.
func (p *Player) endOfBuyPhase(opponent *Player, kingdom *Kingdom) {
	p.fireEndOfBuyProjectEffects(opponent, kingdom)
	p.CallReserve("end_of_buy", opponent, kingdom)
	// Wave 7 (Envious state return): Envious is returned at the end of
	// the buy phase. Clearing here (endOfBuyPhase runs exactly once
	// per PurchasePhase on every exit path) rather than at
	// PurchasePhase entry is deliberate: in this engine's phase model
	// PlayTreasures runs BEFORE PurchasePhase, and treasures played
	// this turn — including Silver/Gold plays through
	// playTreasureFromHand during the buy phase itself — must still
	// be discounted. The printed "return at Buy-phase start, affects
	// the rest of the turn" window maps to [PlayTreasures ..
	// endOfBuyPhase] here; a treasure played after the buy phase
	// (e.g. via a later effect) is undiscounted, an accepted
	// phase-model deviation (see docs/mechanics-hooks.md Wave 7).
	if p.Envious {
		p.Envious = false
	}
}

func (p *Player) PurchasePhase(opponent *Player, kingdom *Kingdom) {
	// Wave 7 (Deluded state return): Deluded is returned at the START
	// of the buy phase and blocks buying Action cards for the rest of
	// this PurchasePhase. Capture + clear immediately at entry, so
	// the flag is returned even on the debt-blocked / no-buy /
	// nil-priorities exits below (their buy loop never runs, so the
	// restriction simply has nothing to block that phase). The local
	// deludedActive (not the cleared field) gates the card-buy loop.
	// Landscape buys (Events/Projects) are not Action cards and are
	// unaffected. Gaining Actions (as opposed to buying) is unaffected.
	deludedActive := p.Deluded
	if deludedActive {
		p.Deluded = false
	}
	// Pay off Debt with coins on hand before buying anything.
	for p.Debt > 0 && p.Coins > 0 {
		p.Debt--
		p.Coins--
	}
	// Spend Coffers at the start of the buy phase.
	p.Coins += p.Coffers
	p.Coffers = 0
	// Wave 3: favor spending right after the coffers conversion (before
	// the debt/no-buy returns below, so it is not a "buy"). One favor
	// per ally landscape with a FavorEffect, once per PurchasePhase;
	// see spendFavorEffects in landscapes.go.
	p.spendFavorEffects(opponent, kingdom)
	if p.Debt > 0 {
		p.endOfBuyPhase(opponent, kingdom)
		return
	}
	// Wave 3: NoBuyThisTurn (e.g. a Mission extra turn) blocks every
	// card/event/project buy. Debt payment and coffers above still
	// happened, favor spending above still happened (spending a favor
	// is not buying), and the end-of-buy step still fires. The flag is
	// cleared by cleanup at the end of this turn.
	if p.NoBuyThisTurn {
		p.endOfBuyPhase(opponent, kingdom)
		return
	}
	if p.Priorities == nil {
		p.endOfBuyPhase(opponent, kingdom)
		return
	}
	for p.Buys > 0 {
		// A previous buy this phase may have incurred Debt; pay it
		// (with any remaining coins) before any further buy.
		for p.Debt > 0 && p.Coins > 0 {
			p.Debt--
			p.Coins--
		}
		if p.Debt > 0 {
			break
		}
		purchased := false
		for _, priority := range p.Priorities.BuyPriority {
			card := MustCard(priority.CardID)
			// Wave 7 (Deluded): while deludedActive, Action cards
			// cannot be BOUGHT this phase (treasures/victory cards
			// and landscape buys are unaffected; gains are not buys).
			if deludedActive && card.HasType(CardTypeAction) {
				continue
			}
			// Wave 6: trait-adjusted cost first, then the player's
			// CostReduction, floored at 0. Potion/Debt costs below are
			// untouched by traits (coin cost only).
			cost := kingdom.EffectiveCost(priority.CardID) - p.CostReduction
			if cost < 0 {
				cost = 0
			}
			if kingdom.PileAvailable(priority.CardID) && cost <= p.Coins && card.PotionCost <= p.Potions && priority.Condition(p, opponent, kingdom) {
				p.Coins -= cost
				p.Potions -= card.PotionCost
				p.Buys--
				_ = p.gainInternal(kingdom, priority.CardID, 1, opponent)
				if card.DebtCost > 0 {
					p.Debt += card.DebtCost
				}
				p.BoughtThisTurn = append(p.BoughtThisTurn, priority.CardID)
				// Merchant Guild: one Coffers token per copy in play, per buy.
				merchantGuilds := 0
				for _, inPlay := range p.CardsInPlay {
					if inPlay == "merchant_guild" {
						merchantGuilds++
					}
				}
				p.Coffers += merchantGuilds
				if card.OverpayEffect != nil {
					// Heuristic: overpaying spends ALL coins left
					// after paying the base cost, capped at
					// p.OverpayCap when OverpayCap >= 0
					// (negative, e.g. -1 from NewPlayer, means
					// unlimited; 0 means overpay nothing). The
					// OverpayEffect is still called with the
					// computed amount, including 0, preserving
					// the existing hook contract (effects such
					// as Stonemason guard overpaid <= 0).
					overpaid := p.Coins
					if p.OverpayCap >= 0 && overpaid > p.OverpayCap {
						overpaid = p.OverpayCap
					}
					p.Coins -= overpaid
					card.OverpayEffect(p, opponent, kingdom, overpaid)
				}
				// OnBuyEffect fires after the buy's gain and overpay.
				fireOnBuy(kingdom, p, opponent, priority.CardID, priority.CardID)
				// Wave 3: buy watchers fire after OnBuyEffect (the gain
				// watcher already fired inside gainInternal above).
				fireWatchBuy(kingdom, p, opponent, priority.CardID)
				// Wave 6: the bought pile's trait (if any) fires
				// alongside OnBuyEffect, after it and the buy watchers.
				// (TraitGainEffect already fired inside gainInternal.)
				fireTraitBuy(kingdom, p, opponent, priority.CardID)
				purchased = true
				break
			}
		}
		if !purchased {
			break
		}
	}
	// Landscape buys, after the card-buy loop above, once per
	// PurchasePhase call: (a) Events via EventBuyPriority, then
	// (b) Projects via ProjectBuyPriority. The debt check at the top of
	// this function applies to landscapes too: if Debt > 0 after paying
	// what coins can pay, this function returned before any buying, so
	// no events or projects are bought either.
	//
	// Shared conditions for both: the card must be registered and must
	// be one of this game's landscapes (kingdom.IsLandscape), the
	// priority Condition must hold (a nil Condition counts as true),
	// Buys > 0, and Coins >= the card's raw Cost. Landscape costs are
	// NEVER reduced by CostReduction (and potion/debt costs do not
	// apply). Each successful landscape buy spends 1 Buy and its cost
	// in coins. Events/projects are not cards gained, so they are NOT
	// appended to BoughtThisTurn or GainedThisTurn and no Merchant
	// Guild coffers are earned for them. No hookDepth guard is used
	// for EventEffect/ProjectEffect. (The nil-Priorities guard now sits
	// at the top of PurchasePhase, next to the debt/no-buy returns, so
	// every exit runs the end-of-buy step exactly once.)
	landscapeCondition := func(priority CardCondition) bool {
		return priority.Condition == nil || priority.Condition(p, opponent, kingdom)
	}
	// (a) Events: at most once per event ID per PurchasePhase (tracked
	// in boughtEvents, a fresh local set per call, so the same event may
	// be bought again next turn). Re-scan the priorities after each buy,
	// like the card loop, while buys remain.
	boughtEvents := map[string]bool{}
	for p.Buys > 0 {
		purchased := false
		for _, priority := range p.Priorities.EventBuyPriority {
			cardID := priority.CardID
			if boughtEvents[cardID] || !IsCard(cardID) || !kingdom.IsLandscape(cardID) {
				continue
			}
			card := MustCard(cardID)
			if p.Coins < card.Cost || !landscapeCondition(priority) {
				continue
			}
			p.Coins -= card.Cost
			p.Buys--
			boughtEvents[cardID] = true
			if card.EventEffect != nil {
				card.EventEffect(p, opponent, kingdom)
			}
			purchased = true
			break
		}
		if !purchased {
			break
		}
	}
	// (b) Projects: same pattern, but a project is unique per player —
	// skip IDs already owned (HasProject), so a bought project blocks
	// repeats both within this phase and in later phases. On a buy the
	// ID is appended to p.Projects and ProjectEffect fires once; the
	// project's ongoing part is checked via HasProject by other
	// effects/hooks, not called per event here.
	for p.Buys > 0 {
		purchased := false
		for _, priority := range p.Priorities.ProjectBuyPriority {
			cardID := priority.CardID
			if p.HasProject(cardID) || !IsCard(cardID) || !kingdom.IsLandscape(cardID) {
				continue
			}
			card := MustCard(cardID)
			if p.Coins < card.Cost || !landscapeCondition(priority) {
				continue
			}
			p.Coins -= card.Cost
			p.Buys--
			p.Projects = append(p.Projects, cardID)
			if card.ProjectEffect != nil {
				card.ProjectEffect(p, opponent, kingdom)
			}
			purchased = true
			break
		}
		if !purchased {
			break
		}
	}
	// Wave 3: end-of-buy step (owned Projects' EndOfBuyEffects, then
	// CallReserve("end_of_buy")) — exactly once per PurchasePhase call.
	p.endOfBuyPhase(opponent, kingdom)
}

func (p *Player) TrashCardFromHand(kingdom *Kingdom, cardID string, n int) bool {
	return p.trashCardFromHand(kingdom, cardID, n, nil)
}

// trashCardFromHand is TrashCardFromHand with an explicit opponent for the
// OnTrashEffect hook. Standalone TrashCardFromHand passes nil (documented);
// TrashUpToNCardsInHand passes the real opponent. The hook fires once per
// copy after the trash succeeds; direct kingdom.AddTrash calls do not fire
// it. Wave 3: trash watchers fire after OnTrashEffect (this central
// hand path is the only trash path that fires watchers; there is no
// central non-hand trash helper, and direct kingdom.AddTrash calls in
// card files bypass watchers exactly as they bypass OnTrashEffect).
func (p *Player) trashCardFromHand(kingdom *Kingdom, cardID string, n int, opponent *Player) bool {
	if p.Hand[cardID] < n || p.Cards[cardID] < n {
		return false
	}
	p.Hand[cardID] -= n
	p.Cards[cardID] -= n
	kingdom.AddTrash(cardID, n)
	fireOnTrash(kingdom, p, opponent, cardID, n)
	fireWatchTrash(kingdom, p, opponent, cardID)
	return true
}

func (p *Player) DiscardCardFromHand(cardID string, n int) bool {
	return p.discardCardFromHand(cardID, n, nil, nil)
}

// discardCardFromHand is DiscardCardFromHand with opponent/kingdom context
// for the OnDiscardEffect hook (fired once per copy after the discard).
// The public helper has neither parameter, so it passes nil for both;
// discardDownTo threads the real values through.
func (p *Player) discardCardFromHand(cardID string, n int, opponent *Player, kingdom *Kingdom) bool {
	if p.Hand[cardID] < n {
		return false
	}
	p.Hand[cardID] -= n
	for i := 0; i < n; i++ {
		p.Discard = append(p.Discard, cardID)
	}
	fireOnDiscard(kingdom, p, opponent, cardID, n)
	// Wave 6: discard watchers fire after OnDiscardEffect (once per
	// discard call, like the other watchers; see observers.go).
	fireWatchDiscard(kingdom, p, opponent, cardID)
	return true
}

func (p *Player) GainToHand(k *Kingdom, cardID string, n int) bool {
	if !k.RemoveFromSupply(cardID, n) {
		return false
	}
	p.Cards[cardID] += n
	p.Hand[cardID] += n
	for i := 0; i < n; i++ {
		p.GainedThisTurn = append(p.GainedThisTurn, cardID)
	}
	fireOnGain(k, p, nil, cardID, n)
	// Wave 3: standalone path has no opponent, so only the gainer's own
	// zones are scanned as watchers (other == owner; see observers.go).
	fireWatchGain(k, p, nil, cardID)
	fireTraitGain(k, p, nil, cardID, n)
	return true
}

func (p *Player) GainToTopDeck(k *Kingdom, cardID string, n int) bool {
	if !k.RemoveFromSupply(cardID, n) {
		return false
	}
	p.Cards[cardID] += n
	for i := 0; i < n; i++ {
		p.Deck = append([]string{cardID}, p.Deck...)
		p.GainedThisTurn = append(p.GainedThisTurn, cardID)
	}
	fireOnGain(k, p, nil, cardID, n)
	fireWatchGain(k, p, nil, cardID)
	fireTraitGain(k, p, nil, cardID, n)
	return true
}

// ExileFromHand moves one copy of cardID from Hand to the Exile mat.
// Ownership (Cards) is unchanged: the card is still owned, just exiled.
func (p *Player) ExileFromHand(cardID string) bool {
	if p.Hand[cardID] < 1 {
		return false
	}
	p.Hand[cardID]--
	p.Exile = append(p.Exile, cardID)
	return true
}

// SetAsideFromHand moves one copy of cardID from Hand to the SetAside
// zone (Gear/Archive/Crypt/Haven-style duration storage). Ownership
// (Cards) is unchanged: the card is still owned, just set aside until a
// later effect (usually TakeFromSetAside) returns it. Returns false if
// the card is not in hand. Unlike Exile, SetAside is dedicated storage
// for cards expected to come back; nothing in Cleanup touches it.
func (p *Player) SetAsideFromHand(cardID string) bool {
	if p.Hand[cardID] < 1 {
		return false
	}
	p.Hand[cardID]--
	p.SetAside = append(p.SetAside, cardID)
	return true
}

// TakeFromSetAside moves one copy of cardID from SetAside back to Hand.
// Ownership (Cards) is unchanged. Returns false if the card is not set
// aside.
func (p *Player) TakeFromSetAside(cardID string) bool {
	for i, id := range p.SetAside {
		if id != cardID {
			continue
		}
		p.SetAside = append(p.SetAside[:i], p.SetAside[i+1:]...)
		if p.Hand == nil {
			p.Hand = map[string]int{}
		}
		p.Hand[cardID]++
		return true
	}
	return false
}

// GainToExile gains n copies of cardID from the supply directly to Exile.
func (p *Player) GainToExile(k *Kingdom, cardID string, n int) bool {
	if !k.RemoveFromSupply(cardID, n) {
		return false
	}
	p.Cards[cardID] += n
	for i := 0; i < n; i++ {
		p.Exile = append(p.Exile, cardID)
		p.GainedThisTurn = append(p.GainedThisTurn, cardID)
	}
	fireOnGain(k, p, nil, cardID, n)
	fireWatchGain(k, p, nil, cardID)
	fireTraitGain(k, p, nil, cardID, n)
	return true
}

func (p *Player) TopDeckFromHand(cardID string, n int) bool {
	if p.Hand[cardID] < n {
		return false
	}
	p.Hand[cardID] -= n
	for i := 0; i < n; i++ {
		p.Deck = append([]string{cardID}, p.Deck...)
	}
	return true
}

func (p *Player) RemoveTopDeck() (string, bool) {
	if len(p.Deck) == 0 {
		p.shuffle()
	}
	if len(p.Deck) == 0 {
		return "", false
	}
	cardID := p.Deck[0]
	p.Deck = p.Deck[1:]
	return cardID, true
}

func (p *Player) DiscardHand() {
	// Snapshot and clear the hand first so OnDiscardEffect hooks observe
	// the post-discard hand. The hook fires once per copy with nil
	// opponent/kingdom (this helper has no such parameters).
	hand := p.Hand
	p.Hand = map[string]int{}
	for cardID, n := range hand {
		for i := 0; i < n; i++ {
			p.Discard = append(p.Discard, cardID)
		}
		fireOnDiscard(nil, p, nil, cardID, n)
		// Wave 6: discard watchers fire once per distinct card ID
		// (one watch event per ID, like the other watchers). This
		// helper has no opponent, so only p's own zones are scanned;
		// the kingdom is lastKingdom (recorded at Turn start, nil
		// outside Turn-driven play — nil dispatches nothing).
		fireWatchDiscard(p.lastKingdom, p, nil, cardID)
	}
}

func (p *Player) chooseTrashFromHand(opponent *Player, kingdom *Kingdom, beneficial bool) string {
	var ordered []CardCondition
	if beneficial {
		ordered = p.Priorities.BeneficialTrashPriority
		if len(ordered) == 0 {
			ordered = p.Priorities.TrashPriority
		}
	} else {
		ordered = p.Priorities.MandatoryTrashPriority
		if len(ordered) == 0 {
			ordered = p.Priorities.TrashPriority
		}
	}
	for _, priority := range ordered {
		if p.Hand[priority.CardID] > 0 && priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}
	// Fallback (no priority matched): trash the weakest card first —
	// Curse, then Victory cards, then Copper, then lowest printed cost
	// (alphabetical tie-break for determinism). Previously this returned
	// an arbitrary map-iteration card, which could trash Provinces/Golds
	// and stall games indefinitely (see RunGame turn cap).
	best := ""
	bestScore := 1 << 30
	for cardID, count := range p.Hand {
		if count <= 0 || !IsCard(cardID) {
			continue
		}
		card := MustCard(cardID)
		score := card.Cost * 10
		switch {
		case cardID == "curse":
			score -= 1000
		case card.HasType(CardTypeVictory):
			score -= 100
		case cardID == "copper":
			score -= 50
		}
		if score < bestScore || (score == bestScore && cardID < best) {
			best, bestScore = cardID, score
		}
	}
	return best
}

func (p *Player) chooseBuyUpToCost(opponent *Player, kingdom *Kingdom, maxCost int, treasureOnly bool) string {
	for _, priority := range p.Priorities.BuyPriority {
		card := MustCard(priority.CardID)
		// Wave 6: "up to cost" compares against the trait-adjusted
		// EffectiveCost, like PurchasePhase (gaining is not buying, so
		// no CostReduction is applied here — as before).
		if !kingdom.PileAvailable(priority.CardID) || kingdom.EffectiveCost(priority.CardID) > maxCost {
			continue
		}
		// Gaining a card is not buying it: effects that gain up to a cost
		// never require or pay potion/debt, so skip such cards entirely.
		if card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if treasureOnly && !card.HasType(CardTypeTreasure) {
			continue
		}
		if priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}
	return ""
}

func (p *Player) TrashUpToNCardsInHand(opponent *Player, kingdom *Kingdom, n int) {
	for n > 0 {
		trashed := false
		cardID := p.chooseTrashFromHand(opponent, kingdom, true)
		if cardID != "" && p.trashCardFromHand(kingdom, cardID, 1, opponent) {
			n--
			trashed = true
		}
		if !trashed {
			break
		}
	}
}

func (p *Player) Turn(opponent *Player, kingdom *Kingdom) {
	// Record the kingdom association first, so any shuffle during this
	// turn (NextTurnCards draw, cleanup draw) can pass it to
	// OnShuffleEffects (see shuffle / fireOnShuffleProjectEffects).
	p.lastKingdom = kingdom
	p.TurnNumber++
	// Wave 6: first-action tracking resets at Turn start as a safety
	// net (cleanup already cleared it at the end of the last turn).
	p.FirstActionPlayedID = ""
	if p.NextTurnCards > 0 {
		p.Draw(p.NextTurnCards)
		p.NextTurnCards = 0
	}
	p.Actions += p.NextTurnActions
	p.Buys += p.NextTurnBuys
	p.Coins += p.NextTurnCoins
	p.NextTurnActions = 0
	p.NextTurnBuys = 0
	p.NextTurnCoins = 0
	// Villagers are spent at the start of the turn (converted to Actions).
	p.Actions += p.Villagers
	p.Villagers = 0
	// Duration cards kept on the Duration mat resolve now: once per
	// DurationMat entry, over a snapshot (effects may modify the mat,
	// including removing their own entry). This runs before the Action
	// phase; a card only appears here if an effect put it on the mat when
	// it was played.
	durationSnapshot := append([]string(nil), p.DurationMat...)
	for _, cardID := range durationSnapshot {
		if !IsCard(cardID) {
			continue
		}
		if fn := MustCard(cardID).DurationEffect; fn != nil {
			fn(p, opponent, kingdom)
		}
	}
	// Wave 3: landscape turn-start step — owned Projects' then activated
	// prophecies' TurnStartEffects — after DurationEffects and before
	// CallReserve("turn_start")/the Action phase (see landscapes.go).
	p.fireTurnStartLandscapeEffects(opponent, kingdom)
	// Wave 7: traited hand cards' TraitTurnStartHandEffects (Shy),
	// once per traited copy in hand — after DurationEffects and the
	// landscape turn-start step, before CallReserve("turn_start").
	p.fireTraitTurnStartHandEffects(opponent, kingdom)
	p.CallReserve("turn_start", opponent, kingdom)
	// Game logging (see gamelog.go): snapshot after all turn-start
	// steps above (NextTurn* bonuses, Villagers, DurationEffects,
	// landscape + trait turn-start effects, Reserve turn_start) and
	// before any action decision, so HandSize/Actions/Coins reflect
	// the state the player actually faces. No-op when snapshotHook
	// is nil (plain RunGame); reads + map copies only, no RNG.
	p.emitSnapshot("turn_start", kingdom)
	p.ActionPhase(opponent, kingdom)
	p.PlayTreasures(opponent, kingdom)
	p.PurchasePhase(opponent, kingdom)
	p.NightPhase(opponent, kingdom)
	p.cleanup(opponent, kingdom)
}

func (p *Player) VP() int {
	total := p.VPTokens
	for cardID, qty := range p.Cards {
		card := MustCard(cardID)
		if card.Points != nil {
			total += card.Points(p) * qty
		}
	}
	// Wave 6 (Miserable / Twice Miserable states): -$2 VP, or -$4 VP
	// once Twice Miserable (the Twice penalty supersedes, it does not
	// stack with the single penalty).
	if p.TwiceMiserable {
		total -= 4
	} else if p.Miserable {
		total -= 2
	}
	return total
}

// GainState gives p the named Nocturne State (Wave 6) by setting its
// flag. State IDs are matched case-insensitively:
//
//   - "deluded"          sets Deluded
//   - "envious"          sets Envious
//   - "miserable"        sets Miserable; gaining it while already
//     Miserable instead upgrades to Twice Miserable (both flags set;
//     VP() applies only the -$4)
//   - "twice_miserable"  sets both Miserable and TwiceMiserable
//   - "lost_in_the_woods" sets LostInTheWoods
//
// States are independent: gaining one never clears another (a player
// can be Deluded and Envious at once), except that misery upgrades as
// above. Unknown IDs and a nil player are no-ops. Clearing: since
// Wave 7 the engine itself returns Deluded at PurchasePhase entry
// and Envious at endOfBuyPhase; other clearing/replacing (e.g. when
// a Hex's effect ends) remains the plug-in's job via the fields.
func (p *Player) GainState(stateID string) {
	if p == nil {
		return
	}
	switch normalizeSetupID(stateID) {
	case "deluded":
		p.Deluded = true
	case "envious":
		p.Envious = true
	case "miserable":
		if p.Miserable {
			p.TwiceMiserable = true
		}
		p.Miserable = true
	case "twice_miserable":
		p.Miserable = true
		p.TwiceMiserable = true
	case "lost_in_the_woods":
		p.LostInTheWoods = true
	}
}

// HasProject reports whether p owns the project with the given ID
// (Projects holds each bought project at most once; see PurchasePhase).
func (p *Player) HasProject(id string) bool {
	for _, projectID := range p.Projects {
		if projectID == id {
			return true
		}
	}
	return false
}

// LandmarkVP is p's end-game VP from landmarks: the sum of LandmarkScore
// over the kingdom's landscapes (kingdom.Landscapes). Unregistered IDs
// in Landscapes are skipped and a nil LandmarkScore contributes 0; only
// landmark cards are expected to set LandmarkScore. A nil kingdom has
// no landscapes and scores 0.
func (p *Player) LandmarkVP(opponent *Player, kingdom *Kingdom) int {
	if kingdom == nil {
		return 0
	}
	total := 0
	for _, cardID := range kingdom.Landscapes {
		if !IsCard(cardID) {
			continue
		}
		if fn := MustCard(cardID).LandmarkScore; fn != nil {
			total += fn(p, opponent, kingdom)
		}
	}
	return total
}

// VPWithKingdom is p's total end-game VP including landmarks:
// VP() + LandmarkVP(opponent, kingdom). It is identical to VP() when
// the game has no landscapes (RunGame uses this for its final
// comparison).
func (p *Player) VPWithKingdom(opponent *Player, kingdom *Kingdom) int {
	return p.VP() + p.LandmarkVP(opponent, kingdom)
}

// AdvanceSun adds n sun tokens to p (SunTokens += n), then activates
// every prophecy landscape in this kingdom that is not already in
// Kingdom.ActivatedProphecies, has SunCost > 0, and whose SunCost is
// <= p.SunTokens: the prophecy ID is appended to ActivatedProphecies
// first (so it can never fire twice for this kingdom, even if its
// effect calls AdvanceSun again), then its ProphecyEffect fires once
// with p as owner. SunTokens are not spent or reset by activation;
// plug-in prophecies encode their own conditions via SunCost
// thresholds. A nil kingdom just accumulates tokens. Landscapes are
// visited in kingdom.Landscapes order.
func (p *Player) AdvanceSun(opponent *Player, kingdom *Kingdom, n int) {
	p.SunTokens += n
	if kingdom == nil {
		return
	}
	for _, cardID := range kingdom.Landscapes {
		if !IsCard(cardID) {
			continue
		}
		activated := false
		for _, activatedID := range kingdom.ActivatedProphecies {
			if activatedID == cardID {
				activated = true
				break
			}
		}
		if activated {
			continue
		}
		card := MustCard(cardID)
		if !card.HasType(CardTypeProphecy) || card.SunCost <= 0 || p.SunTokens < card.SunCost {
			continue
		}
		kingdom.ActivatedProphecies = append(kingdom.ActivatedProphecies, cardID)
		if card.ProphecyEffect != nil {
			card.ProphecyEffect(p, opponent, kingdom)
		}
	}
}

func (p *Player) TotalCoinInDeck() int {
	total := 0
	for cardID, qty := range p.Cards {
		card := MustCard(cardID)
		if card.HasType(CardTypeTreasure) {
			total += card.Coin * qty
		}
	}
	return total
}
