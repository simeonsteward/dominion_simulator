package core

import (
	"sort"
	"strings"
)

// Guilds (2013) — 13 Kingdom cards. Texts verified against
// dominionstrategy.miraheze.org/wiki/Guilds and individual card pages
// (Candlestick Maker, Stonemason, Doctor, Masterpiece, Advisor, Plaza,
// Taxman, Herald, Baker, Butcher, Journeyman, Merchant Guild, Soothsayer).
// Cornucopia & Guilds 2nd-edition replacements (Bag of Gold etc.) are
// intentionally excluded — they belong to another expansion file.
//
// Engine approximations (documented, effects themselves are exact):
//   - Overpay: PurchasePhase (player.go) now honours Player.OverpayCap:
//     with OverpayCap > 0 it spends min(leftover coins after the base
//     cost, OverpayCap) and passes that amount as "overpaid"; with
//     OverpayCap == 0 (the default, unchanged) it spends ALL leftover
//     coins, the legacy behaviour. A strategy that wants to limit its
//     overpay sets Player.OverpayCap before the Buy phase; the cap is a
//     maximum, not an exact chosen amount — OverpayCap=N overpays
//     min(leftover, N), so a chosen amount is honoured only up to the
//     coins actually left, and choosing $0 cannot be expressed at all
//     (OverpayCap == 0 means unlimited, above): an exact-$0 overpay
//     choice needs a sentinel change in PurchasePhase (a separate
//     has-cap flag or a negative sentinel, so 0 can mean "overpay
//     nothing") — that is a Wave-5 candidate in player.go, not
//     fixable from this card file. The per-$1 exactness below is
//     unaffected. Whatever amount is passed in,
//     each OverpayEffect below applies its printed effect exactly for
//     that amount (wikitext-verified): Stonemason gains 2 Action cards
//     each costing exactly the overpaid amount (and nothing at $0
//     overpaid), Doctor looks at the top card once per $1, Herald puts
//     one discard card on top of the deck per $1, and Masterpiece
//     gains a Silver per $1.
//   - Coffers: spending all Coffers into Coins at Buy-phase start is
//     handled by the coordinator in PurchasePhase, not here. Merchant
//     Guild is coordinator-handled there too (see its registration):
//     one Coffer per Merchant Guild copy in play per buy, which
//     differs from its printed "per card gained in the Buy phase" in
//     the buy-vs-gain cases noted at the card. Wave 3's
//     EndOfBuyEffect does not fix this from here: it fires only for
//     owned Projects (landscapes.go fireEndOfBuyProjectEffects, via
//     player.go endOfBuyPhase, whose other half is
//     CallReserve("end_of_buy") for TavernMat cards) — Merchant
//     Guild is an in-play Action, neither a Project nor a Reserve
//     card, so an EndOfBuyEffect on it would never fire. The
//     coordinator per-buy mechanic therefore stays documented.
//   - Attacks: Taxman and Soothsayer consult AttackBlocked(opponent)
//     for their opponent-facing part only; the owner's own
//     trash/gain (Taxman) or Gold gain (Soothsayer) is unaffected.
//   - Wave-5 choice policy (choices.go): Plaza's may-toggle,
//     Butcher's Coffers spend amount, and Doctor's/Journeyman's named
//     card are policy points; with no May/Mode/AmountPriority entries
//     their defaults reproduce the previous heuristics exactly
//     (Plaza discards only a Treasure worth <= $1, Butcher spends ALL
//     Coffers, Journeyman names the most-owned card, Doctor names via
//     trash priorities / most-common). Doctor/Journeyman naming
//     encoding: the ModePriority Mode string is the card ID to name —
//     if the chosen mode IsCard it is used (lower-cased to the
//     canonical ID), otherwise the heuristic pick is used, so an
//     unknown/empty mode falls back safely.
//   - Choices with no card-level policy point stay heuristic, as
//     documented at each card: Advisor's opponent discards the
//     weakest revealed card (the opponent's simulated choice, not
//     the owner's May/Mode/Amount decision), Herald's overpay
//     topdeck pick is LIFO by discard order (a which-card pick),
//     Stonemason/Masterpiece (and Doctor/Herald) overpay amounts are
//     decided in PurchasePhase via OverpayCap, not in PlayAction,
//     Doctor's overpay trash/discard/keep per revealed card stays
//     heuristic, and Plaza's WHICH Treasure to discard stays the
//     <=$1 heuristic (MayDo only toggles whether to discard at all;
//     choosing the Treasure itself awaits a card-choice API).
//   - Baker's Setup rule is WIRED in RunGame (game.go): after the
//     seeded kingdom is restricted, `kingdom.PileCount("baker") > 0`
//     starts each player with Coffers == 1 before their first turn.
//     It is deliberately not faked in Baker's PlayAction, which gives
//     exactly its printed on-play +1 Card/+1 Action/+1 Coffers.

