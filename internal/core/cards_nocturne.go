package core

import "sort"

// Nocturne notes (deviations labelled per card below):
//   - Night phase: pure Night cards carry NO Action type and are played by
//     PlayNightFromHand/NightPhase (effects stay in PlayAction); the sole
//     Action-Night hybrid, Werewolf, keeps Action. Next-turn Duration parts
//     use DurationMat + DurationEffect (Guardian's coin additionally keeps
//     NextTurnCoins: Turn applies it at the same start-of-next-turn moment,
//     and the foundation hooks test pins that field).
//   - Fate/Doom: real Boon/Hex decks via DrawBoon/DrawHex. Boon/Hex cards
//     are NOT RegisterCard'd (no supply piles / kingdom-pool pollution);
//     their IDs are appended to BoonDeckIDs/HexDeckIDs in init() and their
//     effects live in local registries below, invoked by ID exactly as a
//     drawn Boon/Hex card would be.
//   - State cards (Deluded/Envious, Miserable/Twice Miserable, Lost in the
//     Woods) are wired to the Wave-6 Player flags via GainState (player.go):
//     Delusion/Envy/Misery Hexes gain Deluded/Envious/Miserable on the Hex
//     target, and Fool's play gains (steals) Lost in the Woods. Engine read
//     sites are the Wave-6 approximations, not the printed Buy-phase return:
//     Deluded shortens Cleanup's draw to 3, Envious discounts Silver/Gold
//     plays by $1 in playTreasureFromHand, and Miserable/Twice Miserable
//     subtract 2/4 VP in VP(). Remaining deviations: Deluded's printed
//     "can't buy Actions" (returned at Buy-phase start) and Envious's
//     Buy-phase-only discount/return have no core read site this wave, so
//     both flags persist until a plug-in effect replaces them (core
//     documents the same persistence); Misery is permanent as printed.
//     Lost in the Woods' turn-start discard-for-Boon runs through a
//     DurationMat "fool" watcher appended by Fool's own play (see Fool).
//   - HasCoinInText (Wave-6 Capitalism) is set per module text on the
//     Action cards carrying a +[] amount: bard, sacred_grove, tracker,
//     tormentor, conclave, secret_cave (Secret Cave's +$3 is next-turn
//     but is still a +[] amount in its text). Idol is a Treasure and is
//     skipped; no other Nocturne Action text has a +[] amount.
//   - Heirlooms do not replace a starting Copper in RunGame (starting deck
//     unchanged); they are registered as ordinary Treasure cards and
//     auto-supply gives them piles like any other card (documented
//     simplification). Integration item (not this file): setup.go
//     InitializeVariant(k, heirloom, shelters) can already build a starting
//     deck with 7 Heirloom copies replacing the Coppers (the pile must be
//     kept, with >=7 copies), but game.go RunGame still calls plain
//     Initialize, so no game ever selects a Heirloom.
//   - "Wishing Well" is NOT registered here: that ID is Intrigue's existing
//     wishing_well, so Nocturne's same-named card is skipped to avoid a
//     registry collision.
//   - Wave-5 choice-policy inventory for this file (defaults preserve
//     pre-Wave-5 behaviour when the new priority lists are nil):
//     Migrated: Pixie self-trash (MayDo "pixie", default true, only
//     consulted when hand >= 4), Faithful Hound on-discard topdeck
//     (MayDo "faithful_hound", default true), and Werewolf mode
//     (ChooseMode "werewolf", modes "draw"/"hex", default from the
//     hand>=5 heuristic). Left as-is: Fool (Boon receipt is mandatory
//     when not holding Lost in the Woods, no may; the Lost turn-start
//     discard-for-Boon likewise always takes when able -- see Fool),
//     Druid (see its comment: a "deck" mode would be
//     meaningless without the 3 set-aside Boons of setup),
//     Cobbler/Crypt/Vampire gain picks (existing gain-pick helpers),
//     Shepherd (discarding ALL Victory cards is forced, not a choice),
//     Night Watchman (shared reveal/discard heuristic), and the
//     Boon-local picks in The Earth's Gift / The Flame's Gift (see
//     their comments).

// --- Boons: local effect registry (wiki texts; see rulebook Nocturne) ---

type nocturneBoonEffect func(owner, opponent *Player, kingdom *Kingdom)
type nocturneHexEffect func(target, other *Player, kingdom *Kingdom)

var nocturneBoonIDs = []string{
	"the_earths_gift", "the_fields_gift", "the_flames_gift", "the_forests_gift",
	"the_moons_gift", "the_mountains_gift", "the_rivers_gift", "the_seas_gift",
	"the_skys_gift", "the_suns_gift", "the_swamps_gift", "the_winds_gift",
}

var nocturneBoonEffects = map[string]nocturneBoonEffect{
	// The Earth's Gift: you may discard a Treasure to gain up to $4.
	// Heuristic: discard Copper, else Silver, else Gold, else cheapest
	// Treasure; gain via buy priorities, else highest cost <= $4.
	// Wave-5 left as-is: the discard-Treasure pick is already
	// heuristic/priority-shaped; a later TrashPickIsExplicit-style
	// override (Forager pattern) could let a strategy-ranked Treasure
	// be discarded instead.
	"the_earths_gift": func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		targetID := ""
		for _, cand := range []string{"copper", "silver", "gold"} {
			if owner.Hand[cand] > 0 {
				targetID = cand
				break
			}
		}
		if targetID == "" {
			bestCost := 1 << 30
			for _, id := range SortedHandIDs(owner) {
				c := MustCard(id)
				if c.HasType(CardTypeTreasure) && c.Cost < bestCost {
					targetID, bestCost = id, c.Cost
				}
			}
		}
		if targetID == "" || !owner.DiscardCardFromHand(targetID, 1) {
			return
		}
		if id := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{}); id != "" {
			_ = owner.Gain(kingdom, id, 1)
		}
	},
	// The Field's Gift: +1 Action, +$1. (Kept until Clean-up: no rider.)
	"the_fields_gift": func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
		owner.Coins++
	},
	// The Flame's Gift: you may trash a card from hand (heuristic pick).
	// Wave-5 left as-is: the trash pick already goes through the
	// owner's trash priorities (nocturneChooseTrash); a later
	// TrashPickIsExplicit-style override (Forager pattern) could gate
	// or override that pick.
	"the_flames_gift": func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		if id := nocturneChooseTrash(owner, opponent, kingdom); id != "" {
			_ = owner.TrashCardFromHand(kingdom, id, 1)
		}
	},
	// The Forest's Gift: +1 Buy, +$1. (Kept until Clean-up: no rider.)
	"the_forests_gift": func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
		owner.Coins++
	},
	// The Moon's Gift: look through discard; you may put a card on deck.
	// Heuristic: most expensive discard card (first such copy) goes on top.
	"the_moons_gift": func(owner, _ *Player, _ *Kingdom) {
		bestIdx, bestCost := -1, -1
		for i, id := range owner.Discard {
			if IsCard(id) && MustCard(id).Cost > bestCost {
				bestIdx, bestCost = i, MustCard(id).Cost
			}
		}
		if bestIdx >= 0 {
			id := owner.Discard[bestIdx]
			owner.Discard = append(owner.Discard[:bestIdx], owner.Discard[bestIdx+1:]...)
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	},
	// The Mountain's Gift: gain a Silver.
	"the_mountains_gift": func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = owner.Gain(kingdom, "silver", 1)
		}
	},
	// The River's Gift: +1 Card at end of this turn. Approx (retained):
	// NextTurnCards++ -- drawn at Turn start over the Cleanup hand of 5,
	// after the intervening opponent turn, so the real "6 cards in hand
	// during the opponent's intervening turn" (a hand size their attacks
	// on your hand can see) is 5 here; the hand you act with next turn is
	// the same 6. A DurationMat phantom cannot express the end-of-turn
	// timing either: Turn's DurationEffect firing skips unregistered IDs
	// (the IsCard guard in player.go Turn, so an unregistered
	// "the_rivers_gift" entry would be silently skipped and never draw;
	// Cleanup retention is a harmless string count -- a phantom has no
	// in-play copy to retain), and registering a dummy boon card to make
	// it fire would add a supply pile / pollute the kingdom pool -- and
	// would still draw at your next Turn start via DurationEffect,
	// exactly when NextTurnCards draws. No timing gain.
	"the_rivers_gift": func(owner, _ *Player, _ *Kingdom) {
		owner.NextTurnCards++
	},
	// The Sea's Gift: +1 Card.
	"the_seas_gift": func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
	},
	// The Sky's Gift: you may discard 3 cards to gain a Gold.
	"the_skys_gift": func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		discarded := 0
		for discarded < 3 {
			if !discardIfAble(owner, opponent, kingdom) {
				break
			}
			discarded++
		}
		if discarded == 3 {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	},
	// The Sun's Gift: look at top 4; discard any number, rest back in any
	// order. Heuristic (shared with Night Watchman): discard Curse/Estate,
	// keep the rest in original order.
	"the_suns_gift": func(owner, _ *Player, _ *Kingdom) {
		nocturneRevealTopDiscardUnwanted(owner, 4)
	},
	// The Swamp's Gift: gain a Will-o'-Wisp.
	"the_swamps_gift": func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = owner.Gain(kingdom, "will_o_wisp", 1)
		}
	},
	// The Wind's Gift: +2 Cards, discard 2 cards.
	"the_winds_gift": func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		for i := 0; i < 2; i++ {
			if !discardIfAble(owner, opponent, kingdom) {
				break
			}
		}
	},
}

