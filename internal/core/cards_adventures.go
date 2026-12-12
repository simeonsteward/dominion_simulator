package core

import "sort"

// Dominion: Adventures (30 Kingdom cards + 8 Traveller stages + 19 Events).
//
// Events are registered below as Card{Types: Event, EventEffect: ...}
// (costs/texts wiki-verified per event). Nothing is added to any game's
// landscapes here (no AddLandscape in init; game setup does that later),
// and the supply auto-add skips Event piles.
//
// Remaining omissions / approximations (documented per card below):
//   - Landscape/token system: the +1 Action/Card/Buy/Coin, -2 Cost,
//     Trashing, Estate and Messenger tokens are not implemented (no
//     per-player token state in the shared API; only unrelated
//     VPTokens/SunTokens exist), and the -1 Card token (Relic, Raid,
//     Borrow) and -1 Coin token (Bridge Troll, Ball) are likewise
//     omitted; no token fields are faked. Token-moving Events (Ferry,
//     Lost Arts, Pathfinding, Plan, Training, Inheritance) are therefore
//     no-op EventEffects. Mission, by contrast, is now implementable via
//     the Wave-3 extra-turn fields (ExtraTurns + PendingNoBuy). The
//     Journey token IS implemented as Player.JourneyFaceUp (starts face
//     up; Ranger/Giant/Pilgrimage flip it).
//   - Duration: on-play part in PlayAction plus an own-ID append to
//     DurationMat; start-of-next-turn part in DurationEffect, which removes
//     ONE copy of itself from DurationMat (Hireling/Champion never remove).
//     Gear now uses the real SetAside zone (SetAsideFromHand in PlayAction,
//     PopSetAside loop in DurationEffect). Haunted Woods / Swamp Hag
//     opponent-buy triggers use WatchBuyEffect from DurationMat.
//     Champion's per-original-Action +1 Action remains omitted (no
//     ActionPhase hook). Caravan Guard's Reaction is implemented via
//     WatchPlayEffect (Wave 6) from Hand: see its comment for the
//     documented off-turn +1 Action deviation.
//   - Reserve (wiki-verified per card; dominionstrategy.miraheze.org):
//     the generic Reserve rule is that calling a card MOVES it from the
//     Tavern mat into play, and it is discarded during Clean-up of the
//     turn it is called -- i.e. every callable Reserve LEAVES the mat on
//     call (Coin of the Realm, Ratcatcher, Guide, Duplicate,
//     Transmogrify, Royal Carriage, Teacher). This engine abstracts that
//     as removing one own TavernMat copy in the call effect (the played
//     copy already reached the discard pile at the play turn's Cleanup,
//     so no second discard append is made, except Wine Merchant below).
//     The two non-called exceptions: Distant Lands never leaves the mat
//     (no call, worth 4 VP if still there at game end), and Wine Merchant
//     is not "called" into play -- at end of Buy phase with >=$2 unspent
//     it goes straight from the mat to the discard pile (implemented via
//     ReserveEffect trigger "end_of_buy", removing the mat copy and
//     appending to Discard). Duplicate's on-gain call is WatchGainEffect
//     (no CallReserve trigger exists for gains), removing one mat copy
//     (wiki: "discarded during the Clean-up of the turn you call it").
//     Teacher's call would likewise leave the mat, but the token system
//     is absent, so no ReserveEffect is invented: documented omission,
//     TavernMat append only (the mat entry therefore stays).
//     Wave-5 choice policy: every Reserve call implemented below is
//     gated by MayDo(cardID, ..., default true); a deny means the card
//     is NOT called, so it stays on the Tavern mat for a later call
//     (the TavernMat removal below it is skipped, not just the effect).
//   - Traveller exchange (page -> treasure_hunter -> warrior -> hero ->
//     champion; peasant -> soldier -> fugitive -> disciple -> teacher) is
//     handled by the coordinator's Cleanup; the cards below only implement
//     their play effects on top of the Traveller type.
//   - On-gain: Port and Lost City use OnGainEffect (fires when the owner
//     gains a copy of that card by any Gain* path, including via effects,
//     not only by buying -- acceptable documented bound; the engine's
//     hookDepth guard suppresses the nested on-gain). Messenger uses BOTH
//     OnGainEffect (wiki-faithful: "when this [Messenger] is the first
//     card you gain in your Buy phase", which is where the opponent
//     reference for the copy gain exists) and a WatchGainEffect in-play
//     watcher with the prescribed BoughtThisTurn heuristic -- see the
//     Messenger comment for the timing/signature limitations.
//   - Treasures use PlayTreasureFull (opponent/kingdom available) where the
//     effect needs them: Treasure Trove gains, Coin of the Realm's Tavern
//     append, Relic's (omitted) token attack.
//   - HasCoinInText (Wave 6 / Capitalism): set inline on the 13 Action
//     cards whose local wiki module text.en contains a +$ amount
//     (|+[N]| or the split |+|[N] form, including per-X scaling and
//     next-turn Duration amounts; bare [N] cost references and -[N]
//     token/cost amounts do not count). The exact ID list is pinned by
//     TestAdventuresHasCoinInTextList. Treasures and Events are not
//     flagged (Capitalism's play-as-Treasure path only consumes the
//     flag on non-Treasure Actions).

func init() {
	registerAdventuresCards()
}