func init() {
	registerGuildsCards()
}

func registerGuildsCards() {
	RegisterCard(&Card{ID: "candlestick_maker", Name: "Candlestick Maker", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.Buys += 1
		owner.Coffers += 1
	}})

	RegisterCard(&Card{ID: "stonemason", Name: "Stonemason", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		maxCost := MustCard(trash).Cost - 1 // strictly cheaper than trashed
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		for i := 0; i < 2; i++ {
			if gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}, OverpayEffect: func(owner, _ *Player, kingdom *Kingdom, overpaid int) {
		// Wave-5: the overpay amount itself has no card-level
		// ChooseAmount point — it is decided in PurchasePhase via
		// OverpayCap (see header); this effect applies exactly per
		// the amount passed in.
		// Gain 2 Action cards each costing exactly the overpaid amount
		// (the total overpaid, not per-$1). Buying Stonemason with no
		// coins left over is not overpaying and gains nothing, so
		// $0-cost Actions cannot be gained this way.
		if overpaid <= 0 {
			return
		}
		for i := 0; i < 2; i++ {
			if gain := guildsExactCostAction(owner, kingdom, overpaid); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})

	RegisterCard(&Card{ID: "doctor", Name: "Doctor", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5: naming is a ModeChoice whose Mode string is the
		// card ID to name; the default is the heuristic pick
		// (trash priorities / most-common). An unknown/empty mode
		// IsCard-fails and falls back to that heuristic.
		heuristic := guildsDoctorNamedCard(owner)
		named := owner.ChooseMode("doctor", opponent, kingdom, heuristic)
		if !IsCard(named) {
			named = heuristic
		} else {
			named = strings.ToLower(named)
		}
		revealed := revealTopNCards(owner, 3)
		kept := make([]string, 0, len(revealed))
		for _, id := range revealed {
			if id == named {
				kingdom.AddTrash(id, 1)
				owner.Cards[id]--
			} else {
				kept = append(kept, id)
			}
		}
		// Put the rest back on top of the deck in reveal order.
		owner.Deck = append(kept, owner.Deck...)
	}, OverpayEffect: func(owner, _ *Player, kingdom *Kingdom, overpaid int) {
		// Per $1 overpaid: look at the top card; trash it, discard it,
		// or put it back. Putting it back means the next iteration looks
		// at the same card again, exactly as the rules describe.
		// Wave-5: the overpay amount is decided in PurchasePhase
		// (OverpayCap), and this per-card trash/discard/keep choice
		// stays heuristic — no card-choice policy API exists for it.
		for i := 0; i < overpaid; i++ {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				return
			}
			switch {
			case id == "curse" || id == "estate" || id == "copper":
				// Heuristic: trash weak cards.
				kingdom.AddTrash(id, 1)
				owner.Cards[id]--
			case MustCard(id).HasType(CardTypeVictory):
				// Heuristic: discard other Victory cards off the top.
				owner.Discard = append(owner.Discard, id)
			default:
				// Heuristic: keep useful Actions/Treasures on top.
				owner.Deck = append([]string{id}, owner.Deck...)
			}
		}
	}})

	RegisterCard(&Card{ID: "masterpiece", Name: "Masterpiece", Cost: 3, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, OverpayEffect: func(owner, _ *Player, kingdom *Kingdom, overpaid int) {
		// Wave-5: overpay amount is decided in PurchasePhase via
		// OverpayCap, not a card-level point (see Stonemason).
		// Gain a Silver per $1 overpaid.
		for i := 0; i < overpaid; i++ {
			_ = owner.Gain(kingdom, "silver", 1)
		}
	}})

	RegisterCard(&Card{ID: "advisor", Name: "Advisor", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 3)
		if len(revealed) == 0 {
			return
		}
		// The player to the left chooses one to discard. Simulator
		// heuristic: opponent discards the weakest (curse, then Victory,
		// then Copper, then lowest cost); the rest go into your hand.
		// Wave-5: deliberately no policy point — this is the
		// opponent's simulated choice, not the owner's decision, so
		// neither player's May/Mode/Amount priorities are consulted.
		discardIdx := guildsAdvisorDiscardIndex(revealed)
		for i, id := range revealed {
			if i == discardIdx {
				owner.Discard = append(owner.Discard, id)
			} else {
				owner.Hand[id]++
			}
		}
	}})

	RegisterCard(&Card{ID: "plaza", Name: "Plaza", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		// You may discard a Treasure for +1 Coffers. Wave-5:
		// MayDo("plaza", default true) is the may-toggle; with no
		// MayPriority entry the default heuristic applies — only
		// discard a cheap Treasure (worth <= $1, cheapest first);
		// discarding Silver/Gold for one Coffer is not simulated.
		// WHICH Treasure to discard stays that heuristic (a choice
		// point for a later card-choice API); MayDo only decides
		// whether to discard at all.
		if treasure := guildsPlazaTreasure(owner); treasure != "" && owner.MayDo("plaza", opponent, kingdom, true) {
			if owner.DiscardCardFromHand(treasure, 1) {
				owner.Coffers += 1
			}
		}
	}})

	RegisterCard(&Card{ID: "taxman", Name: "Taxman", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := guildsTaxmanTreasure(owner, opponent, kingdom)
		if trash == "" {
			return // trashing is optional; no gain and no attack effect
		}
		trashedCost := MustCard(trash).Cost
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		// Each other player with 5+ cards in hand discards a copy.
		// Attack part only: AttackBlocked (e.g. Moat in hand) spares
		// the opponent; the owner's trash above and gain below are
		// unaffected.
		if opponent != nil && !AttackBlocked(opponent) && totalInHand(opponent) >= 5 && opponent.Hand[trash] > 0 {
			_ = opponent.DiscardCardFromHand(trash, 1)
		}
		// Gain a Treasure costing up to $3 more than the trashed one,
		// onto the top of your deck.
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, trashedCost+3, true); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
	}})

	RegisterCard(&Card{ID: "herald", Name: "Herald", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if MustCard(id).HasType(CardTypeAction) {
			// Play it for free: Herald's +1 Action pays for it, so the
			// net Action count matches the real card.
			owner.Hand[id]++
			_ = owner.PlayActionFromHand(id, opponent, kingdom)
		} else {
			// Revealed non-Actions return to the top of the deck.
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}, OverpayEffect: func(owner, _ *Player, kingdom *Kingdom, overpaid int) {
		// Per $1 overpaid, put a card from the discard pile on top of
		// the deck. Heuristic: most recently discarded card first.
		// Wave-5: unmigrated — which discard card to topdeck is a
		// which-card pick (via discard order) with no card-choice
		// policy API, and the overpay amount itself is decided in
		// PurchasePhase via OverpayCap; LIFO heuristic stays.
		for i := 0; i < overpaid && len(owner.Discard) > 0; i++ {
			last := len(owner.Discard) - 1
			id := owner.Discard[last]
			owner.Discard = owner.Discard[:last]
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})

	RegisterCard(&Card{ID: "baker", Name: "Baker", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		// Printed on-play effect only. The Setup rule (each player
		// starts with +1 Coffers when Baker is in the kingdom) is
		// WIRED in RunGame (game.go: PileCount("baker") > 0 grants
		// each player a Coffer at setup); it must not be faked here.
		owner.Draw(1)
		owner.Actions += 1
		owner.Coffers += 1
	}})

	RegisterCard(&Card{ID: "butcher", Name: "Butcher", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coffers += 2
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return // no trash, no gain (Coffers just gained are kept)
		}
		trashedCost := MustCard(trash).Cost
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		// Wave-5: ChooseAmount("butcher", max=current Coffers after
		// the +2 above, default=spend ALL of them, including the 2
		// just gained). Max is computed at call time — after the
		// +2 and the successful trash, before spending — and
		// ChooseAmount clamps to [0, max]; the gain cap is exactly
		// trashed cost + Coffers spent. With no AmountPriority
		// entry this is the previous spend-all behaviour.
		spent := owner.ChooseAmount("butcher", opponent, kingdom, owner.Coffers, owner.Coffers)
		owner.Coffers -= spent
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, trashedCost+spent, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	RegisterCard(&Card{ID: "journeyman", Name: "Journeyman", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5: same naming encoding as Doctor — the
		// ModePriority Mode string for "journeyman" is the card ID
		// to name; the default heuristic is the card you own most
		// copies of, and an unknown/empty mode IsCard-fails and
		// falls back to it.
		heuristic := mostCommonCard(owner)
		named := owner.ChooseMode("journeyman", opponent, kingdom, heuristic)
		if !IsCard(named) {
			named = heuristic
		} else {
			named = strings.ToLower(named)
		}
		// Reveal until 3 cards without the named name are revealed (or
		// all cards are revealed). Non-named cards go to hand, named
		// cards are discarded. The iteration cap (total owned cards)
		// prevents reshuffling from looping forever on an all-named deck.
		total := 0
		for _, n := range owner.Cards {
			total += n
		}
		found := 0
		for revealed := 0; revealed < total && found < 3; revealed++ {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if id == named {
				owner.Discard = append(owner.Discard, id)
			} else {
				owner.Hand[id]++
				found++
			}
		}
	}})

	RegisterCard(&Card{ID: "merchant_guild", Name: "Merchant Guild", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		// Printed: +1 Buy, +$1, and at the end of the Buy phase
		// +1 Coffers per card gained during the Buy phase, per copy
		// in play (two copies count twice; one copy played twice
		// counts once). The Buy-phase part is coordinator-handled in
		// PurchasePhase (player.go), which counts "merchant_guild"
		// copies in CardsInPlay and adds that many Coffers per BUY,
		// immediately after the buy's gain — not here: a self
		// OnBuyEffect would fire only when Merchant Guild itself is
		// bought, the wrong trigger. Wave 3's EndOfBuyEffect cannot
		// hook it from this file either (verified in landscapes.go /
		// player.go): endOfBuyPhase fires EndOfBuyEffects only for
		// owned Projects (fireEndOfBuyProjectEffects over p.Projects),
		// then CallReserve("end_of_buy") for TavernMat cards.
		// Merchant Guild is an in-play Action — neither a Project nor
		// a Reserve card — so its EndOfBuyEffect would never fire.
		// Kept as-is; buy-vs-gain nuance where the two diverge:
		// cards gained in the Buy phase without being bought (e.g.
		// Masterpiece/Stonemason overpay gains made later in the same
		// PurchasePhase) earn no Merchant Guild Coffer in the
		// coordinator, though the printed text counts all Buy-phase
		// gains; conversely the coordinator counts a buy without
		// checking the gain's result (PurchasePhase ignores it).
		// Buy-phase Event/Project landscape buys earn none under
		// both readings (they are not gained cards), and Action-phase
		// gains (e.g. Butcher) correctly earn none either way.
		// Immediate-per-buy vs end-of-phase timing is immaterial in
		// this engine because Coffers are only converted to Coins at
		// the start of PurchasePhase, so mid-phase Coffers cannot be
		// spent in the same phase under either timing.
		owner.Buys += 1
		owner.Coins += 1
	}})

	RegisterCard(&Card{ID: "soothsayer", Name: "Soothsayer", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = owner.Gain(kingdom, "gold", 1)
		// Attack part only: a blocked defender (e.g. Moat in hand)
		// gains no Curse and draws nothing; the owner's Gold gain
		// above is unaffected. As printed, the draw happens only
		// if the Curse gain succeeded.
		if opponent != nil && !AttackBlocked(opponent) {
			if opponent.Gain(kingdom, "curse", 1) {
				opponent.Draw(1)
			}
		}
	}})
}