func nocturneApplyBoonID(id string, owner, opponent *Player, kingdom *Kingdom) {
	if fn, ok := nocturneBoonEffects[id]; ok {
		fn(owner, opponent, kingdom)
	}
}

// nocturneBoon receives a Boon: draws one ID from the real Boon deck and
// invokes its local effect. Returns the drawn ID ("" if deck empty / no
// kingdom), so callers like Pixie/Sacred Grove can re-apply the same Boon.
func nocturneBoon(owner, opponent *Player, kingdom *Kingdom) string {
	id, ok := DrawBoon(owner, kingdom)
	if !ok {
		return ""
	}
	nocturneApplyBoonID(id, owner, opponent, kingdom)
	return id
}

// --- Hexes: local effect registry (wiki texts) ---

var nocturneHexIDs = []string{
	"bad_omens", "delusion", "envy", "famine", "fear", "greed",
	"haunting", "locusts", "misery", "plague", "poverty", "war",
}

var nocturneHexEffects = map[string]nocturneHexEffect{
	// Bad Omens: put deck into discard; put 2 Coppers from it onto deck.
	"bad_omens": func(target, _ *Player, _ *Kingdom) {
		target.Discard = append(target.Discard, target.Deck...)
		target.Deck = nil
		for moved := 0; moved < 2; moved++ {
			idx := -1
			for i := len(target.Discard) - 1; i >= 0; i-- {
				if target.Discard[i] == "copper" {
					idx = i
					break
				}
			}
			if idx < 0 {
				break
			}
			target.Discard = append(target.Discard[:idx], target.Discard[idx+1:]...)
			target.Deck = append([]string{"copper"}, target.Deck...)
		}
	},
	// Delusion (module text): "If you don't have Deluded or Envious,
	// take Deluded." Deluded/Envious is one two-sided State in the real
	// game, so holding either blocks the other Hex. Wave-6 core read
	// site: Cleanup draws 3 instead of 5 while Deluded (the printed
	// Buy-phase return + can't-buy-Actions rider is not modelled; see
	// file header). nocturneHexOpponent passes target=opponent,
	// other=hexer, so the state lands on the target.
	"delusion": func(target, _ *Player, _ *Kingdom) {
		if target == nil || target.Deluded || target.Envious {
			return
		}
		target.GainState("deluded")
	},
	// Envy (module text): "If you don't have Deluded or Envious, take
	// Envious." Wave-6 core read site: Silver/Gold plays are worth $1
	// less each in playTreasureFromHand while Envious (printed
	// Buy-phase-only scope + return not modelled; see file header).
	"envy": func(target, _ *Player, _ *Kingdom) {
		if target == nil || target.Deluded || target.Envious {
			return
		}
		target.GainState("envious")
	},
	// Famine: reveal top 3; discard Actions; shuffle rest into deck.
	"famine": func(target, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(target, 3)
		rest := make([]string, 0, len(revealed))
		for _, id := range revealed {
			if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				target.Discard = append(target.Discard, id)
			} else {
				rest = append(rest, id)
			}
		}
		combined := append(append([]string{}, target.Deck...), rest...)
		if target.Rng != nil {
			target.Rng.Shuffle(len(combined), func(i, j int) { combined[i], combined[j] = combined[j], combined[i] })
		}
		target.Deck = combined
	},
	// Fear: if 5+ cards in hand, discard an Action or Treasure.
	// Heuristic: cheapest such card (ties by sorted ID order).
	"fear": func(target, _ *Player, _ *Kingdom) {
		if totalInHand(target) < 5 {
			return
		}
		bestID, bestCost := "", 1<<30
		for _, id := range SortedHandIDs(target) {
			c := MustCard(id)
			if (c.HasType(CardTypeAction) || c.HasType(CardTypeTreasure)) && c.Cost < bestCost {
				bestID, bestCost = id, c.Cost
			}
		}
		if bestID != "" {
			_ = target.DiscardCardFromHand(bestID, 1)
		}
	},
	// Greed: gain a Copper onto your deck.
	"greed": func(target, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = target.GainToTopDeck(kingdom, "copper", 1)
		}
	},
	// Haunting: if 4+ cards in hand, put one onto your deck (worst first).
	"haunting": func(target, other *Player, kingdom *Kingdom) {
		if totalInHand(target) < 4 {
			return
		}
		if id := chooseDiscardCard(target, other, kingdom, false); id != "" {
			_ = target.TopDeckFromHand(id, 1)
		}
	},
	// Locusts: trash top of deck; Copper/Estate -> gain Curse; otherwise
	// gain a cheaper card sharing a type with it (heuristic: highest cost,
	// ties by ID). Trash is manual (from deck, not hand) per Zombie Mason
	// precedent: kingdom.AddTrash + Cards--, no OnTrashEffect firing.
	"locusts": func(target, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		id, ok := target.RemoveTopDeck()
		if !ok {
			return
		}
		kingdom.AddTrash(id, 1)
		if target.Cards != nil {
			target.Cards[id]--
		}
		if id == "copper" || id == "estate" {
			_ = target.Gain(kingdom, "curse", 1)
			return
		}
		if !IsCard(id) {
			return
		}
		trashed := MustCard(id)
		universe := []CardType{CardTypeAction, CardTypeTreasure, CardTypeVictory, CardTypeReaction, CardTypeAttack, CardTypeDuration, CardTypeNight, CardTypeReserve, CardTypeTraveller, CardTypeLooter, CardTypeKnight, CardTypeRuins, CardTypeShelter, CardTypeFate, CardTypeDoom, CardTypeHeirloom, CardTypeHorse, CardTypeShadow}
		bestID, bestCost := "", -1
		for _, candID := range kingdom.candidateSupplyIDs() {
			if !kingdom.PileAvailable(candID) || !IsCard(candID) {
				continue
			}
			cand := MustCard(candID)
			if cand.Cost >= trashed.Cost {
				continue
			}
			shares := false
			for _, t := range universe {
				if trashed.HasType(t) && cand.HasType(t) {
					shares = true
					break
				}
			}
			if shares && (cand.Cost > bestCost || (cand.Cost == bestCost && candID < bestID)) {
				bestID, bestCost = candID, cand.Cost
			}
		}
		if bestID != "" {
			_ = target.Gain(kingdom, bestID, 1)
		}
	},
	// Misery (module text): first Misery -> Miserable; a later Misery
	// flips it to Twice Miserable (a third does nothing). GainState's
	// "miserable" transition expresses exactly that upgrade, and VP()
	// applies -2/-4 as the Wave-6 read site. (The state ID is
	// "miserable", not the Hex's ID "misery".)
	"misery": func(target, _ *Player, _ *Kingdom) {
		target.GainState("miserable")
	},
	// Plague: gain a Curse to your hand.
	"plague": func(target, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = target.GainToHand(kingdom, "curse", 1)
		}
	},
	// Poverty: discard down to 3 cards in hand.
	"poverty": func(target, other *Player, kingdom *Kingdom) {
		discardDownTo(target, other, kingdom, 3)
	},
	// War: reveal deck until a $3/$4 card; trash it, discard the rest.
	// Raw deck pops (no RemoveTopDeck shuffle-in) so an all-discarded deck
	// terminates instead of reshuffling the revealed cards back in.
	"war": func(target, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		var revealed []string
		trashedFound := false
		for len(target.Deck) > 0 {
			id := target.Deck[0]
			target.Deck = target.Deck[1:]
			revealed = append(revealed, id)
			if IsCard(id) && (MustCard(id).Cost == 3 || MustCard(id).Cost == 4) {
				trashedFound = true
				break
			}
		}
		for _, id := range revealed {
			if trashedFound && IsCard(id) && (MustCard(id).Cost == 3 || MustCard(id).Cost == 4) {
				kingdom.AddTrash(id, 1)
				if target.Cards != nil {
					target.Cards[id]--
				}
				trashedFound = false
			} else {
				target.Discard = append(target.Discard, id)
			}
		}
	},
}