func registerAdventuresCards() {
	// --- $2 ---
	// Coin of the Realm: Treasure worth $1. Reserve: put on Tavern mat.
	// Call (after playing an Action): +2 Actions. ReserveEffect answers
	// "after_action" only, removes one own copy from TavernMat, and grants
	// +2 Actions. Wave-5: gated by MayDo("coin_of_the_realm", default
	// true); a deny leaves the Coin on the mat and grants nothing.
	// Reserve consumption (wiki-verified): when called, the Coin moves
	// from the mat into play (it does NOT produce $1 that turn, only the
	// +2 Actions) and is discarded that turn -- so it LEAVES the mat on
	// call. Engine abstraction: TavernMat removal only (see file header).
	RegisterCard(&Card{ID: "coin_of_the_realm", Name: "Coin of the Realm", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeReserve), Coin: 1,
		PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
			owner.Coins += quantity
			for i := 0; i < quantity; i++ {
				owner.TavernMat = append(owner.TavernMat, "coin_of_the_realm")
			}
		},
		ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
			if trigger != "after_action" {
				return
			}
			if !owner.MayDo("coin_of_the_realm", opponent, kingdom, true) {
				return
			}
			owner.Actions += 2
			owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "coin_of_the_realm")
		}})

	// Page: +1 Card, +1 Action. Exchange into Treasure Hunter at Cleanup
	// (coordinator). Traveller.
	RegisterCard(&Card{ID: "page", Name: "Page", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeTraveller), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
	}})

	// Peasant: +1 Buy, +$1. Exchange into Soldier at Cleanup (coordinator).
	// Traveller.
	RegisterCard(&Card{ID: "peasant", Name: "Peasant", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeTraveller), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 1
	}})

	// Ratcatcher: +1 Card, +1 Action. Reserve: put on Tavern mat.
	// Call (start of turn): trash a card from your hand. ReserveEffect
	// answers "turn_start" only and removes one own copy. Wave-5: the
	// call itself is gated by MayDo("ratcatcher", default true); a deny
	// trashes nothing and leaves Ratcatcher on the mat. The trash pick
	// stays priority-driven (TrashPriority / weakest-card helper).
	// Reserve consumption (wiki-verified): calling moves Ratcatcher from
	// the mat into play and it is discarded that turn -- it LEAVES the
	// mat on call, even if no card could be trashed (generic Reserve
	// rule: a card may be called even if doing so would have no effect).
	RegisterCard(&Card{ID: "ratcatcher", Name: "Ratcatcher", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeReserve), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.TavernMat = append(owner.TavernMat, "ratcatcher")
	}, ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
		if trigger != "turn_start" {
			return
		}
		if !owner.MayDo("ratcatcher", opponent, kingdom, true) {
			return
		}
		if kingdom != nil {
			if trashID := adventuresPickTrash(owner, opponent, kingdom); trashID != "" {
				_ = owner.TrashCardFromHand(kingdom, trashID, 1)
			}
		}
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "ratcatcher")
	}})

	// Raze: +1 Action. Trash this or a card from your hand. Look at a
	// number of cards from the top of your deck equal to the cost of the
	// trashed card; put one into your hand and discard the rest.
	// Trashing the Raze itself is approximated away: the engine moves the
	// played card hand -> in-play AFTER PlayAction, so self-trashing here
	// would be undone/double-counted. Heuristic: trash a Curse/Estate/
	// Copper if held, else the highest-cost other hand card.
	RegisterCard(&Card{ID: "raze", Name: "Raze", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trashID := ""
		for _, pref := range []string{"curse", "estate", "copper"} {
			if owner.Hand[pref] > 0 {
				trashID = pref
				break
			}
		}
		if trashID == "" {
			bestCost := -1
			for id, n := range owner.Hand {
				if n <= 0 || id == "raze" {
					continue
				}
				if c := MustCard(id).Cost; c > bestCost || (c == bestCost && id < trashID) {
					bestCost = c
					trashID = id
				}
			}
		}
		look := 0
		if trashID != "" && owner.TrashCardFromHand(kingdom, trashID, 1) {
			look = MustCard(trashID).Cost
		}
		if look == 0 {
			return
		}
		revealed := revealTopNCards(owner, look)
		if len(revealed) == 0 {
			return
		}
		owner.Hand[revealed[0]]++
		owner.Discard = append(owner.Discard, revealed[1:]...)
		_ = opponent
	}})

	// --- $3 ---
	// Amulet: Now and at the start of your next turn, choose one: +$1; or
	// trash a card from your hand; or gain a Silver. Wave-5: the choice
	// is ChooseMode("amulet", ...) with modes "trash" / "coins" /
	// "silver"; the default (no ModePriority entry) is the legacy
	// heuristic -- trash when the trash pick is a Curse/Estate, else
	// +$1 (the Silver branch is never the default). Both the now-branch
	// (PlayAction) and the next-turn branch (DurationEffect) consult
	// the same "amulet" key via adventuresAmuletChoice; conditions are
	// re-evaluated at each decision point, so a strategy may pick
	// different modes now vs next turn as the state changes. The
	// next-turn repeat is DurationEffect on DurationMat (removes one copy).
	RegisterCard(&Card{ID: "amulet", Name: "Amulet", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		adventuresAmuletChoice(owner, opponent, kingdom)
		owner.DurationMat = append(owner.DurationMat, "amulet")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		adventuresAmuletChoice(owner, opponent, kingdom)
		RemoveDurationEntry(owner, "amulet")
	}})

	// Caravan Guard: +1 Card, +1 Action. At the start of your next turn,
	// +$1 (DurationEffect, removes one copy). Reaction: "When another
	// player plays an Attack card, you may first play this from your
	// hand" (wiki-verified), implemented via WatchPlayEffect (Wave 6:
	// fires from PlayActionFromHand/shadow plays after
	// FirstActionPlayedID is set; zones include Hand; owner is the
	// watcher, other is the actor). The watcher must hold a copy in
	// Hand and not be the actor, the played card must be an Attack,
	// and the play is gated by MayDo("caravan_guard", other, kingdom,
	// true) queried on the watcher: a deny leaves the copy in hand.
	// The reaction plays the copy free-from-hand WITHOUT
	// PlayActionFromHand (which would consume an Action the watcher
	// may not have on another player's turn, and re-enter watch
	// dispatch): Hand--, append to CardsInPlay, then invoke PlayAction
	// directly (+1 Card/+1 Action now; PlayAction's DurationMat append
	// makes DurationEffect pay the +$1 at the watcher's next turn
	// start as usual). Documented deviation: PlayAction grants
	// Actions++ even when reacted on an opponent's turn; in real rules
	// (wiki FAQ) +1 Action off-turn does nothing and does not carry
	// over, but here Actions are only reset (=1) in the owner's own
	// Cleanup, so the granted Action persists into the owner's next
	// turn (beneficial vs. real rules). Observer dedup/hookDepth also
	// bound this to one reaction copy per Attack play in this engine.
	RegisterCard(&Card{ID: "caravan_guard", Name: "Caravan Guard", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeReaction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.DurationMat = append(owner.DurationMat, "caravan_guard")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 1
		RemoveDurationEntry(owner, "caravan_guard")
	}, WatchPlayEffect: func(owner, actor, _ *Player, kingdom *Kingdom, playedID string) {
		if owner == nil || actor == nil || kingdom == nil || owner == actor {
			return
		}
		if !IsCard(playedID) || !MustCard(playedID).HasType(CardTypeAttack) {
			return
		}
		if owner.Hand["caravan_guard"] <= 0 {
			return
		}
		if !owner.MayDo("caravan_guard", actor, kingdom, true) {
			return
		}
		owner.Hand["caravan_guard"]--
		owner.CardsInPlay = append(owner.CardsInPlay, "caravan_guard")
		if card := MustCard("caravan_guard"); card.PlayAction != nil {
			card.PlayAction(owner, actor, kingdom)
		}
	}})

	// Dungeon: +1 Action. Now and at the start of your next turn: draw 2
	// cards, then discard 2 cards (DurationEffect repeats it next turn
	// and removes one copy).
	RegisterCard(&Card{ID: "dungeon", Name: "Dungeon", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		adventuresDungeonEffect(owner, opponent, kingdom)
		owner.DurationMat = append(owner.DurationMat, "dungeon")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		adventuresDungeonEffect(owner, opponent, kingdom)
		RemoveDurationEntry(owner, "dungeon")
	}})

	// Gear: +2 Cards. Set aside up to 2 cards from your hand face down; at
	// the start of your next turn, put them into your hand. Wave-3
	// remodel with the real SetAside zone: PlayAction draws 2, then sets
	// aside up to 2 hand cards (heuristic: the discard-choice pick via
	// chooseDiscardCard, so the bot sets aside what it would discard,
	// keeping the rest for this turn), and appends to DurationMat.
	// DurationEffect returns the set-aside cards to hand via a
	// PopSetAside loop, then removes one own DurationMat copy.
	// Bound: SetAside is a single per-player zone with no per-Gear-copy
	// partition, so with multiple Gears the first DurationEffect returns
	// all set-aside cards; each mat entry is still removed in turn.
	RegisterCard(&Card{ID: "gear", Name: "Gear", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		for i := 0; i < 2 && owner.Priorities != nil; i++ {
			pick := chooseDiscardCard(owner, opponent, kingdom, false)
			if pick == "" || !owner.SetAsideFromHand(pick) {
				break
			}
		}
		owner.DurationMat = append(owner.DurationMat, "gear")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		for len(owner.SetAside) > 0 {
			id, ok := PopSetAside(owner, nil)
			if !ok {
				break
			}
			if owner.Hand == nil {
				owner.Hand = map[string]int{}
			}
			owner.Hand[id]++
		}
		RemoveDurationEntry(owner, "gear")
	}})

	// Guide: +1 Card, +1 Action. Reserve: put on Tavern mat.
	// Call (start of turn): discard your hand and draw 5. ReserveEffect
	// answers "turn_start" only and removes one own copy, even with an
	// empty hand. Wave-5: gated by MayDo("guide", default true); a deny
	// discards/draws nothing and leaves Guide on the mat.
	// Reserve consumption (wiki-verified): calling moves Guide from the
	// mat into play, discarded that turn -- it LEAVES the mat on call.
	RegisterCard(&Card{ID: "guide", Name: "Guide", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeReserve), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.TavernMat = append(owner.TavernMat, "guide")
	}, ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
		if trigger != "turn_start" {
			return
		}
		if !owner.MayDo("guide", opponent, kingdom, true) {
			return
		}
		owner.DiscardHand()
		owner.Draw(5)
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "guide")
	}})

	// --- $4 ---
	// Duplicate: no on-play bonus. Reserve: put on Tavern mat.
	// Call (when you gain a card costing up to $6): gain a copy of it.
	// Implemented as WatchGainEffect (Wave 3; there is no CallReserve
	// trigger string for gains): the watcher is found in TavernMat
	// (also scanned: CardsInPlay/DurationMat/Hand/Projects -- the
	// TavernMat guard below keeps only real mat copies eligible), the
	// actor must be the watcher itself ("when YOU gain"), the gained
	// card must cost <=$6 with no Potion/Debt in its cost (wiki
	// clarifications), and the gain-copy call is gated by
	// MayDo("duplicate", default true) queried on the watcher/owner
	// (the deciding player; owner == actor here): a deny gains no copy
	// and leaves Duplicate on the mat for a later gain. It then gains
	// a copy via Gain when allowed. Bounds: observer dedup fires once per watcher per gain
	// event even with several Duplicates on the mat (real rules allow
	// calling several for several copies), and the engine hookDepth
	// guard suppresses nested watch/on-gain firings from the copy gain,
	// so chains cannot recurse.
	// Reserve consumption (wiki-verified): "Duplicate is discarded during
	// the Clean-up of the turn you call it" and the generic Reserve rule
	// (called cards move into play, discarded that turn) -- so it LEAVES
	// the Tavern mat on call. The copy is removed BEFORE the Gain, and
	// removed even if the Gain fails (empty pile): a Reserve card may be
	// called even if doing so would have no effect. Engine abstraction:
	// TavernMat removal only, mirroring the other Reserve calls (no
	// CardsInPlay/Discard append; see file header).
	RegisterCard(&Card{ID: "duplicate", Name: "Duplicate", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReserve), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.TavernMat = append(owner.TavernMat, "duplicate")
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || kingdom == nil || other == nil || owner != other {
			return
		}
		if !IsCard(gainedID) || !adventuresOnTavernMat(owner, "duplicate") {
			return
		}
		gained := MustCard(gainedID)
		if gained.PotionCost > 0 || gained.DebtCost > 0 || gained.Cost > 6 {
			return
		}
		if !owner.MayDo("duplicate", other, kingdom, true) {
			return
		}
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "duplicate")
		_ = owner.Gain(kingdom, gainedID, 1)
	}})

	// Magpie: +1 Card, +1 Action. Reveal the top card of your deck. If
	// it's a Treasure, put it into your hand. If it's an Action or Victory
	// card, gain a Magpie. (Both can happen, e.g. Harem.) Otherwise leave
	// it on top of your deck.
	RegisterCard(&Card{ID: "magpie", Name: "Magpie", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		revealed, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		card := MustCard(revealed)
		isTreasure := card.HasType(CardTypeTreasure)
		isActionOrVictory := card.HasType(CardTypeAction) || card.HasType(CardTypeVictory)
		if isTreasure {
			owner.Hand[revealed]++
		}
		if isActionOrVictory {
			_ = owner.Gain(kingdom, "magpie", 1)
		}
		if !isTreasure {
			// Leave/return it on top of the deck.
			owner.Deck = append([]string{revealed}, owner.Deck...)
		}
	}})

	// Messenger: +1 Buy, +$2. You may put your deck into your discard pile
	// (heuristic: always take it, like Chancellor).
	// On-gain part, wiki text (2022 errata): "When this is the first card
	// you gain in your Buy phase, gain a card costing up to $4, and each
	// other player gains a copy of it" -- i.e. the trigger is GAINING A
	// MESSENGER (by buying it or gaining it another way in the Buy
	// phase; gaining it on another player's turn does nothing), not
	// playing a Messenger and then buying something else. Two hooks are
	// therefore set, sharing adventuresMessengerResolve:
	//   - OnGainEffect (primary, wiki-faithful): fires when a Messenger
	//     itself is gained, and its opponent parameter (real opponent on
	//     the PurchasePhase buy path) is the reference the copy gain for
	//     the opponent needs. First-Buy-phase-gain heuristic (documented
	//     imperfect -- the engine has no phase flag in this hook): fire
	//     only when BoughtThisTurn is still empty (PurchasePhase appends
	//     the current buy to BoughtThisTurn AFTER gainInternal returns,
	//     so empty-at-OnGain proxies "first buy this PurchasePhase"),
	//     the last GainedThisTurn entry is this Messenger, and it is the
	//     only Messenger gained this turn (prevents the per-copy OnGain
	//     loop from double-firing on a Gain(n>1) call). Action-phase
	//     gains of a Messenger also satisfy this and fire spuriously;
	//     gains after an earlier buy this phase are missed.
	//   - WatchGainEffect (in-play watcher, prescribed heuristic): a
	//     Messenger still in CardsInPlay (played earlier this turn)
	//     watches the owner's gains; fires when BoughtThisTurn is
	//     non-empty and gainedID equals its last element, for gains
	//     other than a Messenger itself (that case is the OnGainEffect
	//     path above, avoiding a double resolution). Documented
	//     imperfections: in PurchasePhase the current buy is appended to
	//     BoughtThisTurn only after gainInternal (and thus this watch)
	//     has fired, so a first buy of a differently named card misses,
	//     while a repeat buy of the same card can fire on the second
	//     buy; and the watch signature passes only watcher + actor
	//     (observers.go), so when watcher == actor there is no reference
	//     to the non-actor opponent -- this path resolves with a nil
	//     opponent and only the actor gains the <=$4 copy. The
	//     opponent-copy resolution lives in the OnGainEffect path.
	// The <=$4 pick is heuristic via ChooseGainUpToCost (BuyPriority
	// first). Gains made inside either hook have nested On*/Watch*
	// firings suppressed by hookDepth, so a pick of Messenger itself
	// does not recurse.
	RegisterCard(&Card{ID: "messenger", Name: "Messenger", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 2
		if len(owner.Deck) > 0 {
			owner.Discard = append(owner.Discard, owner.Deck...)
			owner.Deck = nil
		}
	}, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil || kingdom == nil || len(owner.BoughtThisTurn) > 0 {
			return
		}
		if len(owner.GainedThisTurn) == 0 || owner.GainedThisTurn[len(owner.GainedThisTurn)-1] != "messenger" {
			return
		}
		messengersGained := 0
		for _, id := range owner.GainedThisTurn {
			if id == "messenger" {
				messengersGained++
			}
		}
		if messengersGained != 1 {
			return
		}
		adventuresMessengerResolve(owner, opponent, kingdom)
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || kingdom == nil || owner != other {
			return
		}
		if gainedID == "messenger" {
			return // gaining a Messenger itself is the OnGainEffect path
		}
		if len(owner.BoughtThisTurn) == 0 || owner.BoughtThisTurn[len(owner.BoughtThisTurn)-1] != gainedID {
			return
		}
		adventuresMessengerResolve(owner, nil, kingdom)
	}})

	// Miser: Choose one: put a Copper from your hand onto your Tavern mat;
	// or +$1 per Copper on your Tavern mat. Wave-5: the choice is
	// ChooseMode("miser", ...) with modes "mat" (put a Copper from hand
	// onto the Tavern mat) and "coins" (+$1 per Copper on the mat; also
	// the fallback for unknown modes). The default (no ModePriority
	// entry) is the legacy heuristic: build the mat while Coppers are
	// held (one per play), otherwise take the coins; a "mat" choice
	// with no Copper in hand likewise falls back to the coins. Moving a
	// Copper to the mat only decrements Hand and appends to TavernMat;
	// Cards is unchanged (mat Coppers still count as owned).
	RegisterCard(&Card{ID: "miser", Name: "Miser", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		defaultMode := "coins"
		if owner.Hand["copper"] > 0 {
			defaultMode = "mat"
		}
		if owner.ChooseMode("miser", opponent, kingdom, defaultMode) == "mat" && owner.Hand["copper"] > 0 {
			owner.Hand["copper"]--
			owner.TavernMat = append(owner.TavernMat, "copper")
			return
		}
		coppers := 0
		for _, id := range owner.TavernMat {
			if id == "copper" {
				coppers++
			}
		}
		owner.Coins += coppers
	}})

	// Port: +1 Card, +2 Actions. On-gain part (gain another Port) via
	// OnGainEffect: fires once per Port gained through any Gain* path
	// (buying or gaining via effects -- documented bound); the nested
	// gain's own OnGainEffect is suppressed by the engine hookDepth guard,
	// so this terminates with exactly one extra Port.
	RegisterCard(&Card{ID: "port", Name: "Port", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		_ = owner.Gain(kingdom, "port", 1)
	}})

	// Ranger: +1 Buy. Turn your Journey token over (it starts face up).
	// Then if it's face up, +5 Cards.
	RegisterCard(&Card{ID: "ranger", Name: "Ranger", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.JourneyFaceUp = !owner.JourneyFaceUp
		if owner.JourneyFaceUp {
			owner.Draw(5)
		}
	}})

	// Transmogrify: +1 Action. Reserve: put on Tavern mat.
	// Call (start of turn): trash a card from your hand and gain a card to
	// your hand costing up to $1 more than it. ReserveEffect answers
	// "turn_start" only and removes one own copy; Wave-5: the call is
	// gated by MayDo("transmogrify", default true) -- a deny trashes/
	// gains nothing and leaves Transmogrify on the mat. Trash pick stays
	// priority-driven (TrashPriority/weakest helper, gain pick via
	// BuyPriority/fallback scan; potion/debt cards are skipped by the
	// gain helpers).
	// Reserve consumption (wiki-verified): calling moves Transmogrify
	// from the mat into play, discarded that turn -- it LEAVES the mat
	// on call (and gains nothing if no card was trashed).
	RegisterCard(&Card{ID: "transmogrify", Name: "Transmogrify", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReserve), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.TavernMat = append(owner.TavernMat, "transmogrify")
	}, ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
		if trigger != "turn_start" {
			return
		}
		if !owner.MayDo("transmogrify", opponent, kingdom, true) {
			return
		}
		trashedCost := -1
		if kingdom != nil {
			if trashID := adventuresPickTrash(owner, opponent, kingdom); trashID != "" && owner.TrashCardFromHand(kingdom, trashID, 1) {
				trashedCost = MustCard(trashID).Cost
			}
		}
		if trashedCost >= 0 {
			_ = GainUpToCost(owner, opponent, kingdom, trashedCost+1, GainOptions{}, GainToHandDest)
		}
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "transmogrify")
	}})

	// --- $5 ---
	// Artificer: +1 Card, +1 Action, +$1. Discard any number of cards. You
	// may gain a card on top of your deck costing exactly $1 per card
	// discarded. Heuristic: discard up to 3 cards (chooseDiscardCard),
	// then gain the exact-cost card if such a pile exists.
	RegisterCard(&Card{ID: "artificer", Name: "Artificer", Cost: 5, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
		discarded := 0
		for discarded < 3 && discardIfAble(owner, opponent, kingdom) {
			discarded++
		}
		if discarded > 0 {
			if gain := gainByExactCost(kingdom, discarded); gain != "" {
				_ = owner.GainToTopDeck(kingdom, gain, 1)
			}
		}
	}})

	// Bridge Troll: Each other player takes a -1 Coin token (omitted: no
	// token state/fields; the token part is the Attack part and would be
	// guarded by AttackBlocked -- see the guarded no-op block below). On
	// this turn and your next turn, cards cost $1 less. Now and at the
	// start of your next turn: +1 Buy. This turn's reduction is
	// CostReduction+=1 now; Cleanup resets CostReduction at the end of
	// this turn, so DurationEffect re-adds CostReduction+=1 (and +1 Buy)
	// at the start of the next turn, then removes one copy.
	RegisterCard(&Card{ID: "bridge_troll", Name: "Bridge Troll", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDuration), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.CostReduction += 1
		if opponent != nil && !AttackBlocked(opponent) {
			// Each other player takes a -1 Coin token: OMITTED (no token
			// state). This guarded block is where the token would apply.
		}
		owner.DurationMat = append(owner.DurationMat, "bridge_troll")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.CostReduction += 1
		RemoveDurationEntry(owner, "bridge_troll")
	}})

	// Distant Lands: put this on your Tavern mat (no other on-play effect;
	// wiki-verified: there is no way to call it, it stays on the mat the
	// rest of the game -- the one Reserve card that never leaves).
	// Worth 4 VP if on your Tavern mat at the
	// end of the game, otherwise 0. Points heuristic: 4 iff TavernMat
	// contains a distant_lands, else 0. Engine quirk: PlayAction appends
	// to TavernMat, but the engine still moves the card
	// hand -> CardsInPlay -> discard at Cleanup; the TavernMat entry is
	// what scoring checks, so a played Distant Lands keeps its 4 VP.
	RegisterCard(&Card{ID: "distant_lands", Name: "Distant Lands", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeReserve, CardTypeVictory), Points: func(owner *Player) int {
		if adventuresOnTavernMat(owner, "distant_lands") {
			return 4
		}
		return 0
	}, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.TavernMat = append(owner.TavernMat, "distant_lands")
	}})

	// Giant: Turn your Journey token over (it starts face up). Then if
	// it's face down, +$1. If it's face up, +$5, and each other player
	// reveals the top card of their deck, trashing it if it costs from
	// $3 to $6, and otherwise discards it and gains a Curse. Cards with
	// Potion in their cost do not cost $3-$6 for this. The opponent part
	// is AttackBlocked-guarded; the owner's +$5 is not an attack effect.
	RegisterCard(&Card{ID: "giant", Name: "Giant", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.JourneyFaceUp = !owner.JourneyFaceUp
		if !owner.JourneyFaceUp {
			owner.Coins += 1
			return
		}
		owner.Coins += 5
		if AttackBlocked(opponent) {
			return
		}
		revealed, ok := opponent.RemoveTopDeck()
		if !ok {
			_ = opponent.Gain(kingdom, "curse", 1)
			return
		}
		card := MustCard(revealed)
		if card.PotionCost == 0 && card.Cost >= 3 && card.Cost <= 6 {
			kingdom.AddTrash(revealed, 1)
			opponent.Cards[revealed]--
		} else {
			opponent.Discard = append(opponent.Discard, revealed)
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// Haunted Woods: At the start of your next turn, +3 Cards
	// (DurationEffect, removes one copy; no now-part). Until then, when
	// any other player gains a card they bought, they put their hand
	// onto their deck in any order. Implemented via WatchBuyEffect from
	// DurationMat (wiki-verified text; the buyer gaining a card they
	// bought does not trigger on non-buy gains or Event buys, which
	// WatchBuy's PurchasePhase card-buy path does not fire for). The
	// buyer (other) is the actor; the watcher (owner) must differ.
	// Attack part: guarded by AttackBlocked(buyer) at buy-trigger time
	// (real Moat reactions happen when Haunted Woods is played; the
	// engine checks at trigger time -- documented approximation).
	// Heuristic order (real text: any order): buyer hand cards expanded
	// in map-sorted ID order are put on top of the deck (prepended,
	// Deck[0] is top), and the hand is cleared. Cards ownership is
	// unchanged. Multiple copies by one watcher dedup to one firing per
	// buy (observer dedup); real rules would topdeck an already-empty
	// hand on repeats, so the observable result is the same.
	RegisterCard(&Card{ID: "haunted_woods", Name: "Haunted Woods", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "haunted_woods")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(3)
		RemoveDurationEntry(owner, "haunted_woods")
	}, WatchBuyEffect: func(owner, other *Player, kingdom *Kingdom, boughtID string) {
		if owner == nil || other == nil || kingdom == nil || owner == other {
			return
		}
		if AttackBlocked(other) {
			return
		}
		ids := make([]string, 0, len(other.Hand))
		for id, n := range other.Hand {
			if n > 0 {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		var handCards []string
		for _, id := range ids {
			for i := 0; i < other.Hand[id]; i++ {
				handCards = append(handCards, id)
			}
		}
		other.Deck = append(handCards, other.Deck...)
		other.Hand = map[string]int{}
	}})

	// Lost City: +2 Cards, +2 Actions. On-gain part (each other player
	// draws a card when you gain this) via OnGainEffect: the engine's
	// opponent is the other player; fires on any Gain* of a Lost City
	// (including via effects -- documented bound).
	RegisterCard(&Card{ID: "lost_city", Name: "Lost City", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 2
	}, OnGainEffect: func(owner, opponent *Player, _ *Kingdom) {
		if opponent != nil {
			opponent.Draw(1)
		}
		_ = owner
	}})

	// Relic: Treasure worth $2, Attack. Each other player puts a -1 Card
	// token on their deck -- OMITTED (no token state/fields, not faked).
	// PlayTreasureFull gives the $2; the token part is the Attack part
	// and would be AttackBlocked-guarded (guarded no-op block below).
	RegisterCard(&Card{ID: "relic", Name: "Relic", Cost: 5, Types: cardTypes(CardTypeTreasure, CardTypeAttack), Coin: 2, PlayTreasureFull: func(owner, opponent *Player, _ *Kingdom, quantity int) {
		owner.Coins += 2 * quantity
		if opponent != nil && !AttackBlocked(opponent) {
			// -1 Card token on each other player's deck: OMITTED (no
			// token state). This guarded block is where it would apply.
		}
	}})

	// Royal Carriage: +1 Action. Reserve: put on Tavern mat.
	// Call (after you play an Action card, if it's still in play): replay
	// that Action card. ReserveEffect answers "after_action" only: it
	// finds the most recent Action in CardsInPlay excluding
	// royal_carriage itself, removes one own copy from TavernMat, and
	// invokes that Action's PlayAction directly (a direct invocation
	// does not itself re-trigger CallReserve, so no recursion).
	// Wave-5: the call is gated by MayDo("royal_carriage", default
	// true); a deny replays nothing and leaves the copy on the mat.
	// With no target (e.g. just played with nothing before it) the copy
	// likewise stays on the mat.
	// Note the engine also appends a just-played Royal Carriage to
	// CardsInPlay, hence the exclude-itself scan.
	// Reserve consumption (wiki-verified): calling moves Royal Carriage
	// from the mat into play to replay the Action, discarded during the
	// Clean-up of that turn (in real rules it stays in play while a
	// replayed Duration is in play; the engine abstracts the call as
	// TavernMat removal only) -- it LEAVES the mat when called.
	RegisterCard(&Card{ID: "royal_carriage", Name: "Royal Carriage", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeReserve), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.TavernMat = append(owner.TavernMat, "royal_carriage")
	}, ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
		if trigger != "after_action" {
			return
		}
		if !owner.MayDo("royal_carriage", opponent, kingdom, true) {
			return
		}
		target := ""
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			id := owner.CardsInPlay[i]
			if id == "royal_carriage" || !IsCard(id) {
				continue
			}
			if MustCard(id).HasType(CardTypeAction) {
				target = id
				break
			}
		}
		if target == "" || MustCard(target).PlayAction == nil {
			return
		}
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "royal_carriage")
		MustCard(target).PlayAction(owner, opponent, kingdom)
	}})

	// Storyteller: +1 Action. Play up to 3 Treasures from your hand. Then
	// +1 Card, and pay all of your Coins for +1 Card per Coin paid.
	// Heuristic for which Treasures: highest Coin value first (ties by
	// cost, then name). Treasures are played via PlayTreasureFromHand so
	// they land in play and produce Coins exactly as in the Buy phase;
	// all Coins held afterwards (including from earlier this turn) are
	// then spent for cards.
	RegisterCard(&Card{ID: "storyteller", Name: "Storyteller", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		for played := 0; played < 3; played++ {
			bestID := ""
			bestCoin, bestCost := -1, -1
			for id, n := range owner.Hand {
				if n <= 0 {
					continue
				}
				card := MustCard(id)
				if !card.HasType(CardTypeTreasure) {
					continue
				}
				if card.Coin > bestCoin || (card.Coin == bestCoin && (card.Cost > bestCost || (card.Cost == bestCost && id < bestID))) {
					bestID, bestCoin, bestCost = id, card.Coin, card.Cost
				}
			}
			if bestID == "" || !owner.PlayTreasureFromHand(bestID, 1) {
				break
			}
		}
		owner.Draw(1)
		paid := owner.Coins
		owner.Coins = 0
		owner.Draw(paid)
	}})

	// Swamp Hag: At the start of your next turn, +$3 (DurationEffect,
	// removes one copy; no now-part). Until then, when any other player
	// gains a card they bought, they gain a Curse. Implemented via
	// WatchBuyEffect from DurationMat (wiki-verified text): the buyer
	// (other) gains a Curse via Gain when the watcher (owner) differs.
	// Attack part: guarded by AttackBlocked(buyer) at buy-trigger time
	// (real Moat reactions happen when Swamp Hag is played; the engine
	// checks at trigger time -- documented approximation). Bound:
	// observer dedup fires once per watcher per buy event, so several
	// Swamp Hags by one watcher give one Curse per buy in this engine
	// (real rules are cumulative per Hag); Hags watched by different
	// players would each fire.
	RegisterCard(&Card{ID: "swamp_hag", Name: "Swamp Hag", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "swamp_hag")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
		RemoveDurationEntry(owner, "swamp_hag")
	}, WatchBuyEffect: func(owner, other *Player, kingdom *Kingdom, boughtID string) {
		if owner == nil || other == nil || kingdom == nil || owner == other {
			return
		}
		if AttackBlocked(other) {
			return
		}
		_ = other.Gain(kingdom, "curse", 1)
	}})

	// Treasure Trove: Treasure worth $2. Gain a Gold and a Copper (into
	// your discard pile) per copy played. PlayTreasureFull receives the
	// kingdom on the PlayTreasures path; a direct PlayTreasureFromHand
	// call passes a nil kingdom, in which case only the $2 can be given
	// (no supply to gain from) -- documented engine call-site limitation.
	RegisterCard(&Card{ID: "treasure_trove", Name: "Treasure Trove", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 2 * quantity
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			_ = owner.Gain(kingdom, "gold", 1)
			_ = owner.Gain(kingdom, "copper", 1)
		}
	}})

	// Wine Merchant: +1 Buy, +$4. Reserve: put on Tavern mat.
	// End of Buy phase: if you have at least $2 unspent, you may discard
	// this from your Tavern mat. Implemented via ReserveEffect trigger
	// "end_of_buy" (Wave 3 fires CallReserve("end_of_buy") at every
	// PurchasePhase end): if owner.Coins >= 2, remove one own copy from
	// TavernMat and append it to Discard (Cards unchanged -- the mat
	// copy is the card leaving the mat; Hand is not involved). Wave-5:
	// the discard is gated by MayDo("wine_merchant", default true)
	// (consulted once the >=$2/mat-copy conditions hold); a deny leaves
	// the copy on the mat and discards nothing. Wiki-verified details:
	// the $2 is NOT spent and is total, not per copy (with several Wine
	// Merchants on the mat, all are discarded with just $2 unspent -- CallReserve
	// fires once per snapshot entry and Coins never changes here, so
	// each copy's check passes); unlike other Reserve cards Wine
	// Merchant is not called into play, it goes straight to the discard
	// pile, and the discard step itself gives no bonus (the +1 Buy/+$4
	// is the on-play part in PlayAction). It LEAVES the mat only when
	// the >=$2 condition holds; otherwise it stays for a later Buy phase.
	RegisterCard(&Card{ID: "wine_merchant", Name: "Wine Merchant", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeReserve), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 4
		owner.TavernMat = append(owner.TavernMat, "wine_merchant")
	}, ReserveEffect: func(owner, opponent *Player, kingdom *Kingdom, trigger string) {
		if trigger != "end_of_buy" || owner == nil || owner.Coins < 2 {
			return
		}
		if !adventuresOnTavernMat(owner, "wine_merchant") {
			return
		}
		if !owner.MayDo("wine_merchant", opponent, kingdom, true) {
			return
		}
		owner.TavernMat = adventuresRemoveOneCopy(owner.TavernMat, "wine_merchant")
		owner.Discard = append(owner.Discard, "wine_merchant")
	}})

	// --- $6 ---
	// Hireling: At the start of each of your turns for the rest of the
	// game, +1 Card. Persistent: PlayAction appends to DurationMat and
	// DurationEffect draws 1 WITHOUT removing the entry, so it fires
	// every turn (one per Hireling copy).
	RegisterCard(&Card{ID: "hireling", Name: "Hireling", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "hireling")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		// Deliberately never removed: Hireling stays for the rest of the game.
	}})

	// --- Traveller stages (not in the Supply; exchange at Cleanup is the
	// coordinator's. Champion/Teacher are not Travellers.) ---

	// Treasure Hunter: +1 Action. Gain a Silver per card the player to
	// your right gained on their last turn (into your discard pile).
	// The engine keeps no cross-turn gain history: GainedThisTurn is
	// reset to nil in Cleanup, so at play time it only holds cards the
	// opponent has gained since their own Cleanup (e.g. Curses from your
	// Attacks this turn) -- an honest approximation that is usually 0 in
	// a clean turn order. Not in the Supply (exchange only).
	RegisterCard(&Card{ID: "treasure_hunter", Name: "Treasure Hunter", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeTraveller), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		for i := 0; i < len(opponent.GainedThisTurn); i++ {
			if !owner.Gain(kingdom, "silver", 1) {
				break
			}
		}
	}})

	// Warrior: +2 Cards. For each Traveller you have in play (including
	// this), each other player discards the top card of their deck and
	// trashes it if it costs exactly $3 or exactly $4 (Potion-cost cards
	// do not count as exactly $3/$4). The played Warrior counts +1
	// because the engine appends it to CardsInPlay only after PlayAction.
	// The opponent part is AttackBlocked-guarded. Not in the Supply
	// (exchange only).
	RegisterCard(&Card{ID: "warrior", Name: "Warrior", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeTraveller), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		if AttackBlocked(opponent) {
			return
		}
		travellers := adventuresCountInPlay(owner, CardTypeTraveller) + 1
		for i := 0; i < travellers; i++ {
			revealed, ok := opponent.RemoveTopDeck()
			if !ok {
				break
			}
			card := MustCard(revealed)
			if card.PotionCost == 0 && (card.Cost == 3 || card.Cost == 4) {
				kingdom.AddTrash(revealed, 1)
				opponent.Cards[revealed]--
			} else {
				opponent.Discard = append(opponent.Discard, revealed)
			}
		}
	}})

	// Hero: +$2. Gain a Treasure (any Treasure in the Supply, into your
	// discard pile). Heuristic choice: Gold > Silver > Copper > highest
	// cost remaining Treasure by Supply. Not in the Supply (exchange only).
	RegisterCard(&Card{ID: "hero", Name: "Hero", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeTraveller), HasCoinInText: true, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if gain := adventuresBestTreasure(kingdom); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Champion: +1 Action. For the rest of the game, when another player
	// plays an Attack it doesn't affect you, and when you play an Action
	// card you first get +1 Action. Persistent: PlayAction appends to
	// DurationMat and the entry is NEVER removed, so Cleanup retains the
	// Champion in play and AttackBlocked (which checks DurationMat for
	// "champion") makes the attack immunity real. DurationEffect is a
	// documented NO-OP: the per-original-Action +1 Action needs an
	// ActionPhase/play hook that does not exist, so that part remains a
	// limitation. Not in the Supply, and Champion is not a Traveller.
	// Duration.
	RegisterCard(&Card{ID: "champion", Name: "Champion", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.DurationMat = append(owner.DurationMat, "champion")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op (documented): persistence is the DurationMat entry itself
		// (never removed, so AttackBlocked sees it); the per-Action
		// +1 Action part has no ActionPhase hook and remains omitted.
		_ = owner
	}})

	// Soldier: +$2, +$1 per other Attack you have in play. Each other
	// player with 4 or more cards in hand discards a card (AttackBlocked-
	// guarded). (This Soldier is not yet in CardsInPlay when PlayAction
	// runs, so the in-play Attack count is exactly the *other* Attacks.)
	// Not in the Supply (exchange only).
	RegisterCard(&Card{ID: "soldier", Name: "Soldier", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeTraveller), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2 + adventuresCountInPlay(owner, CardTypeAttack)
		if !AttackBlocked(opponent) && totalInHand(opponent) >= 4 {
			_ = discardIfAble(opponent, owner, kingdom)
		}
	}})

	// Fugitive: +2 Cards, +1 Action, discard a card. Not in the Supply
	// (exchange only).
	RegisterCard(&Card{ID: "fugitive", Name: "Fugitive", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeTraveller), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
		_ = discardIfAble(owner, opponent, kingdom)
	}})

	// Disciple: You may play an Action card from your hand twice. Gain a
	// copy of it (from the Supply, into your discard pile; non-Supply
	// cards are played twice but not gained). Implemented like Throne
	// Room: the chosen card leaves the hand once, lands in play, and its
	// PlayAction runs twice; Disciple itself consumes the usual Action via
	// the engine. Heuristic choice via ActionPlayPriority, then the
	// highest-cost Action by name; targeting another Disciple is skipped
	// to avoid unbounded self-recursion in this engine. Not in the Supply
	// (exchange only).
	RegisterCard(&Card{ID: "disciple", Name: "Disciple", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeTraveller), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		target := ""
		if owner.Priorities != nil {
			for _, priority := range owner.Priorities.ActionPlayPriority {
				if priority.CardID == "disciple" {
					continue
				}
				if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
					target = priority.CardID
					break
				}
			}
		}
		if target == "" {
			bestCost := -1
			for id, n := range owner.Hand {
				if n <= 0 || id == "disciple" || !MustCard(id).HasType(CardTypeAction) {
					continue
				}
				if c := MustCard(id).Cost; c > bestCost || (c == bestCost && id < target) {
					bestCost = c
					target = id
				}
			}
		}
		if target == "" {
			return
		}
		owner.Hand[target]--
		owner.CardsInPlay = append(owner.CardsInPlay, target)
		if MustCard(target).PlayAction != nil {
			MustCard(target).PlayAction(owner, opponent, kingdom)
			MustCard(target).PlayAction(owner, opponent, kingdom)
		}
		_ = owner.Gain(kingdom, target, 1)
	}})

	// Teacher: no on-play bonus. Reserve: put on Tavern mat.
	// HasCoinInText: its module text.en contains |+|[1] (the "+$1
	// token" name in the call text), so it matches the file's literal
	// module-scan criterion above (pinned by the list test).
	// Call (start of turn): move your +1 Card/+1 Action/+1 Buy/+$1 token
	// to an Action Supply pile -- REMAINING OMISSION (documented, no
	// invented effect): there is still no token system (no per-player
	// token fields in the shared API), so the call is not implemented
	// and no ReserveEffect is invented for it. TavernMat append only.
	// Reserve consumption if it were implemented (wiki-verified): calling
	// Teacher moves it from the mat into play, discarded that turn -- it
	// would LEAVE the mat; here, with the call omitted, the mat entry
	// therefore stays. Teacher is not a Traveller and not in the Supply.
	RegisterCard(&Card{ID: "teacher", Name: "Teacher", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeReserve), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.TavernMat = append(owner.TavernMat, "teacher")
	}})

	registerAdventuresEvents()
}