// guildsExactCostAction returns a supply card costing exactly cost that is
// an Action, preferring the owner's BuyPriority order. Deterministic
// (alphabetical) fallback matches gainByExactCost's convention.
func guildsExactCostAction(owner *Player, kingdom *Kingdom, cost int) string {
	if owner != nil && owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			card := MustCard(priority.CardID)
			pile := kingdom.Supply[priority.CardID]
			if pile != nil && pile.Count > 0 && card.Cost == cost && card.HasType(CardTypeAction) {
				return priority.CardID
			}
		}
	}
	candidates := make([]string, 0)
	for cardID, pile := range kingdom.Supply {
		card := MustCard(cardID)
		if pile.Count > 0 && card.Cost == cost && card.HasType(CardTypeAction) {
			candidates = append(candidates, cardID)
		}
	}
	sort.Strings(candidates)
	if len(candidates) == 0 {
		return ""
	}
	return candidates[0]
}

// guildsDoctorNamedCard picks Doctor's named card heuristically: the first
// card from the owner's trash priorities that they own, else their
// most-common card.
func guildsDoctorNamedCard(owner *Player) string {
	if owner.Priorities != nil {
		for _, ordered := range [][]CardCondition{owner.Priorities.BeneficialTrashPriority, owner.Priorities.TrashPriority} {
			for _, priority := range ordered {
				if owner.Cards[priority.CardID] > 0 {
					return priority.CardID
				}
			}
		}
	}
	return mostCommonCard(owner)
}