func nocturneApplyHexID(id string, target, other *Player, kingdom *Kingdom) {
	if fn, ok := nocturneHexEffects[id]; ok {
		fn(target, other, kingdom)
	}
}

// nocturneHex receives a Hex (single target draws its own next Hex).
func nocturneHex(target, other *Player, kingdom *Kingdom) {
	id, ok := DrawHex(target, kingdom)
	if !ok {
		return
	}
	nocturneApplyHexID(id, target, other, kingdom)
}

// nocturneHexOpponent implements "each other player receives the next Hex":
// exactly one Hex is drawn and applied to the opponent (the engine carries
// a single opponent, so the same-Hex-to-all rule reduces to this one
// application in 2-player games). Skipped entirely when AttackBlocked.
func nocturneHexOpponent(owner, opponent *Player, kingdom *Kingdom) {
	if opponent == nil || AttackBlocked(opponent) {
		return
	}
	id, ok := DrawHex(opponent, kingdom)
	if !ok {
		return
	}
	nocturneApplyHexID(id, opponent, owner, kingdom)
}

// nocturneChooseTrash prefers the owner's trash priorities, then junk
// (Curse/Estate/Copper), then the alphabetically first hand card.
func nocturneChooseTrash(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities != nil && kingdom != nil {
		if id := owner.chooseTrashFromHand(opponent, kingdom, true); id != "" {
			return id
		}
	}
	for _, pref := range []string{"curse", "estate", "copper"} {
		if owner.Hand[pref] > 0 {
			return pref
		}
	}
	if ids := SortedHandIDs(owner); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// nocturneRevealTopDiscardUnwanted reveals the top n deck cards, discards
// Curses/Estates (oracle-style heuristic), and puts the rest back on top in
// their original reveal order. Shared by The Sun's Gift and Night Watchman.
func nocturneRevealTopDiscardUnwanted(owner *Player, n int) {
	revealed := revealTopNCards(owner, n)
	kept := make([]string, 0, len(revealed))
	for _, id := range revealed {
		if id == "curse" || id == "estate" {
			owner.Discard = append(owner.Discard, id)
		} else {
			kept = append(kept, id)
		}
	}
	for i := len(kept) - 1; i >= 0; i-- {
		owner.Deck = append([]string{kept[i]}, owner.Deck...)
	}
}

// nocturnePlayUnplayedAction plays one Action from hand that is not already
// in play (Conclave/Imp wording), skipping excludeID. It mirrors the
// hand/in-play bookkeeping of PlayActionFromHand but ignores the Action
// count, since Conclave/Imp grant the play themselves.
func nocturnePlayUnplayedAction(owner, opponent *Player, kingdom *Kingdom, excludeID string) bool {
	tryPlay := func(id string) bool {
		if id == "" || id == excludeID || owner.Hand[id] < 1 || !IsCard(id) {
			return false
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) || countInPlay(owner, id) > 0 || card.PlayAction == nil {
			return false
		}
		owner.Hand[id]--
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		card.PlayAction(owner, opponent, kingdom)
		return true
	}
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			if tryPlay(priority.CardID) {
				return true
			}
		}
	}
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if tryPlay(id) {
			return true
		}
	}
	return false
}

func init() {
	BoonDeckIDs = append(BoonDeckIDs, nocturneBoonIDs...)
	HexDeckIDs = append(HexDeckIDs, nocturneHexIDs...)
	registerNocturneCards()
}