// registerAdventuresEvents registers the 19 Adventures Events. Costs and
// texts are wiki-verified (dominionstrategy.miraheze.org/wiki/<Event>).
// Events are landscape cards: registered with Types {Event} and an
// EventEffect, never given supply piles (supply auto-add skips Events),
// and NOT added to any game's landscapes here (game setup does that).
// Where an effect needs unmodelled state (token system), the closest
// implementable effect is given and the remainder documented per event;
// Mission is now fully wired via Wave-3 ExtraTurns/PendingNoBuy, and
// the token-moving Events remain documented no-ops (no token fields).
func registerAdventuresEvents() {
	// Alms ($0): Once per turn, if you have no Treasures in play, gain a
	// card costing up to $4. (Once-per-turn is the engine's once-per-
	// PurchasePhase-per-event-ID.)
	RegisterCard(&Card{ID: "alms", Name: "Alms", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil || adventuresHasTreasureInPlay(owner) {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, 4, GainOptions{}, GainToDiscard)
	}})

	// Ball ($5): Take your -1 Coin token (OMITTED: no token state/fields).
	// Gain 2 cards each costing up to $4.
	RegisterCard(&Card{ID: "ball", Name: "Ball", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for i := 0; i < 2; i++ {
			_ = GainUpToCost(owner, opponent, kingdom, 4, GainOptions{}, GainToDiscard)
		}
	}})

	// Bonfire ($3): Trash up to 2 Coppers you have in play (heuristic:
	// always trash 2 if available). Coins already gained from those
	// Coppers stay. Direct trash bookkeeping (Cards/AddTrash) below, as
	// TrashCardFromHand only handles cards in hand.
	RegisterCard(&Card{ID: "bonfire", Name: "Bonfire", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		trashed := 0
		inPlay := append([]string(nil), owner.CardsInPlay...)
		owner.CardsInPlay = owner.CardsInPlay[:0]
		for _, id := range inPlay {
			if id == "copper" && trashed < 2 {
				trashed++
				owner.Cards["copper"]--
				if kingdom != nil {
					kingdom.AddTrash("copper", 1)
				}
				continue
			}
			owner.CardsInPlay = append(owner.CardsInPlay, id)
		}
	}})

	// Borrow ($0): Once per turn: +1 Buy. If your -1 Card token isn't on
	// your deck, put it there and +$1. The token part is OMITTED (no
	// token state), so the +$1 Coin is granted unconditionally here --
	// exact for the first-buy case, an approximation thereafter (the
	// token condition cannot be tracked).
	RegisterCard(&Card{ID: "borrow", Name: "Borrow", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 1
	}})

	// Expedition ($3): Draw 2 extra cards for your next hand. Engine
	// Cleanup draws a fixed 5 and there is no next-hand-size field, so
	// this is approximated as NextTurnCards+=2 (the extra 2 are drawn at
	// the start of the next turn instead of during this Cleanup);
	// cumulative per buy, as printed.
	RegisterCard(&Card{ID: "expedition", Name: "Expedition", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.NextTurnCards += 2
	}})

	// Ferry ($3): Move your -2 Cost token to an Action Supply pile.
	// OMITTED entirely: no token system / per-pile cost state.
	RegisterCard(&Card{ID: "ferry", Name: "Ferry", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: -2 Cost token move needs the unmodelled token system.
		_ = owner
	}})

	// Inheritance ($7): Once per game, set aside a non-Command Action
	// costing up to $4 and move your Estate token to it (Estates become
	// Command-Actions playing that card). OMITTED entirely: no token
	// system, no Estate-token/set-aside state, no Estate-as-Action play.
	RegisterCard(&Card{ID: "inheritance", Name: "Inheritance", Cost: 7, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: Estate token + set-aside Command needs unmodelled state.
		_ = owner
	}})

	// Lost Arts ($6): Move your +1 Action token to an Action Supply pile.
	// OMITTED entirely: no token system.
	RegisterCard(&Card{ID: "lost_arts", Name: "Lost Arts", Cost: 6, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: +1 Action token move needs the unmodelled token system.
		_ = owner
	}})

	// Mission ($4): Take an extra turn after this one (not a 3rd in a
	// row), during which you can't buy cards (Events still buyable).
	// Implemented with the Wave-3 extra-turn contract: ExtraTurns++ and
	// PendingNoBuy=true; RunGame's consumeExtraTurn copies PendingNoBuy
	// into NoBuyThisTurn when the extra turn starts, and PurchasePhase
	// with NoBuyThisTurn buys nothing. Wiki "not a 3rd turn in a row":
	// if an extra turn is already queued (PendingNoBuy/ExtraTurns) or
	// this is itself a no-buy extra turn, buying Mission again fails
	// (no fields set). Documented engine bound: NoBuyThisTurn also
	// blocks Event/Project buys in PurchasePhase, whereas real Mission
	// extra turns still allow buying Events -- shared-engine behaviour,
	// not faked here.
	RegisterCard(&Card{ID: "mission", Name: "Mission", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner == nil || owner.ExtraTurns > 0 || owner.PendingNoBuy || owner.NoBuyThisTurn {
			return
		}
		owner.ExtraTurns++
		owner.PendingNoBuy = true
	}})

	// Pathfinding ($8): Move your +1 Card token to an Action Supply pile.
	// OMITTED entirely: no token system.
	RegisterCard(&Card{ID: "pathfinding", Name: "Pathfinding", Cost: 8, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: +1 Card token move needs the unmodelled token system.
		_ = owner
	}})

	// Pilgrimage ($4): Once per turn: turn your Journey token over; then
	// if it's face up, choose up to 3 differently named cards you have in
	// play and gain a copy of each. Heuristic: the first up-to-3 distinct
	// cards in play order. Gain() fails gracefully for empty piles.
	RegisterCard(&Card{ID: "pilgrimage", Name: "Pilgrimage", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		owner.JourneyFaceUp = !owner.JourneyFaceUp
		if !owner.JourneyFaceUp || kingdom == nil {
			return
		}
		seen := map[string]bool{}
		chosen := 0
		for _, id := range append([]string(nil), owner.CardsInPlay...) {
			if chosen >= 3 {
				break
			}
			if seen[id] || !IsCard(id) {
				continue
			}
			seen[id] = true
			chosen++
			_ = owner.Gain(kingdom, id, 1)
		}
	}})

	// Plan ($3): Move your Trashing token to an Action Supply pile.
	// OMITTED entirely: no token system.
	RegisterCard(&Card{ID: "plan", Name: "Plan", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: Trashing token move needs the unmodelled token system.
		_ = owner
	}})

	// Quest ($0): You may discard an Attack, two Curses, or six cards.
	// If you do, gain a Gold. Heuristic (always take when able, in this
	// order): discard an Attack from hand (alphabetically first), else
	// 2 Curses, else any 6 cards (discard-priority picks); otherwise
	// decline and nothing is discarded.
	RegisterCard(&Card{ID: "quest", Name: "Quest", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		if atk := adventuresPickAttackInHand(owner); atk != "" {
			if owner.DiscardCardFromHand(atk, 1) {
				_ = owner.Gain(kingdom, "gold", 1)
				return
			}
		}
		if owner.Hand["curse"] >= 2 && owner.DiscardCardFromHand("curse", 2) {
			_ = owner.Gain(kingdom, "gold", 1)
			return
		}
		if totalInHand(owner) >= 6 {
			discarded := 0
			for discarded < 6 && discardIfAble(owner, opponent, kingdom) {
				discarded++
			}
			if discarded == 6 {
				_ = owner.Gain(kingdom, "gold", 1)
			}
		}
	}})

	// Raid ($5): Gain a Silver per Silver you have in play. Each other
	// player puts their -1 Card token on their deck (OMITTED: no token
	// state). Buying Raid is not playing an Attack, so it is not
	// AttackBlocked/Moat-respondable (wiki FAQ) -- no guard applied.
	RegisterCard(&Card{ID: "raid", Name: "Raid", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for _, id := range owner.CardsInPlay {
			if id != "silver" {
				continue
			}
			if !owner.Gain(kingdom, "silver", 1) {
				break
			}
		}
	}})

	// Save ($1): Once per turn: +1 Buy. Set aside a card from your hand,
	// put it into your hand at end of turn (after drawing). Approx: there
	// is no set-aside/end-of-turn-return zone, so the chosen card
	// (heuristic: highest-cost card in hand, alphabetical on ties) is put
	// on top of the deck instead; Cleanup's draw then puts it into the
	// next hand first, matching the guaranteed-in-next-hand timing.
	RegisterCard(&Card{ID: "save", Name: "Save", Cost: 1, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		if pick := adventuresPickSaveCard(owner); pick != "" {
			_ = owner.TopDeckFromHand(pick, 1)
		}
	}})

	// Scouting Party ($2): +1 Buy. Look at the top 5 cards of your deck.
	// Discard 3 and put the rest back in any order. Heuristic: discard
	// the 3 weakest revealed cards (lowest cost, alphabetical on ties),
	// keep the rest on top in their revealed order.
	RegisterCard(&Card{ID: "scouting_party", Name: "Scouting Party", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		revealed := revealTopNCards(owner, 5)
		if len(revealed) == 0 {
			return
		}
		discardCount := 3
		if len(revealed) < discardCount {
			discardCount = len(revealed)
		}
		idx := make([]int, len(revealed))
		for i := range revealed {
			idx[i] = i
		}
		sort.Slice(idx, func(a, b int) bool {
			ca, cb := MustCard(revealed[idx[a]]), MustCard(revealed[idx[b]])
			if ca.Cost != cb.Cost {
				return ca.Cost < cb.Cost
			}
			return ca.ID < cb.ID
		})
		drop := map[int]bool{}
		for _, i := range idx[:discardCount] {
			drop[i] = true
		}
		var kept []string
		for i, id := range revealed {
			if drop[i] {
				owner.Discard = append(owner.Discard, id)
			} else {
				kept = append(kept, id)
			}
		}
		owner.Deck = append(kept, owner.Deck...)
	}})

	// Seaway ($5): Gain an Action card costing up to $4. Move your +1 Buy
	// token to its pile (OMITTED: no token system).
	RegisterCard(&Card{ID: "seaway", Name: "Seaway", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, 4, GainOptions{ActionOnly: true}, GainToDiscard)
	}})

	// Training ($6): Move your +1 Coin token to an Action Supply pile.
	// OMITTED entirely: no token system.
	RegisterCard(&Card{ID: "training", Name: "Training", Cost: 6, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		// No-op: +1 Coin token move needs the unmodelled token system.
		_ = owner
	}})

	// Travelling Fair ($2): +2 Buys. When you gain a card this turn, you
	// may put it onto your deck. The ongoing topdeck-on-gain part is
	// OMITTED: there is no this-turn watcher/observer on-gain state, so
	// only the +2 Buys is implemented.
	RegisterCard(&Card{ID: "travelling_fair", Name: "Travelling Fair", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 2
	}})
}