// guildsAdvisorDiscardIndex implements the simulated opponent choice for
// Advisor: discard the weakest revealed card (Curse, then Victory, then
// Copper, then lowest cost).
func guildsAdvisorDiscardIndex(revealed []string) int {
	for i, id := range revealed {
		if id == "curse" {
			return i
		}
	}
	for i, id := range revealed {
		if MustCard(id).HasType(CardTypeVictory) {
			return i
		}
	}
	for i, id := range revealed {
		if id == "copper" {
			return i
		}
	}
	best := 0
	for i, id := range revealed {
		if MustCard(id).Cost < MustCard(revealed[best]).Cost {
			best = i
		}
	}
	return best
}

// guildsPlazaTreasure returns the cheapest Treasure worth at most $1 in
// hand (Bank excluded: its printed Coin value is dynamic), or "".
func guildsPlazaTreasure(owner *Player) string {
	best := ""
	bestCoin := 2 // qualifying Treasures are worth strictly less than this
	for id, n := range owner.Hand {
		if n <= 0 || id == "bank" {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeTreasure) && card.Coin < bestCoin {
			best = id
			bestCoin = card.Coin
		}
	}
	return best
}

// guildsTaxmanTreasure picks the Treasure to trash for Taxman using the
// owner's trash priorities, falling back to the lowest-value Treasure.
func guildsTaxmanTreasure(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities != nil {
		for _, ordered := range [][]CardCondition{owner.Priorities.BeneficialTrashPriority, owner.Priorities.TrashPriority} {
			for _, priority := range ordered {
				if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeTreasure) && priority.Condition(owner, opponent, kingdom) {
					return priority.CardID
				}
			}
		}
	}
	best := ""
	bestCoin := 1 << 30
	for id, n := range owner.Hand {
		if n <= 0 {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeTreasure) && card.Coin < bestCoin {
			best = id
			bestCoin = card.Coin
		}
	}
	return best
}