func registerNocturneCards() {
	// --- Kingdom: Fate (Boons drawn from the real deck via nocturneBoon) ---

	// Bard ($4, Action-Fate): +$2, receive a Boon.
	RegisterCard(&Card{ID: "bard", Name: "Bard", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeFate), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		nocturneBoon(owner, opponent, kingdom)
	}})

	// Blessed Village ($4, Action-Fate): +1 Card, +2 Actions. On gain: take
	// a Boon, receive it now or at start of next turn. Approx (retained):
	// Boon applied on play instead of on gain; deferral choice omitted.
	RegisterCard(&Card{ID: "blessed_village", Name: "Blessed Village", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeFate), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		nocturneBoon(owner, opponent, kingdom)
	}})

	// Druid ($2, Action-Fate): +1 Buy, receive one of the 3 set-aside Boons.
	// Approx (retained): the 3 face-up setup Boons are not modelled; Druid
	// draws from the face-down Boon deck like other Fate cards. A real
	// choice needs setup-dealt state: 3 Boons set aside face-up at game
	// setup, a choice among them, and a replacement draw -- Kingdom holds
	// only the face-down Boon deck popped by DrawBoon. Wave-5: deliberately
	// NOT wired to ChooseMode("druid", ..., "deck") -- that mode would be
	// meaningless without the 3-choice set-aside state; skipped until
	// setup-dealt Boons exist.
	RegisterCard(&Card{ID: "druid", Name: "Druid", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeFate), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys++
		nocturneBoon(owner, opponent, kingdom)
	}})

	// Fool ($3, Action-Fate; module text): "If you aren't the player
	// with Lost in the Woods, take it, take 3 Boons, and receive the
	// Boons in any order." FAQ: playing Fool while holding Lost in the
	// Woods does nothing; a non-holder takes the state even from
	// another player (single holder: the previous holder's flag and
	// watcher are cleared here). There is no gain/buy trigger on the
	// printed card, so no OnGainEffect is registered. Approx
	// (retained): the 3 Boons resolve in deck order, not the player's
	// chosen order.
	// Lost in the Woods (module text): "At the start of your turn, you
	// may discard a card to receive a Boon"; it stays turn after turn
	// until another player takes it with Fool. Turn() has no state
	// turn-start step, so the holder's start-of-turn effect rides a
	// DurationMat "fool" watcher appended by this play (DurationMat-as-
	// state-watcher hack): Turn fires Fool's DurationEffect once per
	// entry at the holder's turn start, which discards one card
	// (heuristic worst card, always taken when able -- the printed
	// "may" is not modelled) to receive a Boon and keeps the entry
	// while the flag is held. Hack side effects: Cleanup's DurationMat
	// retention (snapshot counts by ID) keeps one physical Fool copy
	// in CardsInPlay on the turn it is played (and during the
	// opponent's intervening turn); DurationEffect moves that phantom
	// copy to discard at the holder's next turn start, and a steal
	// moves the previous holder's phantom at steal time. A flag set
	// directly via GainState without playing Fool gets no watcher
	// (this file is the only GainState("lost_in_the_woods") caller).
	RegisterCard(&Card{ID: "fool", Name: "Fool", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeFate), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.LostInTheWoods {
			return
		}
		if opponent != nil {
			opponent.LostInTheWoods = false
			RemoveDurationEntry(opponent, "fool")
			// Drop the previous holder's retained phantom Fool copy
			// (see DurationEffect note); its watcher is gone, so it
			// would otherwise linger in play until opponent cleanup.
			for i, id := range opponent.CardsInPlay {
				if id == "fool" {
					opponent.CardsInPlay = append(opponent.CardsInPlay[:i], opponent.CardsInPlay[i+1:]...)
					opponent.Discard = append(opponent.Discard, id)
					break
				}
			}
		}
		owner.GainState("lost_in_the_woods")
		watched := false
		for _, id := range owner.DurationMat {
			if id == "fool" {
				watched = true
				break
			}
		}
		if !watched {
			owner.DurationMat = append(owner.DurationMat, "fool")
		}
		for i := 0; i < 3; i++ {
			nocturneBoon(owner, opponent, kingdom)
		}
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Discard the phantom Fool retained by the watcher (above).
		for i, id := range owner.CardsInPlay {
			if id == "fool" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				owner.Discard = append(owner.Discard, id)
				break
			}
		}
		if !owner.LostInTheWoods {
			RemoveDurationEntry(owner, "fool")
			return
		}
		// No discard when the Boon deck is known exhausted (a
		// not-yet-initialized deck still draws via DrawBoon).
		if kingdom != nil && kingdom.boonDeckOK && len(kingdom.Boons) == 0 {
			return
		}
		if discardIfAble(owner, opponent, kingdom) {
			nocturneBoon(owner, opponent, kingdom)
		}
	}})

	// Pixie ($2, Action-Fate): +1 Card +1 Action, discard the top Boon; you
	// may trash this to receive that Boon twice. Approx (retained): the
	// first Boon is always received (real: only via trashing Pixie for
	// twice), and the trash-self heuristic needs a large hand; when it
	// fires, the SAME Boon is re-applied (TrashCardFromHand self-trash
	// follows the treasure_map precedent).
	// Wave-5: the self-trash is a may -- MayDo("pixie", ..., true), a
	// MayPriority "pixie" entry whose Condition is false denies it. The
	// hand>=4 condition stays part of the gate and is checked first, so
	// MayDo is only consulted (and an allow can only take effect) when
	// totalInHand(owner) >= 4; with no entry the default true preserves
	// the previous heuristic exactly.
	RegisterCard(&Card{ID: "pixie", Name: "Pixie", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeFate), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		id := nocturneBoon(owner, opponent, kingdom)
		if id != "" && kingdom != nil && owner.Hand["pixie"] > 0 && totalInHand(owner) >= 4 && owner.MayDo("pixie", opponent, kingdom, true) && owner.TrashCardFromHand(kingdom, "pixie", 1) {
			nocturneApplyBoonID(id, owner, opponent, kingdom)
		}
	}})

	// Sacred Grove ($5, Action-Fate): +1 Buy +$3, receive a Boon; if it
	// doesn't give +$1 each other player may receive it too (The Field's
	// and Forest's Gifts, the +$1 Boons, are not shared). Approx: the
	// opponent's "may" is always taken; the same Boon ID is re-applied.
	RegisterCard(&Card{ID: "sacred_grove", Name: "Sacred Grove", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeFate), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys++
		owner.Coins += 3
		if id := nocturneBoon(owner, opponent, kingdom); id != "" && id != "the_fields_gift" && id != "the_forests_gift" && opponent != nil {
			nocturneApplyBoonID(id, opponent, owner, kingdom)
		}
	}})

	// Tracker ($2, Action-Fate): +$1, receive a Boon. While in play, gained
	// cards may go on top of your deck. Approx: Boon only; the
	// while-in-play topdeck-on-gain rider is an observer-style trigger
	// with no hook (OnGainEffect fires on the gained card, not Tracker).
	RegisterCard(&Card{ID: "tracker", Name: "Tracker", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeFate), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins++
		nocturneBoon(owner, opponent, kingdom)
	}})

	// Idol ($5, Treasure-Attack-Fate, worth $2): odd number of Idols in
	// play (counting this) -> receive a Boon; even -> each other player
	// gains a Curse (skipped when AttackBlocked). PlayTreasureFull
	// supplies opponent/kingdom; quantity>1 parity is applied once for
	// the whole play (existing approximation).
	RegisterCard(&Card{ID: "idol", Name: "Idol", Cost: 5, Types: cardTypes(CardTypeTreasure, CardTypeAttack, CardTypeFate), Coin: 2, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 2 * quantity
		if (countInPlay(owner, "idol")+quantity)%2 == 1 {
			nocturneBoon(owner, opponent, kingdom)
		} else if opponent != nil && kingdom != nil && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// --- Kingdom: Doom (Hexes drawn from the real deck) ---

	// Cursed Village ($5, Action-Doom): +2 Actions, draw until you have 6
	// cards in hand. On gain: receive a Hex. Approx (retained): Hex drawn
	// and applied to self on play instead of on gain.
	RegisterCard(&Card{ID: "cursed_village", Name: "Cursed Village", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDoom), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 2
		for totalInHand(owner) < 6 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
		nocturneHex(owner, opponent, kingdom)
	}})

	// Leprechaun ($3, Action-Doom): gain a Gold. If you have exactly 7 cards
	// in play gain a Wish, otherwise receive a Hex. Approx: self is counted
	// as in play (+1) since PlayAction runs before it is appended.
	RegisterCard(&Card{ID: "leprechaun", Name: "Leprechaun", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDoom), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		_ = owner.Gain(kingdom, "gold", 1)
		if len(owner.CardsInPlay)+1 == 7 {
			_ = owner.Gain(kingdom, "wish", 1)
		} else {
			nocturneHex(owner, opponent, kingdom)
		}
	}})

	// Skulk ($4, Action-Attack-Doom): +1 Buy, each other player receives the
	// next Hex. On gain: gain a Gold. Approx (retained): on-gain Gold
	// omitted. Hex is one shared draw, skipped when AttackBlocked.
	RegisterCard(&Card{ID: "skulk", Name: "Skulk", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDoom), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys++
		nocturneHexOpponent(owner, opponent, kingdom)
	}})

	// Tormentor ($5, Action-Attack-Doom): +$2. If you have no other cards in
	// play gain an Imp, otherwise each other player receives the next Hex.
	// "No other cards in play" is CardsInPlay before this card is appended.
	RegisterCard(&Card{ID: "tormentor", Name: "Tormentor", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDoom), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if kingdom == nil {
			return
		}
		if len(owner.CardsInPlay) == 0 {
			_ = owner.Gain(kingdom, "imp", 1)
		} else {
			nocturneHexOpponent(owner, opponent, kingdom)
		}
	}})

	// Vampire ($5, Night-Attack-Doom; pure Night, no Action): each other
	// player receives the next Hex (skipped when AttackBlocked); gain a
	// card costing up to $5 other than a Vampire; exchange this for a Bat.
	// Exchange approx (spec'd): Gain a Bat to discard and decrement
	// Cards["vampire"] inside PlayAction. Timing quirk: PlayNightFromHand
	// still appends the Vampire to CardsInPlay after this effect, so at
	// Cleanup a physical Vampire returns to discard while ownership was
	// already decremented (net ownership exchange, pile counts correct:
	// Bat supply decremented by Gain, Vampire pile NOT incremented back).
	// Exchange only happens if the Bat Gain succeeds (pile non-empty).
	RegisterCard(&Card{ID: "vampire", Name: "Vampire", Cost: 5, Types: cardTypes(CardTypeNight, CardTypeAttack, CardTypeDoom), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		nocturneHexOpponent(owner, opponent, kingdom)
		if kingdom == nil {
			return
		}
		// Nil owner: fallback-only pick (no BuyPriority phase), as before.
		// Canonical picker also skips Potion/Debt cards (approved deviation:
		// the old fallback-only picker did not).
		if id := ChooseGainUpToCost(nil, nil, kingdom, 5, GainOptions{ExcludeID: "vampire"}); id != "" {
			_ = owner.Gain(kingdom, id, 1)
		}
		if owner.Gain(kingdom, "bat", 1) && owner.Cards["vampire"] > 0 {
			owner.Cards["vampire"]--
		}
	}})

	// Werewolf ($5, Action-Night-Attack-Doom hybrid; keeps Action): in the
	// Night phase each other player receives the next Hex; otherwise
	// +3 Cards. Approx mode heuristic (spec'd): the engine invokes the
	// same PlayAction from both phases with no phase context, so a hand
	// of 5+ cards uses draw mode and a smaller hand uses Hex mode.
	// Wave-5: ChooseMode("werewolf", ...) with modes "draw" (+3 Cards)
	// and "hex" (each other player receives the next Hex); the default
	// mode is that hand>=5 heuristic, computed before any draw, so with
	// no ModePriority entry the behaviour is unchanged. Any non-"draw"
	// mode falls through to the Hex branch.
	RegisterCard(&Card{ID: "werewolf", Name: "Werewolf", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeNight, CardTypeAttack, CardTypeDoom), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		defaultMode := "hex"
		if totalInHand(owner) >= 5 {
			defaultMode = "draw"
		}
		if owner.ChooseMode("werewolf", opponent, kingdom, defaultMode) == "draw" {
			owner.Draw(3)
			return
		}
		nocturneHexOpponent(owner, opponent, kingdom)
	}})

	// --- Kingdom: Night (pure Night cards have no Action type; played via
	// PlayNightFromHand/NightPhase. Werewolf above is the Action hybrid.) ---

	// Changeling ($3, Night): trash this; gain a copy of a card you have in
	// play. On-gain exchange (gain $3+ -> may exchange for Changeling)
	// omitted (observer-style trigger, no hook). Approx: only trashes self
	// if a copy target in play exists (highest-cost in-play card).
	RegisterCard(&Card{ID: "changeling", Name: "Changeling", Cost: 3, Types: cardTypes(CardTypeNight), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil || len(owner.CardsInPlay) == 0 {
			return
		}
		bestID, bestCost := "", -1
		for _, id := range owner.CardsInPlay {
			if IsCard(id) && MustCard(id).Cost > bestCost {
				bestID, bestCost = id, MustCard(id).Cost
			}
		}
		if bestID == "" {
			return
		}
		_ = owner.TrashCardFromHand(kingdom, "changeling", 1)
		_ = owner.Gain(kingdom, bestID, 1)
	}})

	// Cobbler ($5, Night-Duration): at the start of your next turn, gain a
	// card costing up to $4 to your hand. Remodelled: PlayAction only
	// appends Cobbler to DurationMat; DurationEffect (next Turn start)
	// gains to hand and removes the entry.
	RegisterCard(&Card{ID: "cobbler", Name: "Cobbler", Cost: 5, Types: cardTypes(CardTypeNight, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "cobbler")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		RemoveDurationEntry(owner, "cobbler")
		if id := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{}); id != "" {
			_ = owner.GainToHand(kingdom, id, 1)
		}
	}})

	// Crypt ($5, Night-Duration): set aside any number of Treasures in play
	// (face down under Crypt); while any remain, at the start of each turn
	// put one into your hand. Remodelled on the SetAside zone: PlayAction
	// removes in-play Treasures from CardsInPlay and appends their IDs to
	// SetAside (Cards ownership unchanged) and appends Crypt to
	// DurationMat. DurationEffect returns ONE Treasure per turn via
	// TakeFromSetAside and removes the mat entry when no Treasure remains
	// in SetAside (Crypt is then discarded at that turn's Cleanup, as
	// printed, since retention needs the mat entry). Attribution: SetAside
	// is a flat zone shared with other effects' set-asides, so Crypt takes
	// the FIRST Treasure-typed entry FIFO -- a Treasure set aside earlier
	// by another effect could be returned first, and another effect's
	// first-Treasure take could take a Crypt Treasure. (The former Exile
	// scratch storage is gone: genuinely exiled Treasures are never
	// returned by Crypt.) With several Crypts the Treasures pool and each
	// mat entry returns one per turn pooled FIFO until they run out, after
	// which the remaining entries are removed one per firing.
	RegisterCard(&Card{ID: "crypt", Name: "Crypt", Cost: 5, Types: cardTypes(CardTypeNight, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		kept := make([]string, 0, len(owner.CardsInPlay))
		for _, id := range owner.CardsInPlay {
			if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				owner.SetAside = append(owner.SetAside, id)
			} else {
				kept = append(kept, id)
			}
		}
		owner.CardsInPlay = kept
		owner.DurationMat = append(owner.DurationMat, "crypt")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		for _, id := range owner.SetAside {
			if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				owner.TakeFromSetAside(id)
				break
			}
		}
		remaining := false
		for _, id := range owner.SetAside {
			if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				remaining = true
				break
			}
		}
		if !remaining {
			RemoveDurationEntry(owner, "crypt")
		}
	}})

	// Den of Sin ($5, Night-Duration): at the start of your next turn +2
	// Cards. Remodelled via DurationMat/DurationEffect; the
	// gained-to-hand instruction is still omitted (gain destination is
	// decided by the gain code path, outside this file).
	RegisterCard(&Card{ID: "den_of_sin", Name: "Den of Sin", Cost: 5, Types: cardTypes(CardTypeNight, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "den_of_sin")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "den_of_sin")
		owner.Draw(2)
	}})

	// Devil's Workshop ($4, Night): if you gained 2+ cards this turn gain an
	// Imp; if you gained 1 gain a card costing up to $4; if you gained 0
	// gain a Gold. Exact amounts/destinations (gain to discard).
	RegisterCard(&Card{ID: "devils_workshop", Name: "Devil's Workshop", Cost: 4, Types: cardTypes(CardTypeNight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		switch n := len(owner.GainedThisTurn); {
		case n >= 2:
			_ = owner.Gain(kingdom, "imp", 1)
		case n == 1:
			if id := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{}); id != "" {
				_ = owner.Gain(kingdom, id, 1)
			}
		default:
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Exorcist ($4, Night): trash a card from your hand; gain a cheaper
	// Spirit (Will-o'-Wisp $0 / Imp $2 / Ghost $4) from a Spirit pile.
	// Approx: highest-cost cheaper Spirit with supply is gained to discard.
	// (Wish is not a Spirit and is not gainable here.)
	RegisterCard(&Card{ID: "exorcist", Name: "Exorcist", Cost: 4, Types: cardTypes(CardTypeNight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		cost := MustCard(trash).Cost
		for _, spirit := range []string{"ghost", "imp", "will_o_wisp"} {
			if kingdom.PileAvailable(spirit) && MustCard(spirit).Cost < cost {
				_ = owner.Gain(kingdom, spirit, 1)
				return
			}
		}
	}})

	// Ghost Town ($3, Night-Duration): at the start of your next turn +1 Card
	// +1 Action. Remodelled via DurationMat/DurationEffect; the
	// gained-to-hand instruction is still omitted (see Den of Sin).
	RegisterCard(&Card{ID: "ghost_town", Name: "Ghost Town", Cost: 3, Types: cardTypes(CardTypeNight, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "ghost_town")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "ghost_town")
		owner.Draw(1)
		owner.Actions++
	}})

	// Guardian ($2, Night-Duration): until your next turn, Attacks by other
	// players don't affect you; at the start of your next turn +$1; gained
	// to hand. Remodelled: PlayAction appends Guardian to DurationMat so
	// AttackBlocked (which scans DurationMat + CardsInPlay) blocks attacks
	// for real until the DurationEffect at next Turn start removes the
	// entry. The +$1 coin stays on NextTurnCoins, which Turn applies at
	// exactly that same start-of-next-turn moment before DurationEffects
	// (foundation hooks test pins NextTurnCoins on play). Gained-to-hand
	// omitted (see Den of Sin).
	RegisterCard(&Card{ID: "guardian", Name: "Guardian", Cost: 2, Types: cardTypes(CardTypeNight, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.NextTurnCoins++
		owner.DurationMat = append(owner.DurationMat, "guardian")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "guardian")
	}})

	// Monastery ($2, Night): for each card you've gained this turn, you may
	// trash a card from your hand or a Copper you have in play. Approx:
	// trashes from hand only (chooseTrashFromHand heuristic); in-play Copper
	// alternative omitted.
	RegisterCard(&Card{ID: "monastery", Name: "Monastery", Cost: 2, Types: cardTypes(CardTypeNight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.TrashUpToNCardsInHand(opponent, kingdom, len(owner.GainedThisTurn))
	}})

	// Night Watchman ($3, Night): look at the top 5 cards of your deck,
	// discard any number of them, put the rest back in any order; gained to
	// hand. Approx: discards only Curses/Estates (shared reveal heuristic),
	// rest back in original order; gained-to-hand omitted.
	RegisterCard(&Card{ID: "night_watchman", Name: "Night Watchman", Cost: 3, Types: cardTypes(CardTypeNight), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		nocturneRevealTopDiscardUnwanted(owner, 5)
	}})

	// Raider ($6, Night-Duration-Attack): each other player with 5+ cards in
	// hand discards a copy of a card you have in play; at the start of your
	// next turn +$3. Remodelled: +$3 via DurationMat/DurationEffect (entry
	// removed there); attack part skipped when AttackBlocked. Approx:
	// first matching in-play card (Raider itself counted as in play, per
	// wiki) is discarded; reveal-if-you-can't omitted.
	RegisterCard(&Card{ID: "raider", Name: "Raider", Cost: 6, Types: cardTypes(CardTypeNight, CardTypeAttack, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "raider")
		if opponent == nil || AttackBlocked(opponent) || totalInHand(opponent) < 5 {
			return
		}
		candidates := append(append([]string{}, owner.CardsInPlay...), "raider")
		for _, id := range candidates {
			if opponent.Hand[id] > 0 && opponent.DiscardCardFromHand(id, 1) {
				break
			}
		}
		_ = kingdom
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "raider")
		owner.Coins += 3
	}})

	// --- Kingdom: plain Action / Victory / Reaction ---

	// Cemetery ($4, Victory, 2 VP): on gain, trash up to 4 cards from hand.
	// Approx: on-gain trash omitted (no gain hook); 2 VP exact.
	RegisterCard(&Card{ID: "cemetery", Name: "Cemetery", Cost: 4, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 2 }})

	// Conclave ($4, Action): +$2. You may play an Action card from your hand
	// that you don't have a copy of in play; if you do, +1 Action.
	RegisterCard(&Card{ID: "conclave", Name: "Conclave", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if nocturnePlayUnplayedAction(owner, opponent, kingdom, "conclave") {
			owner.Actions++
		}
	}})

	// Faithful Hound ($2, Action-Reaction): +2 Cards when played (wiki:
	// like Moat). When you discard this from hand other than during
	// Clean-up, you may set it aside and put it into your hand at end of
	// turn. Remodelled via OnDiscardEffect: the just-discarded copy is
	// moved from the discard pile to the top of the deck immediately
	// (topDeckFromDiscard; Cards ownership unchanged). Timing deviation:
	// real return is to hand at end of turn, after Cleanup draw; here it
	// is topdecked at discard time, so it may be reshuffled/drawn sooner.
	// Cleanup's automatic hand discard does not fire OnDiscardEffect, as
	// printed. Wave-5: the "may" is MayDo("faithful_hound", ..., true)
	// queried on the discarding player (the reactor, i.e. owner here);
	// a MayPriority "faithful_hound" entry whose Condition is false
	// leaves the copy in the discard pile. With no entry the default
	// true preserves the previous always-taken behaviour.
	RegisterCard(&Card{ID: "faithful_hound", Name: "Faithful Hound", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
	}, OnDiscardEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.MayDo("faithful_hound", opponent, kingdom, true) {
			topDeckFromDiscard(owner, "faithful_hound")
		}
	}})

	// Necromancer ($4, Action): play a face-up non-Duration Action card from
	// the trash, leaving it there. Setup puts the 3 Zombies in the trash
	// (no setup hook here). Approx: a Zombie in trash if any, else any
	// non-Duration Action in trash, else a Zombie Spy stand-in is played;
	// the played card stays in the trash either way.
	RegisterCard(&Card{ID: "necromancer", Name: "Necromancer", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		play := func(id string) {
			if card := MustCard(id); card.PlayAction != nil && !card.HasType(CardTypeDuration) {
				card.PlayAction(owner, opponent, kingdom)
			}
		}
		if kingdom != nil {
			for _, id := range []string{"zombie_mason", "zombie_apprentice", "zombie_spy"} {
				if kingdom.Trash[id] > 0 {
					play(id)
					return
				}
			}
			ids := make([]string, 0, len(kingdom.Trash))
			for id, n := range kingdom.Trash {
				if n > 0 && IsCard(id) {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				card := MustCard(id)
				if card.HasType(CardTypeAction) && !card.HasType(CardTypeDuration) {
					play(id)
					return
				}
			}
		}
		play("zombie_spy")
	}})

	// Pooka ($5, Action): you may trash a Treasure other than Cursed Gold
	// from your hand for +4 Cards. Approx: trashes the lowest-cost such
	// Treasure in hand if any.
	RegisterCard(&Card{ID: "pooka", Name: "Pooka", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		bestID, bestCost := "", 1<<30
		for _, id := range SortedHandIDs(owner) {
			card := MustCard(id)
			if card.HasType(CardTypeTreasure) && id != "cursed_gold" && card.Cost < bestCost {
				bestID, bestCost = id, card.Cost
			}
		}
		if bestID != "" && owner.TrashCardFromHand(kingdom, bestID, 1) {
			owner.Draw(4)
		}
		_ = opponent
	}})

	// Secret Cave ($3, Action-Duration): +1 Card +1 Action. You may discard
	// 3 cards; if you did, at the start of your next turn +$3 (and this
	// stays in play until then). Remodelled: on a successful 3-card
	// discard, PlayAction appends Secret Cave to DurationMat and
	// DurationEffect pays +$3 and removes the entry; heuristic (retained):
	// discard 3 whenever holding 3+ cards.
	RegisterCard(&Card{ID: "secret_cave", Name: "Secret Cave", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		if totalInHand(owner) < 3 {
			return
		}
		discarded := 0
		for discarded < 3 {
			id := chooseDiscardCard(owner, opponent, kingdom, false)
			if id == "" || !owner.DiscardCardFromHand(id, 1) {
				break
			}
			discarded++
		}
		if discarded == 3 {
			owner.DurationMat = append(owner.DurationMat, "secret_cave")
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "secret_cave")
		owner.Coins += 3
	}})

	// Shepherd ($4, Action): +1 Action. Discard any number of Victory cards,
	// revealing them; +2 Cards per card discarded. Approx choice: discards
	// all Victory cards in hand (wiki-exact amount per card).
	RegisterCard(&Card{ID: "shepherd", Name: "Shepherd", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
		victory := 0
		for _, id := range SortedHandIDs(owner) {
			if MustCard(id).HasType(CardTypeVictory) {
				n := owner.Hand[id]
				if owner.DiscardCardFromHand(id, n) {
					victory += n
				}
			}
		}
		owner.Draw(2 * victory)
	}})

	// Tragic Hero ($5, Action): +3 Cards +1 Buy. If you have 8+ cards in
	// hand, trash this and gain a Treasure. Approx: gains the buy-priority
	// Treasure, else Gold/Silver/Copper in that order.
	RegisterCard(&Card{ID: "tragic_hero", Name: "Tragic Hero", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		owner.Buys++
		if totalInHand(owner) < 8 || kingdom == nil {
			return
		}
		_ = owner.TrashCardFromHand(kingdom, "tragic_hero", 1)
		id := owner.chooseBuyUpToCost(opponent, kingdom, 1<<30, true)
		if id == "" {
			for _, fallback := range []string{"gold", "silver", "copper"} {
				if kingdom.PileAvailable(fallback) {
					id = fallback
					break
				}
			}
		}
		if id != "" {
			_ = owner.Gain(kingdom, id, 1)
		}
	}})

	// --- Heirlooms (Treasure; starting-Copper replacement not selected by
	// RunGame, see header: setup.go InitializeVariant can replace the 7
	// starting Coppers with a Heirloom but game.go never selects one).
	// Costs/values per wiki/Dominion Strategy card list. ---

	// Cursed Gold (Heirloom for Pooka): worth $3; when you play this, gain
	// a Curse. PlayTreasureFull gains a real Curse from supply to discard
	// per copy (skipped when kingdom is nil, i.e. direct
	// PlayTreasureFromHand calls, which pass no kingdom).
	RegisterCard(&Card{ID: "cursed_gold", Name: "Cursed Gold", Cost: 4, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 3, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			_ = owner.Gain(kingdom, "curse", 1)
		}
	}})

	// Goat (Heirloom for Pixie): worth $1; when you play this, you may trash
	// a card from hand. PlayTreasureFull trashes via TrashCardFromHand
	// (kingdom Trash incremented, OnTrashEffect fires); heuristic pick:
	// Curse, else Estate, else Copper, per copy, when kingdom is present.
	RegisterCard(&Card{ID: "goat", Name: "Goat", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 1, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			for _, id := range []string{"curse", "estate", "copper"} {
				if owner.Hand[id] > 0 && owner.TrashCardFromHand(kingdom, id, 1) {
					break
				}
			}
		}
	}})

	// Haunted Mirror (Heirloom for Cemetery): worth $1; when you trash
	// this, you may discard an Action card to gain a Ghost. OnTrashEffect
	// (fires per copy via TrashCardFromHand; nil-checks kingdom):
	// heuristic discards the alphabetically first Action in hand, then
	// gains a Ghost to discard.
	RegisterCard(&Card{ID: "haunted_mirror", Name: "Haunted Mirror", Cost: 0, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, OnTrashEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for _, id := range SortedHandIDs(owner) {
			if MustCard(id).HasType(CardTypeAction) {
				if owner.DiscardCardFromHand(id, 1) {
					_ = owner.Gain(kingdom, "ghost", 1)
				}
				return
			}
		}
	}})

	// Lucky Coin (Heirloom for Fool; printed cost $4): worth $1; when you
	// play this, gain a Silver. PlayTreasureFull gains a real Silver from
	// supply per copy -- to HAND per coordinator spec (printed "gain" is
	// to discard; destination deviation noted).
	RegisterCard(&Card{ID: "lucky_coin", Name: "Lucky Coin", Cost: 4, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 1, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			_ = owner.GainToHand(kingdom, "silver", 1)
		}
	}})

	// Magic Lamp (Heirloom for Secret Cave): worth $1; when you play this,
	// if there are at least 6 cards you have exactly 1 copy of in play
	// (counting this), trash this and gain 3 Wishes. PlayTreasureFull:
	// the Lamp itself is counted (+1) because this hook runs before the
	// hand->in-play move; singleton IDs in CardsInPlay are counted
	// exactly. Self-trash is manual (kingdom.AddTrash + Cards--) with
	// Hand left for playTreasureFromHand to decrement, so Hand never goes
	// negative (manual trashes do not fire OnTrashEffect -- the Lamp has
	// none). Approx: one condition check per play call, applied per copy.
	RegisterCard(&Card{ID: "magic_lamp", Name: "Magic Lamp", Cost: 0, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 1, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		if kingdom == nil {
			return
		}
		counts := map[string]int{}
		for _, id := range owner.CardsInPlay {
			counts[id]++
		}
		singletons := 1 // this Lamp itself
		for _, n := range counts {
			if n == 1 {
				singletons++
			}
		}
		if singletons < 6 {
			return
		}
		for i := 0; i < quantity; i++ {
			kingdom.AddTrash("magic_lamp", 1)
			if owner.Cards != nil && owner.Cards["magic_lamp"] > 0 {
				owner.Cards["magic_lamp"]--
			}
			_ = owner.GainToHand(kingdom, "wish", 3)
		}
	}})

	// Pasture (Heirloom for Shepherd): Treasure-Victory, worth $1 and 1 VP
	// per Estate you have.
	RegisterCard(&Card{ID: "pasture", Name: "Pasture", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeVictory, CardTypeHeirloom), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, Points: func(owner *Player) int { return owner.Cards["estate"] }})

	// Pouch (Heirloom for Tracker): worth $1 and +1 Buy when played.
	RegisterCard(&Card{ID: "pouch", Name: "Pouch", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeHeirloom), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
		owner.Buys += quantity
	}})

	// --- Non-supply extras: Spirits, Zombies, Wishes, Bat. Auto-supply
	// gives each a pile (documented simplification); * costs are not
	// buyable in the real game. ---

	// Bat ($2*, Night; from Vampire): trash up to 2 cards from your hand; if
	// you trashed 1+, exchange this for a Vampire. Approx (retained):
	// replaces the exchange with gaining a Vampire to discard (self
	// return-to-pile omitted; PlayAction runs before the hand->in-play
	// move, like Wish).
	RegisterCard(&Card{ID: "bat", Name: "Bat", Cost: 2, Types: cardTypes(CardTypeNight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		trashed := 0
		for trashed < 2 {
			id := owner.chooseTrashFromHand(opponent, kingdom, true)
			if id == "" || !owner.TrashCardFromHand(kingdom, id, 1) {
				break
			}
			trashed++
		}
		if trashed > 0 {
			_ = owner.Gain(kingdom, "vampire", 1)
		}
	}})

	// Ghost ($4*, Night-Duration-Spirit; from Cemetery/Exorcist): reveal
	// cards until you reveal an Action, discard the rest, set aside the
	// Action; at the start of your next turn play it twice. Remodelled on
	// SetAside + DurationMat: PlayAction sets the found Action aside
	// (Cards ownership unchanged) and appends Ghost to DurationMat -- only
	// when an Action was found; if deck+discard hold no Action, nothing is
	// set aside, no mat entry is appended, and the played Ghost is
	// discarded at this turn's Cleanup instead of staying until next turn
	// start (Ghost has no in-play rider, so only cards-in-play counts
	// during the opponent's intervening turn can notice). DurationEffect
	// (next Turn start, once per mat entry) removes the set-aside Action,
	// appends it to CardsInPlay ONCE (one physical copy -- appending per
	// play would duplicate it into the discard pile at Cleanup) and
	// invokes its PlayAction twice, then removes the mat entry so Ghost
	// is discarded at that turn's Cleanup. Attribution is FIFO over the
	// shared flat SetAside zone: the first Action-typed entry is taken, so
	// another effect's set-aside Action queued earlier (Gear/Haven-style)
	// could be taken instead, and takes by other effects could take
	// Ghost's. Bookkeeping deviation: the copy is appended before both
	// plays, so "cards in play" counts inside the played Action include
	// the Action itself on the first play (PlayActionFromHand effects
	// normally run before the played card is appended). Note: a
	// Duration Action found this way appends its own DurationMat entry
	// when played and so correctly survives that Cleanup via retention.
	// (Spirit type has no CardType constant and is not set.)
	RegisterCard(&Card{ID: "ghost", Name: "Ghost", Cost: 4, Types: cardTypes(CardTypeNight, CardTypeDuration, CardTypeSpirit), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				return
			}
			if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				owner.SetAside = append(owner.SetAside, id)
				owner.DurationMat = append(owner.DurationMat, "ghost")
				return
			}
			owner.Discard = append(owner.Discard, id)
		}
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		RemoveDurationEntry(owner, "ghost")
		id, ok := PopSetAside(owner, func(cand string) bool {
			return IsCard(cand) && MustCard(cand).HasType(CardTypeAction)
		})
		if !ok {
			return
		}
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		if fn := MustCard(id).PlayAction; fn != nil {
			fn(owner, opponent, kingdom)
			fn(owner, opponent, kingdom)
		}
	}})

	// Imp ($2*, Action-Spirit; from Devil's Workshop/Tormentor/Exorcist):
	// +2 Cards; you may play an Action card from your hand that you don't
	// have a copy of in play.
	RegisterCard(&Card{ID: "imp", Name: "Imp", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeSpirit), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		nocturnePlayUnplayedAction(owner, opponent, kingdom, "imp")
	}})

	// Wish ($0*, Action; from Leprechaun/Secret Cave/Magic Lamp): +1 Action;
	// return this to its pile; if you did, gain a card costing up to $6 to
	// your hand. Approx: return-to-pile omitted (PlayActionFromHand would
	// double-decrement hand); gain-to-hand up to $6 exact bound.
	RegisterCard(&Card{ID: "wish", Name: "Wish", Cost: 0, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions++
		if kingdom == nil {
			return
		}
		id := owner.chooseBuyUpToCost(opponent, kingdom, 6, false)
		if id == "" {
			// Nil owner: fallback-only pick (no BuyPriority phase), as before.
			// Canonical picker also skips Potion/Debt cards (approved
			// deviation: the old fallback-only picker did not).
			id = ChooseGainUpToCost(nil, nil, kingdom, 6, GainOptions{})
		}
		if id != "" {
			_ = owner.GainToHand(kingdom, id, 1)
		}
	}})

	// Will-o'-Wisp ($0*, Action-Spirit; from Exorcist/Boons): +1 Card +1
	// Action; reveal the top card of your deck - if it costs $2 or less put
	// it into your hand. Approx: a revealed card costing more is discarded.
	RegisterCard(&Card{ID: "will_o_wisp", Name: "Will-o'-Wisp", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeSpirit), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if IsCard(id) && MustCard(id).Cost <= 2 {
			owner.Hand[id]++
		} else {
			owner.Discard = append(owner.Discard, id)
		}
	}})

	// Zombie Apprentice ($3, Action-Zombie; played by Necromancer): you may
	// trash an Action card from your hand for +3 Cards and +1 Action.
	RegisterCard(&Card{ID: "zombie_apprentice", Name: "Zombie Apprentice", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeZombie), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		bestID, bestCost := "", 1<<30
		for _, id := range SortedHandIDs(owner) {
			card := MustCard(id)
			if card.HasType(CardTypeAction) && card.Cost < bestCost {
				bestID, bestCost = id, card.Cost
			}
		}
		if bestID != "" && owner.TrashCardFromHand(kingdom, bestID, 1) {
			owner.Draw(3)
			owner.Actions++
		}
		_ = opponent
	}})

	// Zombie Mason ($3, Action-Zombie; played by Necromancer): trash the top
	// card of your deck; you may gain a card costing up to $1 more than it.
	RegisterCard(&Card{ID: "zombie_mason", Name: "Zombie Mason", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeZombie), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		kingdom.AddTrash(id, 1)
		owner.Cards[id]--
		maxCost := 0
		if IsCard(id) {
			maxCost = MustCard(id).Cost + 1
		}
		gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false)
		if gain == "" {
			// Nil owner: fallback-only pick (no BuyPriority phase), as before.
			// Canonical picker also skips Potion/Debt cards (approved
			// deviation: the old fallback-only picker did not).
			gain = ChooseGainUpToCost(nil, nil, kingdom, maxCost, GainOptions{})
		}
		if gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Zombie Spy ($3, Action-Zombie; played by Necromancer): +1 Card +1
	// Action; look at the top card of your deck - discard it or put it back.
	// Approx choice: discard Curses/Victory cards, put others back on top.
	RegisterCard(&Card{ID: "zombie_spy", Name: "Zombie Spy", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeZombie), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if id == "curse" || (IsCard(id) && MustCard(id).HasType(CardTypeVictory)) {
			owner.Discard = append(owner.Discard, id)
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})
}