func adventuresOnTavernMat(owner *Player, cardID string) bool {
	for _, id := range owner.TavernMat {
		if id == cardID {
			return true
		}
	}
	return false
}

// adventuresRemoveOneCopy removes the first occurrence of id from list
// (used for one-copy-at-a-time TavernMat self-removal; DurationMat
// entries are removed via RemoveDurationEntry).
func adventuresRemoveOneCopy(list []string, id string) []string {
	for i, x := range list {
		if x == id {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

func adventuresCountInPlay(owner *Player, t CardType) int {
	n := 0
	for _, id := range owner.CardsInPlay {
		if MustCard(id).HasType(t) {
			n++
		}
	}
	return n
}

// adventuresBestTreasure picks a Treasure to gain for Hero: Gold, then
// Silver, then Copper, then the highest-cost remaining Treasure pile.
func adventuresBestTreasure(kingdom *Kingdom) string {
	for _, pref := range []string{"gold", "silver", "copper"} {
		if kingdom.PileAvailable(pref) {
			return pref
		}
	}
	best := ""
	bestCost := -1
	for _, id := range kingdom.candidateSupplyIDs() {
		if !kingdom.PileAvailable(id) || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeTreasure) {
			continue
		}
		if card.Cost > bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// adventuresPickTrash picks a card to trash from hand: the player's trash
// priorities when set (chooseTrashFromHand), else a deterministic
// Curse/Estate/Copper preference, else the lowest-cost card (ties by ID).
func adventuresPickTrash(owner, opponent *Player, kingdom *Kingdom) string {
	if owner == nil {
		return ""
	}
	if owner.Priorities != nil {
		if id := owner.chooseTrashFromHand(opponent, kingdom, true); id != "" {
			return id
		}
	}
	for _, pref := range []string{"curse", "estate", "copper"} {
		if owner.Hand[pref] > 0 {
			return pref
		}
	}
	best := ""
	bestCost := 1 << 30
	for id, n := range owner.Hand {
		if n <= 0 || !IsCard(id) {
			continue
		}
		if c := MustCard(id).Cost; c < bestCost || (c == bestCost && (best == "" || id < best)) {
			best, bestCost = id, c
		}
	}
	return best
}

// adventuresAmuletChoice performs one Amulet choice (now or next turn;
// the same "amulet" mode key is consulted at both decision points).
// Modes: "trash" trashes the adventuresPickTrash pick (priority-driven),
// "silver" gains a Silver, and "coins" (and any unknown mode) is +$1.
// The default mode is the legacy heuristic -- "trash" when the pick is
// a Curse/Estate (and a kingdom exists to trash into), else "coins" --
// so the Silver branch is only taken when a strategy selects it. As
// before, a trash that cannot be completed falls through to +$1.
func adventuresAmuletChoice(owner, opponent *Player, kingdom *Kingdom) {
	trash := adventuresPickTrash(owner, opponent, kingdom)
	defaultMode := "coins"
	if (trash == "curse" || trash == "estate") && kingdom != nil {
		defaultMode = "trash"
	}
	switch owner.ChooseMode("amulet", opponent, kingdom, defaultMode) {
	case "trash":
		if kingdom != nil && trash != "" && owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
	case "silver":
		if kingdom != nil {
			_ = owner.Gain(kingdom, "silver", 1)
			return
		}
	}
	owner.Coins += 1
}

// adventuresDungeonEffect is one Dungeon resolve: draw 2, then discard 2.
func adventuresDungeonEffect(owner, opponent *Player, kingdom *Kingdom) {
	owner.Draw(2)
	for i := 0; i < 2; i++ {
		_ = discardIfAble(owner, opponent, kingdom)
	}
}

func adventuresHasTreasureInPlay(owner *Player) bool {
	for _, id := range owner.CardsInPlay {
		if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
			return true
		}
	}
	return false
}

// adventuresPickAttackInHand returns the alphabetically first Attack card
// in hand, or "" (Quest heuristic).
func adventuresPickAttackInHand(owner *Player) string {
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if IsCard(id) && MustCard(id).HasType(CardTypeAttack) {
			return id
		}
	}
	return ""
}

// adventuresMessengerResolve performs one Messenger resolution: actor
// gains a card costing up to $4 (heuristic pick via ChooseGainUpToCost)
// and, when an opponent reference is available, that opponent gains a
// copy of the same card. A nil opponent (the WatchGainEffect path,
// whose signature carries only watcher + actor) resolves for the actor
// only. Gains made here fire no nested On*/Watch* hooks (hookDepth).
func adventuresMessengerResolve(actor, opponent *Player, kingdom *Kingdom) {
	if actor == nil || kingdom == nil {
		return
	}
	gain := ChooseGainUpToCost(actor, opponent, kingdom, 4, GainOptions{})
	if gain == "" {
		return
	}
	_ = actor.Gain(kingdom, gain, 1)
	if opponent != nil && opponent != actor {
		_ = opponent.Gain(kingdom, gain, 1)
	}
}

// adventuresPickSaveCard returns the highest-cost card in hand (ties by
// ID), the card Save sets aside (Save heuristic).
func adventuresPickSaveCard(owner *Player) string {
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestCost := -1
	for _, id := range ids {
		if c := MustCard(id).Cost; c > bestCost {
			best, bestCost = id, c
		}
	}
	return best
}
