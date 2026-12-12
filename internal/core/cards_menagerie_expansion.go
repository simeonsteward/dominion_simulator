package core

import "sort"

// Dominion: Menagerie (expansion) — 30 Kingdom cards + Horse.
//
// Verified against dominionstrategy.miraheze.org/wiki/Menagerie_(expansion)
// and the individual card pages. Costs/types below are the wiki values
// (printed cost; variable-cost cards keep their printed cost in Cost).
//
// Events and Ways are now registered (registerMenagerieEvents /
// registerMenagerieWays below; wiki-verified costs/texts). The engine
// gives Event/Way-typed cards no supply pile. Events are bought through
// PurchasePhase when the event is in Kingdom.Landscapes. Ways are
// invoked via PlayViaWay; ActionPhase auto-invocation (offering Way
// modes for Actions in hand) is integration-deferred — PlayViaWay does
// not consume an Action or move cards, so Way effects that refer to
// "this" card (return-to-pile, set-aside) cannot complete that movement
// here; those halves are documented per Way.
//
// Engine-wide approximations (labelled per card below):
//   - Self on-gain riders fire via OnGainEffect (Cavalry, Camel
//     Train, Hostelry). Observer riders now fire via Wave-3 Watch*
//     hooks: Falconer (Hand, any player's 2+-type gain), Livery
//     (CardsInPlay, own $4+ gains), Goatherd (Hand, prospective
//     opponent-trash draws — see its card comment on the timing
//     deviation from the wiki's retrospective text), and Gatekeeper
//     (DurationMat, opponent Action/Treasure gains exiled until the
//     owner's next turn). Watch dispatch caveat (observers.go): a
//     central path that knows no opponent (standalone Gain /
//     TrashCardFromHand) scans only the actor's zones, so a
//     cross-player watcher fires only on paths that thread both
//     players (buys in PurchasePhase, TrashUpToNCardsInHand, gains
//     with a real opponent). Sheepdog/Sleigh/Black Cat/Village Green
//     attack-time reactions are still approximated inside this
//     file's own Attacks (Cardinal/Coven/Gatekeeper) — see
//     menagerieDefenderReactions.
//   - No variable-cost support: Destrier, Fisherman, Wayfarer and the
//     alternate payment of Animal Fair keep a static printed cost
//     (Card.Cost is static; Player.CostReduction is player-global and
//     cannot express a conditional per-card cost).
//   - Stockpile/Supplies now use PlayTreasureFull (real opponent/
//     kingdom); the legacy PlayTreasure remains only as a coin-only
//     fallback for replay effects that have no Kingdom (e.g. Crown).
//   - Mastermind stores its replay target as an ID token on
//     SetAside (shared pool with Delay/Reap tokens — see those
//     cards); Delay/Reap (Events) ride DurationMat with their own
//     ID ("delay"/"reap") plus a SetAside token, because Turn's
//     DurationEffect firing guards IsCard first (player.go), so
//     these registered Event cards' DurationEffects fire at the
//     owner's next turn start even though no copy is in play.

func init() {
	registerMenagerieCards()
}

// menagerieGainHorses gains Horses to the discard pile, one at a time so a
// short pile still yields the Horses that remain. Fails silently when the
// (non-Supply) Horse pile is absent/empty.
func menagerieGainHorses(owner *Player, kingdom *Kingdom, n int) {
	for i := 0; i < n; i++ {
		_ = owner.Gain(kingdom, "horse", 1)
	}
}

// menagerieExileCount counts copies of cardID on p's Exile mat.
func menagerieExileCount(p *Player, cardID string) int {
	n := 0
	for _, id := range p.Exile {
		if id == cardID {
			n++
		}
	}
	return n
}

// menagerieChooseExileFromSupply picks a non-Victory Supply card to exile:
// Silver first (the usual Camel Train target), then Gold, then the first
// available pile alphabetically.
func menagerieChooseExileFromSupply(kingdom *Kingdom) string {
	for _, id := range []string{"silver", "gold"} {
		if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 {
			return id
		}
	}
	ids := make([]string, 0, len(kingdom.Supply))
	for id := range kingdom.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		pile := kingdom.Supply[id]
		if pile.Count > 0 && !MustCard(id).HasType(CardTypeVictory) {
			return id
		}
	}
	return ""
}

// menagerieGainUpToDifferent gains a differently-named card costing at most
// maxCost, preferring the player's buy priorities (Displace).
func menagerieGainUpToDifferent(owner, opponent *Player, kingdom *Kingdom, exclude string, maxCost int) bool {
	for _, priority := range owner.Priorities.BuyPriority {
		id := priority.CardID
		if id == exclude {
			continue
		}
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || MustCard(id).Cost > maxCost {
			continue
		}
		if priority.Condition(owner, opponent, kingdom) {
			if owner.Gain(kingdom, id, 1) {
				return true
			}
			return false
		}
	}
	if exclude != "silver" && maxCost >= MustCard("silver").Cost {
		return owner.Gain(kingdom, "silver", 1)
	}
	return false
}

// menageriePopSetAside removes and returns the first SetAside entry
// matching pred (nil pred matches any entry). Used by the SetAside
// token remodels (Mastermind, Delay, Reap), which share the pool:
// tokens are appended in play order and the matching DurationMat
// entries fire in the same order at turn start, so first-match pops
// consume tokens in the order they were created.
func menageriePopSetAside(p *Player, pred func(string) bool) (string, bool) {
	for i, id := range p.SetAside {
		if pred == nil || pred(id) {
			p.SetAside = append(p.SetAside[:i], p.SetAside[i+1:]...)
			return id, true
		}
	}
	return "", false
}

// menagerieExileGainedCard moves one copy of id that p just gained
// into p's Exile (Gatekeeper). The WatchGain hook does not say which
// zone the gain landed in, so the destination is inferred: newest
// Discard copy first (the common Gain/buy destination), then Hand,
// then Deck, then already in Exile (GainToExile — left as is). When
// the same ID sits in several zones the physical copy moved may not
// be the gained one, but the Exile count and owned total (Cards)
// come out the same as the printed effect.
func menagerieExileGainedCard(p *Player, id string) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == id {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			p.Exile = append(p.Exile, id)
			return true
		}
	}
	if p.Hand[id] > 0 {
		p.Hand[id]--
		p.Exile = append(p.Exile, id)
		return true
	}
	for i, x := range p.Deck {
		if x == id {
			p.Deck = append(p.Deck[:i], p.Deck[i+1:]...)
			p.Exile = append(p.Exile, id)
			return true
		}
	}
	for _, x := range p.Exile {
		if x == id {
			return true // already exiled by the gain's own destination
		}
	}
	return false
}

// menagerieRemoveDurationEntry removes one copy of id from p's
// DurationMat (used by DurationEffects ending their own duration).
func menagerieRemoveDurationEntry(p *Player, id string) {
	for i, entry := range p.DurationMat {
		if entry == id {
			p.DurationMat = append(p.DurationMat[:i], p.DurationMat[i+1:]...)
			return
		}
	}
}

// menageriePlayReactionFromHand plays one copy of a Reaction card from
// defender's hand into defender's CardsInPlay and invokes its
// PlayAction with (defender, attacker). It reports whether a copy was
// played. Used only by the in-file attack-reaction approximation.
func menageriePlayReactionFromHand(defender, attacker *Player, kingdom *Kingdom, id string) bool {
	if defender == nil || defender.Hand[id] < 1 || !IsCard(id) {
		return false
	}
	defender.Hand[id]--
	defender.CardsInPlay = append(defender.CardsInPlay, id)
	if fn := MustCard(id).PlayAction; fn != nil {
		fn(defender, attacker, kingdom)
	}
	return true
}

// menagerieDefenderReactions is the in-file version of Menagerie's
// defender Reactions. The engine has no defender-reaction window, so
// this file's Attacks (Cardinal, Coven, Gatekeeper) call it BEFORE
// their attack part (and before their AttackBlocked check — order:
// defender reactions resolve first, then a blocked attack is skipped).
// Real triggers differ per card and are approximated here as
// "defender reacts to the Attack being played":
//   - Black Cat (real: when another player gains a Victory): defender
//     plays it — draws 2 and the attacker gains a Curse (its PlayAction
//     with roles swapped). Each copy in hand is played.
//   - Sheepdog (real: when you gain a card): defender plays it, +2 Cards.
//   - Village Green (real: when discarded other than in Clean-up):
//     defender plays it from hand (now-or-next-turn per its PlayAction).
//
// Wave-5 choice policy: each reaction is gated on the DEFENDER's
// MayDo(card, attacker, kingdom, true) before a copy is played from
// hand — the default (true) preserves the old always-take behaviour;
// a MayPriority deny leaves the copy in hand.
//
// Sleigh cannot fire here (its reaction needs a just-gained card); it
// is handled after Coven's Curse gain instead. Falconer (real: when
// any player gains a 2+-type card) is NOT handled here: it now fires
// via its WatchGainEffect on every central gain path that scans the
// Falconer owner's Hand (see the Falconer card).
func menagerieDefenderReactions(attacker, defender *Player, kingdom *Kingdom) {
	if attacker == nil || defender == nil {
		return
	}
	for defender.Hand["black_cat"] > 0 {
		if !defender.MayDo("black_cat", attacker, kingdom, true) {
			break
		}
		if !menageriePlayReactionFromHand(defender, attacker, kingdom, "black_cat") {
			break
		}
	}
	for defender.Hand["sheepdog"] > 0 {
		if !defender.MayDo("sheepdog", attacker, kingdom, true) {
			break
		}
		if !menageriePlayReactionFromHand(defender, attacker, kingdom, "sheepdog") {
			break
		}
	}
	for defender.Hand["village_green"] > 0 {
		if !defender.MayDo("village_green", attacker, kingdom, true) {
			break
		}
		if !menageriePlayReactionFromHand(defender, attacker, kingdom, "village_green") {
			break
		}
	}
}

// menagerieChooseActionFromSupply picks an Action Supply pile to
// exile/gain from (Invest, Transport): buy priorities first, then the
// first non-Horse Action pile alphabetically. "" if none.
func menagerieChooseActionFromSupply(owner, opponent *Player, kingdom *Kingdom) string {
	if owner == nil || kingdom == nil {
		return ""
	}
	for _, priority := range owner.Priorities.BuyPriority {
		id := priority.CardID
		if !IsCard(id) || id == "horse" || !MustCard(id).HasType(CardTypeAction) {
			continue
		}
		if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 && priority.Condition(owner, opponent, kingdom) {
			return id
		}
	}
	ids := make([]string, 0, len(kingdom.Supply))
	for id := range kingdom.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		pile := kingdom.Supply[id]
		if id != "horse" && pile.Count > 0 && MustCard(id).HasType(CardTypeAction) {
			return id
		}
	}
	return ""
}

// menagerieGainNonVictoryUpTo gains a non-Victory card costing at most
// maxCost (Bargain), preferring buy priorities, then Silver.
func menagerieGainNonVictoryUpTo(owner, opponent *Player, kingdom *Kingdom, maxCost int) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	for _, priority := range owner.Priorities.BuyPriority {
		id := priority.CardID
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		pile := kingdom.Supply[id]
		if card.HasType(CardTypeVictory) || card.Cost > maxCost || pile == nil || pile.Count <= 0 {
			continue
		}
		if priority.Condition(owner, opponent, kingdom) {
			return owner.Gain(kingdom, id, 1)
		}
	}
	if maxCost >= MustCard("silver").Cost {
		return owner.Gain(kingdom, "silver", 1)
	}
	return false
}

// menagerieChooseActionInHand picks an Action in hand for Delay:
// ActionPlayPriority order first (condition must hold), else the
// highest-cost Action in hand (name tie-break). "" if none.
func menagerieChooseActionInHand(owner, opponent *Player, kingdom *Kingdom) string {
	for _, priority := range owner.Priorities.ActionPlayPriority {
		id := priority.CardID
		if owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
			return id
		}
	}
	best := ""
	for id, n := range owner.Hand {
		if n <= 0 || !IsCard(id) || !MustCard(id).HasType(CardTypeAction) {
			continue
		}
		if best == "" || MustCard(id).Cost > MustCard(best).Cost || (MustCard(id).Cost == MustCard(best).Cost && id < best) {
			best = id
		}
	}
	return best
}

func registerMenagerieCards() {
	registerMenagerieWays()
	registerMenagerieEvents()

	// Horse (non-Supply pile of 30): Action, $3* — "+2 Cards, +1 Action.
	// Return this to its pile." Approximation: the return-to-pile (the
	// card trashing itself as it is played) cannot happen because
	// PlayActionFromHand appends the played card to CardsInPlay after
	// PlayAction returns; only the +2 Cards/+1 Action is modelled.
	RegisterCard(&Card{ID: "horse", Name: "Horse", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeHorse), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
	}})

	// Animal Fair $7* Action — "+$4, +1 Buy per empty supply pile. Instead
	// of paying this card's cost, you may trash an Action card from your
	// hand." Approximation: the alternate payment happens at buy time,
	// which the engine's PurchasePhase cannot do; the played effect is exact.
	RegisterCard(&Card{ID: "animal_fair", Name: "Animal Fair", Cost: 7, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Coins += 4
		owner.Buys += emptyPileCount(kingdom)
	}})

	// Barge $5 Action-Duration — "Either now or at the start of your next
	// turn, +3 Cards and +1 Buy." (wiki-verified: a genuine either/or
	// choice at play time, not a deferred-only effect — the
	// DurationEffect below is just the "defer" half, taken at next-turn
	// start once chosen.) Wave-5 choice policy: ChooseMode("barge", ...)
	// with modes "now" (draw now) and "defer" (DurationMat +
	// DurationEffect, which removes its mat entry). Default mode is the
	// old heuristic: "defer" when the hand already has 6+ cards,
	// otherwise "now".
	RegisterCard(&Card{ID: "barge", Name: "Barge", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		defaultMode := "now"
		if totalInHand(owner) >= 6 {
			defaultMode = "defer"
		}
		if owner.ChooseMode("barge", opponent, kingdom, defaultMode) == "defer" {
			owner.DurationMat = append(owner.DurationMat, "barge")
			return
		}
		owner.Draw(3)
		owner.Buys += 1
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		menagerieRemoveDurationEntry(owner, "barge")
		owner.Draw(3)
		owner.Buys += 1
	}})

	// Black Cat $2 Action-Attack-Reaction — "+2 Cards. If it isn't your
	// turn, each other player gains a Curse." (wiki-verified) plus
	// "When another player gains a Victory card, you may play this from
	// your hand." Approximation: PlayAction has no turn context, so the
	// off-turn Curse is still collapsed into PlayAction (opponent gains
	// a Curse) — on the real card played on your own turn it just draws
	// 2. The reaction half is approximated inside this file's Attacks
	// (menagerieDefenderReactions): the defender plays it, draws 2, and
	// the attacker gains the Curse. The Victory-gain trigger itself has
	// no hook (other files' Victory gains cannot trigger it).
	RegisterCard(&Card{ID: "black_cat", Name: "Black Cat", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeReaction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		_ = opponent.Gain(kingdom, "curse", 1)
	}})

	// Bounty Hunter $4 Action — "+1 Action. Exile a card from your hand.
	// If you didn't have a copy of it in Exile, +$3." Faithful, including
	// the sole-copy condition (checked against the mat before exiling).
	// Heuristic: the exiled card is the usual discard choice.
	RegisterCard(&Card{ID: "bounty_hunter", Name: "Bounty Hunter", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID == "" {
			return
		}
		alreadyExiled := menagerieExileCount(owner, cardID) > 0
		if owner.ExileFromHand(cardID) && !alreadyExiled {
			owner.Coins += 3
		}
	}})

	// Camel Train $3 Action — "Exile a non-Victory card from the Supply.
	// When you gain this, Exile a Gold from the Supply." Played effect
	// faithful (GainToExile); on-gain rider now fires via OnGainEffect.
	RegisterCard(&Card{ID: "camel_train", Name: "Camel Train", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if id := menagerieChooseExileFromSupply(kingdom); id != "" {
			_ = owner.GainToExile(kingdom, id, 1)
		}
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = owner.GainToExile(kingdom, "gold", 1)
		}
	}})

	// Cardinal $4 Action-Attack — "+$2. Each other player reveals the top
	// 2 cards of their deck, Exiles one costing from $3 to $6, and
	// discards the rest." Heuristic exiles the most expensive card in
	// range. Revealed cards stay counted in the opponent's Cards (they
	// move deck→mat/discard, not newly gained). Defender reactions run
	// BEFORE the attack part and the AttackBlocked check (see
	// menagerieDefenderReactions). A Village Green discarded from the
	// revealed cards is then played by the defender (its discard
	// reaction — the one faithful trigger this attack can produce),
	// gated on the defender's MayDo("village_green", ..., true) like
	// the hand reaction: a deny leaves it in the discard pile.
	RegisterCard(&Card{ID: "cardinal", Name: "Cardinal", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		menagerieDefenderReactions(owner, opponent, kingdom)
		if opponent == nil || AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 2)
		exiled := ""
		for _, id := range revealed {
			cost := MustCard(id).Cost
			if cost >= 3 && cost <= 6 && (exiled == "" || cost > MustCard(exiled).Cost) {
				exiled = id
			}
		}
		var discardedVG int
		for _, id := range revealed {
			if id == exiled {
				opponent.Exile = append(opponent.Exile, id)
			} else {
				opponent.Discard = append(opponent.Discard, id)
				if id == "village_green" {
					discardedVG++
				}
			}
		}
		for i := 0; i < discardedVG; i++ {
			if !opponent.MayDo("village_green", owner, kingdom, true) {
				break
			}
			// Play one just-discarded Village Green: remove its newest
			// copy from the discard pile and play it (now-or-next-turn).
			removed := false
			for j := len(opponent.Discard) - 1; j >= 0; j-- {
				if opponent.Discard[j] == "village_green" {
					opponent.Discard = append(opponent.Discard[:j], opponent.Discard[j+1:]...)
					removed = true
					break
				}
			}
			if !removed {
				break
			}
			opponent.CardsInPlay = append(opponent.CardsInPlay, "village_green")
			MustCard("village_green").PlayAction(opponent, owner, kingdom)
		}
	}})

	// Cavalry $4 Action — "Gain 2 Horses. When you gain this, +2 Cards,
	// +1 Buy, and if it's your Buy phase return to your Action phase."
	// Played effect exact; on-gain +2 Cards/+1 Buy now fire via
	// OnGainEffect. The return-to-Action-phase half still needs an
	// ActionPhase hook (engine phases are linear) and is omitted.
	RegisterCard(&Card{ID: "cavalry", Name: "Cavalry", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		menagerieGainHorses(owner, kingdom, 2)
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Buys += 1
	}})

	// Coven $5 Action-Attack — "+1 Action, +$2. Each other player Exiles
	// a Curse from the Supply. If they can't, they discard their Exiled
	// Curses." Defender reactions run BEFORE the attack part and the
	// AttackBlocked check (see menagerieDefenderReactions). Sleigh's
	// real reaction (discard this to put a just-gained card into hand
	// or onto deck) is applied after the defender's Curse gain here,
	// gated on the defender's MayDo("sleigh", owner, kingdom, true):
	// the default puts the Curse onto the deck; a deny keeps the
	// Sleigh in hand and the Curse in Exile.
	RegisterCard(&Card{ID: "coven", Name: "Coven", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		owner.Coins += 2
		menagerieDefenderReactions(owner, opponent, kingdom)
		if opponent == nil || AttackBlocked(opponent) {
			return
		}
		if !opponent.GainToExile(kingdom, "curse", 1) {
			kept := opponent.Exile[:0]
			for _, id := range opponent.Exile {
				if id == "curse" {
					opponent.Discard = append(opponent.Discard, id)
				} else {
					kept = append(kept, id)
				}
			}
			opponent.Exile = kept
			return
		}
		if opponent.Hand["sleigh"] > 0 && opponent.MayDo("sleigh", owner, kingdom, true) {
			opponent.Hand["sleigh"]--
			opponent.Discard = append(opponent.Discard, "sleigh")
			for i, id := range opponent.Exile {
				if id == "curse" {
					opponent.Exile = append(opponent.Exile[:i], opponent.Exile[i+1:]...)
					break
				}
			}
			opponent.Deck = append([]string{"curse"}, opponent.Deck...)
		}
	}})

	// Destrier $6* Action — "+2 Cards, +1 Action. During your turns, this
	// costs $1 less per card you've gained this turn." Approximation
	// remains: Card.Cost is static and Player.CostReduction is
	// player-global (it cannot express a conditional per-card cost), so
	// the variable cost is not modelled (static $6); played effect exact.
	RegisterCard(&Card{ID: "destrier", Name: "Destrier", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
	}})

	// Displace $5 Action — "Exile a card from your hand. Gain a differently
	// named card costing up to $2 more than it." Faithful; heuristic picks
	// the usual discard choice to exile.
	RegisterCard(&Card{ID: "displace", Name: "Displace", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID == "" || !owner.ExileFromHand(cardID) {
			return
		}
		_ = menagerieGainUpToDifferent(owner, opponent, kingdom, cardID, MustCard(cardID).Cost+2)
	}})

	// Falconer $5 Action-Reaction — "Gain a card to your hand costing
	// less than this. When any player gains a card with 2 or more
	// types, you may play this from your hand." (wiki-verified) The
	// gain part is PlayAction. The reaction now fires via
	// WatchGainEffect: the Hand zone is scanned for the watcher, and
	// the "may" is gated on the watcher's MayDo("falconer", other,
	// kingdom, true) — default true preserves always-take; a deny
	// leaves the Falconer in hand. When allowed, one copy is removed
	// from hand, appended to CardsInPlay, and PlayAction is invoked
	// directly with (owner, other=gainer, kingdom). Loop guard:
	// while the watcher dispatch runs, Kingdom.hookDepth > 0, so
	// gains made inside Falconer's own gain effect (which may gain a
	// multi-type card) do not re-fire WatchGainEffect nestedly — the
	// same Falconer (or others) cannot chain off its own reaction
	// gain; this matches the engine's non-reentrant watch policy.
	// Guard on Hand: a Falconer already in play (played as an Action)
	// does not react again; only a copy actually in hand is played.
	// Cross-player limitation (observers.go): standalone Gain calls
	// (nil opponent) scan only the gainer's zones, so an opponent's
	// Falconer reacts to those gains only when the gainer is the
	// Falconer owner or the path threads both players (buys).
	RegisterCard(&Card{ID: "falconer", Name: "Falconer", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.GainToHand(kingdom, gain, 1)
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if len(MustCard(gainedID).Types.ToSlice()) < 2 {
			return
		}
		if owner.Hand["falconer"] < 1 {
			return
		}
		if !owner.MayDo("falconer", other, kingdom, true) {
			return
		}
		owner.Hand["falconer"]--
		owner.CardsInPlay = append(owner.CardsInPlay, "falconer")
		if fn := MustCard("falconer").PlayAction; fn != nil {
			fn(owner, other, kingdom)
		}
	}})

	// Fisherman $5* Action — "+1 Card, +1 Action, +$1. During your turns,
	// if your discard pile is empty, this costs $3 less." Approximation
	// remains: static $5 (Card.Cost is static; CostReduction is
	// player-global and cannot express this conditional cost); played
	// effect exact.
	RegisterCard(&Card{ID: "fisherman", Name: "Fisherman", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
	}})

	// Gatekeeper $5 Action-Duration-Attack — "At the start of your
	// next turn, +$3. Until then, when another player gains an Action
	// or Treasure card they don't have an Exiled copy of, they Exile
	// it." (wiki-verified: the wiki FAQ confirms the just-gained card
	// is exiled while under this attack, including gains by other
	// players during your turn; this is a DurationMat watcher, NOT a
	// self OnGainEffect on the gained Gatekeeper.) PlayAction puts
	// Gatekeeper on DurationMat (retained in play until the owner's
	// next turn); DurationEffect then pays the +$3 and removes the
	// entry, ending the exile window. WatchGainEffect (owner =
	// Gatekeeper owner, other = gainer) exiles the just-gained
	// Action/Treasure (Horse is an Action, exiled per the wiki
	// Bargain clarification) unless the gainer already has an Exiled
	// copy of it. An OnGainEffect on Gatekeeper itself would be
	// wrong here — it fires for the Gatekeeper's own gain, by its
	// owner, not for opponents' later gains — so the rider lives on
	// WatchGainEffect instead. Limitations: (a) AttackBlocked is
	// re-checked at gain time (a Moat then in the gainer's hand
	// skips that exile) rather than the printed play-time block
	// persisting; (b) cross-player dispatch needs a both-players
	// gain path (see file header) — standalone opponent Gain calls
	// miss it; (c) gains already destined for Exile (GainToExile)
	// stay exiled regardless of the pre-existing-copy check, which
	// the hook cannot observe retroactively; (d) the moved copy's
	// zone is inferred (menagerieExileGainedCard); (e) the handler
	// requires a live DurationMat entry, so the copy still sitting
	// in CardsInPlay during the owner's next turn (after
	// DurationEffect removed the mat entry) no longer exiles.
	RegisterCard(&Card{ID: "gatekeeper", Name: "Gatekeeper", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "gatekeeper")
		menagerieDefenderReactions(owner, opponent, kingdom)
		if opponent == nil || AttackBlocked(opponent) {
			return
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		menagerieRemoveDurationEntry(owner, "gatekeeper")
		owner.Coins += 3
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || other == owner || kingdom == nil || !IsCard(gainedID) {
			return
		}
		// Zone guard: the played copy also sits in CardsInPlay until
		// the owner's next cleanup, but the exile window ends when
		// DurationEffect removes the DurationMat entry at the start
		// of that next turn — require a live mat entry.
		onMat := false
		for _, id := range owner.DurationMat {
			if id == "gatekeeper" {
				onMat = true
				break
			}
		}
		if !onMat {
			return
		}
		gained := MustCard(gainedID)
		if !gained.HasType(CardTypeAction) && !gained.HasType(CardTypeTreasure) {
			return
		}
		if menagerieExileCount(other, gainedID) > 0 {
			return
		}
		if AttackBlocked(other) {
			return
		}
		_ = menagerieExileGainedCard(other, gainedID)
	}})

	// Goatherd $3 Action — "+1 Action. You may trash a card from your
	// hand. +1 Card per card the player to your right trashed on their
	// last turn." (wiki-verified). Timing deviation remodelled via
	// WatchTrashEffect: the wiki text is retrospective (the count of
	// the right-hand player's trashes on their last turn is paid
	// when Goatherd is played), but the engine has no per-opponent
	// trash-count storage, so the draw now happens prospectively —
	// +1 Card per trash event by the other player while a Goatherd
	// is in the owner's Hand (dedup per trash call = per card
	// trashed; in 2-player the other player is the player to the
	// right). The total matches when Goatherd stays in hand through
	// the opponent's turn, but the drawn cards arrive during the
	// opponent's turn (and a Goatherd drawn/left after those
	// trashes earns nothing here, whereas the real card would pay
	// at play). PlayAction itself now draws nothing; it keeps
	// +1 Action and the optional trash (usual heuristic). Limitations:
	// own trashes never draw (other == owner guard); cross-player
	// dispatch needs a both-players trash path (observers.go) —
	// TrashCardFromHand standalone (nil opponent) misses the watcher,
	// so trashes made by most cards' PlayActions do not draw here.
	RegisterCard(&Card{ID: "goatherd", Name: "Goatherd", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
		}
	}, WatchTrashEffect: func(owner, other *Player, kingdom *Kingdom, _ string) {
		if owner == nil || other == nil || other == owner || kingdom == nil {
			return
		}
		if owner.Hand["goatherd"] < 1 {
			return
		}
		owner.Draw(1)
	}})

	// Groom $4 Action — "Gain a card costing up to $4. If it's an Action
	// card, gain a Horse; Treasure card, gain a Silver; Victory card,
	// +1 Card and +1 Action." Faithful (one gain, type branch exact);
	// heuristic chooses via buy priorities.
	RegisterCard(&Card{ID: "groom", Name: "Groom", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false)
		if gain == "" {
			return
		}
		if !owner.Gain(kingdom, gain, 1) {
			return
		}
		card := MustCard(gain)
		switch {
		case card.HasType(CardTypeAction):
			menagerieGainHorses(owner, kingdom, 1)
		case card.HasType(CardTypeTreasure):
			_ = owner.Gain(kingdom, "silver", 1)
		case card.HasType(CardTypeVictory):
			owner.Draw(1)
			owner.Actions += 1
		}
	}})

	// Hostelry $4 Action — "+1 Card, +2 Actions. When you gain this, you
	// may discard any number of Treasures, revealed, to gain that many
	// Horses." (wiki-verified; FAQ: discard Treasures from hand, reveal
	// them, need not discard anything.) On-gain rider now fires via
	// OnGainEffect. Wave-5: the discard count is
	// ChooseAmount("hostelry", ..., max=treasuresInHand, default=
	// heuristic count of Coppers+Silvers in hand). Discards happen
	// Copper-first then Silver (the old heuristic order, so the
	// default is unchanged); an amount above that default then
	// discards remaining Treasures cheapest-first (name tie-break).
	RegisterCard(&Card{ID: "hostelry", Name: "Hostelry", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		treasuresInHand := 0
		defaultAmount := 0
		for id, n := range owner.Hand {
			if n <= 0 || !IsCard(id) || !MustCard(id).HasType(CardTypeTreasure) {
				continue
			}
			treasuresInHand += n
			if id == "copper" || id == "silver" {
				defaultAmount += n
			}
		}
		amount := owner.ChooseAmount("hostelry", opponent, kingdom, treasuresInHand, defaultAmount)
		discarded := 0
		for _, id := range []string{"copper", "silver"} {
			for owner.Hand[id] > 0 && discarded < amount {
				if !owner.discardCardFromHand(id, 1, nil, kingdom) {
					break
				}
				discarded++
			}
		}
		if discarded < amount {
			ids := make([]string, 0, len(owner.Hand))
			for id, n := range owner.Hand {
				if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
					ids = append(ids, id)
				}
			}
			sort.Slice(ids, func(i, j int) bool {
				ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
				if ci != cj {
					return ci < cj
				}
				return ids[i] < ids[j]
			})
			for _, id := range ids {
				for owner.Hand[id] > 0 && discarded < amount {
					if !owner.discardCardFromHand(id, 1, nil, kingdom) {
						break
					}
					discarded++
				}
			}
		}
		menagerieGainHorses(owner, kingdom, discarded)
	}})

	// Hunting Lodge $5 Action — "+1 Card, +2 Actions. You may discard
	// your hand for +5 Cards." Wave-5: the discard-hand branch fires
	// only when the old heuristic holds (hand <= 2 cards, checked
	// after the +1 Card draw) AND MayDo("hunting_lodge", ...,
	// default=that heuristic) allows it — with no MayPriority entry
	// this is exactly the old behaviour, and a strategy entry can
	// veto the discard but (by the explicit heuristic conjunct)
	// cannot expand it to larger hands.
	RegisterCard(&Card{ID: "hunting_lodge", Name: "Hunting Lodge", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		heuristicDiscard := totalInHand(owner) <= 2
		if heuristicDiscard && owner.MayDo("hunting_lodge", opponent, kingdom, heuristicDiscard) {
			discardDownTo(owner, opponent, kingdom, 0)
			owner.Draw(5)
		}
	}})

	// Kiln $5 Action — "+$2. The next time you play a card this turn, you
	// may first gain a copy of it." Approximation: there is no
	// next-card-play hook, so the copy gained is the Action the player
	// would play next (first action-priority card still in hand);
	// if no further Action is in hand, only the +$2 happens.
	RegisterCard(&Card{ID: "kiln", Name: "Kiln", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Coins += 2
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if id != "kiln" && owner.Hand[id] > 0 && MustCard(id).HasType(CardTypeAction) {
				_ = owner.Gain(kingdom, id, 1)
				return
			}
		}
	}})

	// Livery $5 Action — "+$3. This turn, when you gain a card
	// costing $4 or more, gain a Horse." (wiki-verified) This is an
	// in-play observer trigger, NOT a when-gained-this rider, so a
	// self OnGainEffect would be wrong; it now fires via
	// WatchGainEffect with Livery in CardsInPlay (self-watch: the
	// actor is the Livery owner). Guards: other must be the owner,
	// the gained card's Cost (coin part for potion/debt cards) must
	// be >= $4, and at least one Livery must actually be in play
	// (a Livery still in hand is scanned by dispatch but earns
	// nothing). Watch dispatch dedups to one firing per event, so
	// the handler gains one Horse per Livery in play to keep the
	// printed cumulative count. Horse gains made inside the watcher
	// are nested under hookDepth and cannot re-fire watchers.
	RegisterCard(&Card{ID: "livery", Name: "Livery", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other != owner || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).Cost < 4 {
			return
		}
		if n := countInPlay(owner, "livery"); n > 0 {
			menagerieGainHorses(owner, kingdom, n)
		}
	}})

	// Mastermind $6 Action-Duration — "At the start of your next turn,
	// you may play an Action card from your hand three times."
	// (wiki-verified). SetAside token remodel (documented deviation):
	// PlayAction finds the last non-Mastermind Action in play, appends
	// its ID as a token to owner.SetAside (a token only — no physical
	// card moves; Cards ownership unchanged), and appends Mastermind
	// itself to DurationMat (retained in play). DurationEffect at the
	// next turn start removes the mat entry, pops the first matching
	// (Action) SetAside token, and plays that Action twice (the
	// original play this turn plus these two = three plays in total,
	// deferred). Bookkeeping: each replay appends the ID to
	// CardsInPlay and invokes PlayAction without consuming an Action
	// or removing the card from anywhere (same token-play convention
	// as March/Toil bonus plays), so the same ID can reach Discard
	// again at the next cleanup — an accepted replay approximation.
	// Deviations from the wiki text: the real card chooses an Action
	// from hand at next-turn start and plays it three times then;
	// this remodel replays the last Action played this turn (twice
	// more at next-turn start) because DurationEffect receives no
	// target and the hand choice cannot be stored at play time
	// faithfully. Unknown IDs in play are skipped (IsCard guard).
	RegisterCard(&Card{ID: "mastermind", Name: "Mastermind", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "mastermind")
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			id := owner.CardsInPlay[i]
			if id == "mastermind" || !IsCard(id) || !MustCard(id).HasType(CardTypeAction) {
				continue
			}
			owner.SetAside = append(owner.SetAside, id)
			return
		}
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		menagerieRemoveDurationEntry(owner, "mastermind")
		id, ok := menageriePopSetAside(owner, func(x string) bool {
			return IsCard(x) && MustCard(x).HasType(CardTypeAction)
		})
		if !ok || !IsCard(id) {
			return
		}
		if fn := MustCard(id).PlayAction; fn != nil {
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			fn(owner, opponent, kingdom)
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			fn(owner, opponent, kingdom)
		}
	}})

	// Paddock $5 Action — "+$2. Gain 2 Horses. +1 Action per empty Supply
	// pile." Faithful.
	RegisterCard(&Card{ID: "paddock", Name: "Paddock", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Coins += 2
		menagerieGainHorses(owner, kingdom, 2)
		owner.Actions += emptyPileCount(kingdom)
	}})

	// Sanctuary $5 Action — "+1 Card, +1 Action, +1 Buy. You may Exile a
	// card from your hand." Wave-5: the exile branch is gated on
	// MayDo("sanctuary", ..., true) — default true preserves the old
	// always-exile behaviour (heuristic exiles the usual discard
	// choice); a deny keeps every card in hand. (There is no
	// save-on-discard effect on the real card — that confusion belongs
	// to other cards; the engine discard flow is untouched.)
	RegisterCard(&Card{ID: "sanctuary", Name: "Sanctuary", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
		if owner.MayDo("sanctuary", opponent, kingdom, true) {
			if cardID := chooseDiscardCard(owner, opponent, kingdom, false); cardID != "" {
				_ = owner.ExileFromHand(cardID)
			}
		}
	}})

	// Scrap $3 Action — "Trash a card from your hand. Choose a different
	// thing per $1 it costs: +1 Card; +1 Action; +1 Buy; +$1; gain a
	// Silver; gain a Horse." Faithful structure; heuristic chooses the
	// options in printed order, one per $1 of the trashed card's cost
	// (capped at the six distinct options). Uses the usual trash choice.
	RegisterCard(&Card{ID: "scrap", Name: "Scrap", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		options := MustCard(trash).Cost
		if options > 6 {
			options = 6
		}
		benefits := []func(){
			func() { owner.Draw(1) },
			func() { owner.Actions += 1 },
			func() { owner.Buys += 1 },
			func() { owner.Coins += 1 },
			func() { _ = owner.Gain(kingdom, "silver", 1) },
			func() { menagerieGainHorses(owner, kingdom, 1) },
		}
		for i := 0; i < options; i++ {
			benefits[i]()
		}
	}})

	// Sheepdog $3 Action-Reaction — "+2 Cards. When you gain a card, you
	// may play this from your hand." (wiki-verified) Played effect exact.
	// Reaction approximated inside this file's Attacks
	// (menagerieDefenderReactions: defender plays it for +2 Cards);
	// gains outside those Attacks have no hook and cannot trigger it.
	RegisterCard(&Card{ID: "sheepdog", Name: "Sheepdog", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
	}})

	// Sleigh $2 Action-Reaction — "Gain 2 Horses. When you gain a card,
	// you may discard this to put that card into your hand or onto your
	// deck." (wiki-verified) Played effect exact. Reaction approximated
	// only after Coven's Curse gain in this file (discard Sleigh, Curse
	// to deck-top); other gains have no hook and cannot trigger it.
	RegisterCard(&Card{ID: "sleigh", Name: "Sleigh", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		menagerieGainHorses(owner, kingdom, 2)
	}})

	// Snowy Village $3 Action — "+1 Card, +4 Actions, +1 Buy. Ignore any
	// further +Actions you get this turn." Approximation: the
	// ignore-further-Actions rider is not tracked (the engine has no
	// per-turn action cap); the rest is exact.
	RegisterCard(&Card{ID: "snowy_village", Name: "Snowy Village", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 4
		owner.Buys += 1
	}})

	// Stockpile $3 Treasure — "$3, +1 Buy. When you play this, Exile it."
	// PlayTreasureFull gives $3/+1 Buy per copy (legacy PlayTreasure kept
	// only as a coin fallback for replay effects with no Kingdom, e.g.
	// Crown). CleanupEffect exiles the played copy itself: remove one
	// "stockpile" from CardsInPlay and append it to the Exile mat (Cards
	// ownership unchanged). Wave-3 cleanup honours this: the discard
	// built after CleanupEffects comes from the LIVE CardsInPlay
	// remainder (player.go cleanup step 4), so the exiled copy does
	// not also land in the discard pile.
	RegisterCard(&Card{ID: "stockpile", Name: "Stockpile", Cost: 3, Types: cardTypes(CardTypeTreasure), Coin: 3, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
	}, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		for i, id := range owner.CardsInPlay {
			if id == "stockpile" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				break
			}
		}
		owner.Exile = append(owner.Exile, "stockpile")
	}})

	// Supplies $2 Treasure — "$1. When you play this, gain a Horse onto
	// your deck." PlayTreasureFull (real Kingdom) gains each Horse via
	// GainToTopDeck — supply pile decremented, Cards counted by the gain
	// helper. With no Kingdom (direct PlayTreasureFromHand) only the $1
	// happens. Legacy PlayTreasure kept only as a coin-only fallback for
	// replay effects with no Kingdom (e.g. Crown; Horse gain omitted).
	RegisterCard(&Card{ID: "supplies", Name: "Supplies", Cost: 2, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		if kingdom != nil {
			for i := 0; i < quantity; i++ {
				_ = owner.GainToTopDeck(kingdom, "horse", 1)
			}
		}
	}})

	// Village Green $4 Action-Duration-Reaction — "Either now or at the
	// start of your next turn, +1 Card and +2 Actions. When you discard
	// this other than during Clean-up, you may reveal it to play it."
	// (wiki-verified) The now-or-next-turn half is a genuine either/or
	// choice at play time (like Barge): Wave-5 ChooseMode(
	// "village_green", ...) with modes "now" and "defer"
	// (DurationMat + DurationEffect, which removes its entry).
	// Default mode is the old heuristic: "defer" when the hand has 2
	// or fewer cards, otherwise "now". Reactions: OnDiscardEffect
	// plays a discarded copy (engine Clean-up discards do not fire
	// OnDiscardEffect, matching "other than during Clean-up"),
	// gated on the owner's MayDo("village_green", ..., true) — the
	// copy is removed from the discard pile and played for
	// now-or-next-turn above only when allowed; this file's Attacks
	// also approximate it in menagerieDefenderReactions (hand) and
	// Cardinal (revealed discard) under the same MayDo gate.
	RegisterCard(&Card{ID: "village_green", Name: "Village Green", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeReaction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		defaultMode := "now"
		if totalInHand(owner) <= 2 {
			defaultMode = "defer"
		}
		if owner.ChooseMode("village_green", opponent, kingdom, defaultMode) == "defer" {
			owner.DurationMat = append(owner.DurationMat, "village_green")
			return
		}
		owner.Draw(1)
		owner.Actions += 2
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		menagerieRemoveDurationEntry(owner, "village_green")
		owner.Draw(1)
		owner.Actions += 2
	}, OnDiscardEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !owner.MayDo("village_green", opponent, kingdom, true) {
			return
		}
		for i := len(owner.Discard) - 1; i >= 0; i-- {
			if owner.Discard[i] == "village_green" {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				break
			}
		}
		owner.CardsInPlay = append(owner.CardsInPlay, "village_green")
		MustCard("village_green").PlayAction(owner, opponent, kingdom)
	}})

	// Wayfarer $6* Action — "+3 Cards. You may gain a Silver. This has the
	// same cost as the last other card gained this turn, if any."
	// Approximation remains: Card.Cost is static (the "same cost as last
	// gained" cost cannot be expressed; CostReduction is player-global),
	// so static $6; played effect exact, with the "may" taken
	// heuristically (always gain the Silver when available).
	RegisterCard(&Card{ID: "wayfarer", Name: "Wayfarer", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(3)
		_ = owner.Gain(kingdom, "silver", 1)
	}})
}

// registerMenagerieWays registers the 20 Menagerie Ways (wiki-verified
// texts on the individual Way pages). Ways carry no cost and no supply
// pile (engine skips Way-typed cards). WayEffect is the alternative
// play mode invoked via PlayViaWay(owner, opponent, kingdom, wayID,
// actionID); PlayViaWay consumes no Action and moves no cards, and
// ActionPhase auto-invocation is integration-deferred (documented in
// the file header). Cards played via a Way do NOT also do their printed
// top-line effect here. "May" choices use documented heuristics.
func registerMenagerieWays() {
	// Way of the Butterfly — "You may return this to its pile to gain a
	// card costing exactly $1 more than it." Heuristic always returns
	// (movement deferred: PlayViaWay does not move the card, and no
	// pile-return is recorded here); gains an exact-cost card if one
	// is available.
	RegisterCard(&Card{ID: "way_of_the_butterfly", Name: "Way of the Butterfly", Types: cardTypes(CardTypeWay), WayEffect: func(owner, opponent *Player, kingdom *Kingdom, actionID string) {
		if kingdom == nil || !IsCard(actionID) {
			return
		}
		if gain := gainByExactCost(kingdom, MustCard(actionID).Cost+1); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Way of the Camel — "Exile a Gold from the Supply."
	RegisterCard(&Card{ID: "way_of_the_camel", Name: "Way of the Camel", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, kingdom *Kingdom, _ string) {
		if kingdom != nil {
			_ = owner.GainToExile(kingdom, "gold", 1)
		}
	}})

	// Way of the Chameleon — "Follow this card's instructions; each time
	// that would give you +Cards this turn, you get +$1 instead, and
	// vice-versa." Approximation: the engine cannot intercept the
	// played card's individual +Cards/+$1 lines, so this runs the
	// card's PlayAction and swaps NET deltas afterwards (coins gained
	// become cards drawn; cards net-drawn become $1 each and are put
	// back on the deck). Cards drawn-and-spent inside the effect and
	// gains-to-hand are miscounted; otherwise faithful for cantrips.
	RegisterCard(&Card{ID: "way_of_the_chameleon", Name: "Way of the Chameleon", Types: cardTypes(CardTypeWay), WayEffect: func(owner, opponent *Player, kingdom *Kingdom, actionID string) {
		if owner == nil || !IsCard(actionID) {
			return
		}
		act := MustCard(actionID)
		if act.PlayAction == nil {
			return
		}
		beforeCoins := owner.Coins
		beforeHand := map[string]int{}
		for id, n := range owner.Hand {
			beforeHand[id] = n
		}
		act.PlayAction(owner, opponent, kingdom)
		gainedCoins := owner.Coins - beforeCoins
		if gainedCoins < 0 {
			gainedCoins = 0
		} else {
			owner.Coins -= gainedCoins
		}
		var drawn []string
		for id, n := range owner.Hand {
			for i := beforeHand[id]; i < n; i++ {
				drawn = append(drawn, id)
			}
		}
		for i := len(drawn) - 1; i >= 0; i-- {
			id := drawn[i]
			if owner.Hand[id] > 0 {
				owner.Hand[id]--
				owner.Deck = append([]string{id}, owner.Deck...)
			}
		}
		owner.Coins += len(drawn)
		if gainedCoins > 0 {
			owner.Draw(gainedCoins)
		}
	}})

	// Way of the Frog — "+1 Action. When you discard this from play this
	// turn, put it onto your deck." The discard-from-play-to-deck half
	// needs a discard-from-play hook and is omitted (documented).
	RegisterCard(&Card{ID: "way_of_the_frog", Name: "Way of the Frog", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Actions += 1
	}})

	// Way of the Goat — "Trash a card from your hand." (That is the
	// whole Way; the trashing is the point.) Heuristic trash choice.
	RegisterCard(&Card{ID: "way_of_the_goat", Name: "Way of the Goat", Types: cardTypes(CardTypeWay), WayEffect: func(owner, opponent *Player, kingdom *Kingdom, _ string) {
		if trash := owner.chooseTrashFromHand(opponent, kingdom, true); trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
		}
	}})

	// Way of the Horse — "+2 Cards, +1 Action. Return this to its pile."
	// Return-to-pile approximated away exactly as on the Horse card
	// (PlayViaWay moves no cards); only +2 Cards/+1 Action modelled.
	RegisterCard(&Card{ID: "way_of_the_horse", Name: "Way of the Horse", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Draw(2)
		owner.Actions += 1
	}})

	// Way of the Mole — "+1 Action. Discard your hand. +3 Cards."
	RegisterCard(&Card{ID: "way_of_the_mole", Name: "Way of the Mole", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Actions += 1
		owner.DiscardHand()
		owner.Draw(3)
	}})

	// Way of the Monkey — "+1 Buy, +$1."
	RegisterCard(&Card{ID: "way_of_the_monkey", Name: "Way of the Monkey", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Buys += 1
		owner.Coins += 1
	}})

	// Way of the Mouse — "Play the set-aside card, leaving it there.
	// Setup: Set aside an unused Action costing $2 or $3." Deferred:
	// there is no set-aside/setup storage in this file for the unused
	// Action, so the WayEffect does nothing (documented omission).
	RegisterCard(&Card{ID: "way_of_the_mouse", Name: "Way of the Mouse", Types: cardTypes(CardTypeWay), WayEffect: func(_, _ *Player, _ *Kingdom, _ string) {
	}})

	// Way of the Mule — "+1 Action, +$1."
	RegisterCard(&Card{ID: "way_of_the_mule", Name: "Way of the Mule", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Actions += 1
		owner.Coins += 1
	}})

	// Way of the Otter — "+2 Cards."
	RegisterCard(&Card{ID: "way_of_the_otter", Name: "Way of the Otter", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Draw(2)
	}})

	// Way of the Owl — "Draw until you have 6 cards in hand."
	RegisterCard(&Card{ID: "way_of_the_owl", Name: "Way of the Owl", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		for totalInHand(owner) < 6 && len(owner.Deck)+len(owner.Discard) > 0 {
			owner.Draw(1)
		}
	}})

	// Way of the Ox — "+2 Actions."
	RegisterCard(&Card{ID: "way_of_the_ox", Name: "Way of the Ox", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Actions += 2
	}})

	// Way of the Pig — "+1 Card, +1 Action."
	RegisterCard(&Card{ID: "way_of_the_pig", Name: "Way of the Pig", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Draw(1)
		owner.Actions += 1
	}})

	// Way of the Rat — "You may discard a Treasure to gain a copy of
	// this." ("This" = the card played via the Way.) Heuristic discards
	// the cheapest Treasure in hand, then gains a copy if available.
	RegisterCard(&Card{ID: "way_of_the_rat", Name: "Way of the Rat", Types: cardTypes(CardTypeWay), WayEffect: func(owner, opponent *Player, kingdom *Kingdom, actionID string) {
		if kingdom == nil || !IsCard(actionID) {
			return
		}
		ids := make([]string, 0, len(owner.Hand))
		for id, n := range owner.Hand {
			if n > 0 && MustCard(id).HasType(CardTypeTreasure) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return
		}
		sort.Slice(ids, func(i, j int) bool {
			ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
			if ci != cj {
				return ci < cj
			}
			return ids[i] < ids[j]
		})
		if owner.discardCardFromHand(ids[0], 1, opponent, kingdom) {
			_ = owner.Gain(kingdom, actionID, 1)
		}
	}})

	// Way of the Seal — "+$1. This turn, when you gain a card, you may
	// put it onto your deck." The gains-to-deck rider has no observer
	// hook and is omitted (documented); only +$1 modelled.
	RegisterCard(&Card{ID: "way_of_the_seal", Name: "Way of the Seal", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Coins += 1
	}})

	// Way of the Sheep — "+$2."
	RegisterCard(&Card{ID: "way_of_the_sheep", Name: "Way of the Sheep", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.Coins += 2
	}})

	// Way of the Squirrel — "+2 Cards at the end of this turn."
	// Approximation: drawn at the start of next turn instead
	// (NextTurnCards); end-of-turn discard interactions are missed.
	RegisterCard(&Card{ID: "way_of_the_squirrel", Name: "Way of the Squirrel", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		owner.NextTurnCards += 2
	}})

	// Way of the Turtle — "Set this aside. If you did, play it at the
	// start of your next turn." Deferred: there is no set-aside storage
	// in this file for "this" card, so the WayEffect does nothing
	// (documented omission).
	RegisterCard(&Card{ID: "way_of_the_turtle", Name: "Way of the Turtle", Types: cardTypes(CardTypeWay), WayEffect: func(_, _ *Player, _ *Kingdom, _ string) {
	}})

	// Way of the Worm — "Exile an Estate from the Supply."
	RegisterCard(&Card{ID: "way_of_the_worm", Name: "Way of the Worm", Types: cardTypes(CardTypeWay), WayEffect: func(owner, _ *Player, kingdom *Kingdom, _ string) {
		if kingdom != nil {
			_ = owner.GainToExile(kingdom, "estate", 1)
		}
	}})
}

// registerMenagerieEvents registers the 20 Menagerie Events
// (wiki-verified costs/texts on the individual Event pages). Events
// carry no supply pile (engine skips Event-typed cards); buying one
// costs 1 Buy and its raw Cost via PurchasePhase when the event is in
// Kingdom.Landscapes. "May" choices use documented heuristics; ongoing
// riders with no hook/storage are abbreviated per card below.
func registerMenagerieEvents() {
	// Alliance $10 — "Gain a Province, a Duchy, an Estate, a Gold, a
	// Silver, and a Copper." (in listed order, each if present)
	RegisterCard(&Card{ID: "alliance", Name: "Alliance", Cost: 10, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for _, id := range []string{"province", "duchy", "estate", "gold", "silver", "copper"} {
			_ = owner.Gain(kingdom, id, 1)
		}
	}})

	// Banish $4 — "Exile any number of cards with the same name from
	// your hand." Heuristic: exile every copy of the most-held name.
	RegisterCard(&Card{ID: "banish", Name: "Banish", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		name, best := "", 0
		ids := make([]string, 0, len(owner.Hand))
		for id := range owner.Hand {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if owner.Hand[id] > best {
				name, best = id, owner.Hand[id]
			}
		}
		for owner.Hand[name] > 0 {
			if !owner.ExileFromHand(name) {
				break
			}
		}
	}})

	// Bargain $4 — "Gain a non-Victory card costing up to $5. Each other
	// player gains a Horse."
	RegisterCard(&Card{ID: "bargain", Name: "Bargain", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = menagerieGainNonVictoryUpTo(owner, opponent, kingdom, 5)
		if opponent != nil {
			menagerieGainHorses(opponent, kingdom, 1)
		}
	}})

	// Commerce $5 — "Gain a Gold per differently named card you've
	// gained this turn." (distinct names counted before these gains)
	RegisterCard(&Card{ID: "commerce", Name: "Commerce", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		seen := map[string]bool{}
		for _, id := range owner.GainedThisTurn {
			seen[id] = true
		}
		for i := 0; i < len(seen); i++ {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Delay $0 — "You may set aside an Action card from your hand. At
	// the start of your next turn, play it." (wiki-verified). Modelled
	// with the SetAside zone plus a DurationMat trick: the Event has
	// no card in play, so EventEffect appends the chosen Action to
	// owner.SetAside (SetAsideFromHand) and the Event's own ID
	// ("delay") to DurationMat. Turn's DurationEffect firing guards
	// IsCard first (player.go Turn loop over the DurationMat
	// snapshot), and "delay" is a registered card, so its
	// DurationEffect fires at the owner's next turn start despite
	// no "delay" copy being in CardsInPlay (Cleanup retention simply
	// never matches a "delay" in play). DurationEffect removes its
	// mat entry, pops the first Action token from SetAside, appends
	// it to CardsInPlay and plays it (no Action consumed, per FAQ).
	// The shared SetAside pool also holds Mastermind/Reap tokens;
	// first-match popping in mat/play order keeps the tokens aligned
	// (see menageriePopSetAside). Heuristic always sets aside the
	// chosen Action (menagerieChooseActionInHand).
	RegisterCard(&Card{ID: "delay", Name: "Delay", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		chosen := menagerieChooseActionInHand(owner, opponent, kingdom)
		if chosen == "" || !owner.SetAsideFromHand(chosen) {
			return
		}
		owner.DurationMat = append(owner.DurationMat, "delay")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		menagerieRemoveDurationEntry(owner, "delay")
		id, ok := menageriePopSetAside(owner, func(x string) bool {
			return IsCard(x) && MustCard(x).HasType(CardTypeAction)
		})
		if !ok || !IsCard(id) {
			return
		}
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		if fn := MustCard(id).PlayAction; fn != nil {
			fn(owner, opponent, kingdom)
		}
	}})

	// Demand $5 — "Gain a Horse and a card costing up to $4, both onto
	// your deck." (Horse first, then the chosen card on top of it.)
	RegisterCard(&Card{ID: "demand", Name: "Demand", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		_ = owner.GainToTopDeck(kingdom, "horse", 1)
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
	}})

	// Desperation $0 — "Once per turn: You may gain a Curse. If you do,
	// +1 Buy and +$2." PurchasePhase already limits each event to once
	// per phase; heuristic always gains the Curse.
	RegisterCard(&Card{ID: "desperation", Name: "Desperation", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil && owner.Gain(kingdom, "curse", 1) {
			owner.Buys += 1
			owner.Coins += 2
		}
	}})

	// Enclave $8 — "Gain a Gold. Exile a Duchy from the Supply."
	RegisterCard(&Card{ID: "enclave", Name: "Enclave", Cost: 8, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		_ = owner.Gain(kingdom, "gold", 1)
		_ = owner.GainToExile(kingdom, "duchy", 1)
	}})

	// Enhance $3 — "You may trash a non-Victory card from your hand, to
	// gain a card costing up to $2 more than it." Heuristic trashes the
	// cheapest non-Victory card in hand.
	RegisterCard(&Card{ID: "enhance", Name: "Enhance", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		ids := make([]string, 0, len(owner.Hand))
		for id, n := range owner.Hand {
			if n > 0 && IsCard(id) && !MustCard(id).HasType(CardTypeVictory) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return
		}
		sort.Slice(ids, func(i, j int) bool {
			ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
			if ci != cj {
				return ci < cj
			}
			return ids[i] < ids[j]
		})
		trash := ids[0]
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, MustCard(trash).Cost+2, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Gamble $2 — "+1 Buy. Reveal the top card of your deck. If it's a
	// Treasure or Action, you may play it. Otherwise, discard it."
	// Heuristic always plays a revealed Treasure/Action (free: no
	// Action consumed, mirroring March/Toil bonus plays).
	RegisterCard(&Card{ID: "gamble", Name: "Gamble", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		id, ok := owner.RemoveTopDeck()
		if !ok || !IsCard(id) {
			return
		}
		card := MustCard(id)
		switch {
		case card.HasType(CardTypeTreasure):
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			if card.PlayTreasureFull != nil {
				card.PlayTreasureFull(owner, opponent, kingdom, 1)
			} else if card.PlayTreasure != nil {
				card.PlayTreasure(owner, 1)
			} else {
				owner.Coins += card.Coin
			}
		case card.HasType(CardTypeAction):
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			if card.PlayAction != nil {
				card.PlayAction(owner, opponent, kingdom)
			}
		default:
			owner.Discard = append(owner.Discard, id)
		}
	}})

	// Invest $4 — "Exile an Action card from the Supply. While it's in
	// Exile, when another player gains or Invests in a copy of it, +2
	// Cards." Exile modelled (buy-priority heuristic); the ongoing +2
	// Cards rider needs an any-gain observer scan and is omitted.
	RegisterCard(&Card{ID: "invest", Name: "Invest", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if id := menagerieChooseActionFromSupply(owner, opponent, kingdom); id != "" {
			_ = owner.GainToExile(kingdom, id, 1)
		}
	}})

	// March $3 — "Look through your discard pile. You may play an Action
	// card from it." Heuristic: first ActionPlayPriority Action in the
	// discard, else the highest-cost Action there (name tie-break);
	// played free (no Action consumed).
	RegisterCard(&Card{ID: "march", Name: "March", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		inDiscard := map[string]bool{}
		for _, id := range owner.Discard {
			inDiscard[id] = true
		}
		chosen := ""
		for _, priority := range owner.Priorities.ActionPlayPriority {
			if inDiscard[priority.CardID] && IsCard(priority.CardID) && MustCard(priority.CardID).HasType(CardTypeAction) {
				chosen = priority.CardID
				break
			}
		}
		if chosen == "" {
			ids := make([]string, 0, len(inDiscard))
			for id := range inDiscard {
				if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
					ids = append(ids, id)
				}
			}
			sort.Slice(ids, func(i, j int) bool {
				ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
				if ci != cj {
					return ci > cj
				}
				return ids[i] < ids[j]
			})
			if len(ids) > 0 {
				chosen = ids[0]
			}
		}
		if chosen == "" {
			return
		}
		for i, id := range owner.Discard {
			if id == chosen {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				break
			}
		}
		owner.CardsInPlay = append(owner.CardsInPlay, chosen)
		if fn := MustCard(chosen).PlayAction; fn != nil {
			fn(owner, opponent, kingdom)
		}
	}})

	// Populate $10 — "Gain one card from each Action Supply pile."
	// (Horse has no Supply pile in paper and is excluded here too;
	// deterministic alphabetical order.)
	RegisterCard(&Card{ID: "populate", Name: "Populate", Cost: 10, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		ids := make([]string, 0, len(kingdom.Supply))
		for id := range kingdom.Supply {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			pile := kingdom.Supply[id]
			if id != "horse" && pile.Count > 0 && MustCard(id).HasType(CardTypeAction) {
				_ = owner.Gain(kingdom, id, 1)
			}
		}
	}})

	// Pursue $2 — "+1 Buy. Name a card. Reveal the top 4 cards from
	// your deck. Put the matches back and discard the rest."
	// Heuristic names the owner's most-owned card.
	RegisterCard(&Card{ID: "pursue", Name: "Pursue", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		named := mostCommonCard(owner)
		revealed := revealTopNCards(owner, 4)
		var back []string
		for _, id := range revealed {
			if id == named {
				back = append(back, id)
			} else {
				owner.Discard = append(owner.Discard, id)
			}
		}
		owner.Deck = append(back, owner.Deck...)
	}})

	// Reap $7 — "Gain a Gold. Set it aside. If you do, at the start of
	// your next turn, play it." (wiki-verified). Modelled like Delay:
	// gain the Gold (to discard), move the gained copy from Discard
	// to SetAside (newest copy removed, Cards unchanged), and append
	// "reap" to DurationMat so Reap's DurationEffect fires at the
	// owner's next turn start (Turn guards IsCard, and "reap" is
	// registered — no copy need be in play). DurationEffect removes
	// its mat entry, pops the first "gold" SetAside token, appends
	// it to CardsInPlay, and plays it as a Treasure (PlayTreasureFull
	// preferred, legacy PlayTreasure fallback), so the owner starts
	// the turn with the Gold in play and its +$3 (FAQ); the Gold is
	// discarded normally at that turn's cleanup.
	RegisterCard(&Card{ID: "reap", Name: "Reap", Cost: 7, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil || !owner.Gain(kingdom, "gold", 1) {
			return
		}
		for i := len(owner.Discard) - 1; i >= 0; i-- {
			if owner.Discard[i] == "gold" {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				break
			}
		}
		owner.SetAside = append(owner.SetAside, "gold")
		owner.DurationMat = append(owner.DurationMat, "reap")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		menagerieRemoveDurationEntry(owner, "reap")
		id, ok := menageriePopSetAside(owner, func(x string) bool { return x == "gold" })
		if !ok || !IsCard(id) {
			return
		}
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		card := MustCard(id)
		if card.PlayTreasureFull != nil {
			card.PlayTreasureFull(owner, opponent, kingdom, 1)
		} else if card.PlayTreasure != nil {
			card.PlayTreasure(owner, 1)
		} else {
			owner.Coins += card.Coin
		}
	}})

	// Ride $2 — "Gain a Horse."
	RegisterCard(&Card{ID: "ride", Name: "Ride", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		menagerieGainHorses(owner, kingdom, 1)
	}})

	// Seize the Day $4 — "Once per game: Take an extra turn after this
	// one." (wiki-verified: a plain extra turn like a normal turn,
	// with NO no-buy restriction — unlike Mission, do not set
	// PendingNoBuy; the FAQ only notes it does not count for the
	// tiebreaker, which the shared RunGame turn queue does count,
	// a shared-engine deviation). EventEffect queues the extra turn
	// via ExtraTurns++ (RunGame's consumeExtraTurn grants it after
	// this turn). The once-per-game limit is NOT tracked here: the
	// engine has no per-player once-per-game event flag and
	// PurchasePhase limits each Event to once per buy phase only,
	// so repeated buys in later turns would each queue a turn
	// (strategy conditions are expected to gate this; documented).
	RegisterCard(&Card{ID: "seize_the_day", Name: "Seize the Day", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.ExtraTurns++
	}})

	// Stampede $5 — "If you have 5 or fewer cards in play, gain 5
	// Horses onto your deck."
	RegisterCard(&Card{ID: "stampede", Name: "Stampede", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil || len(owner.CardsInPlay) > 5 {
			return
		}
		for i := 0; i < 5; i++ {
			_ = owner.GainToTopDeck(kingdom, "horse", 1)
		}
	}})

	// Toil $2 — "+1 Buy. You may play an Action card from your hand."
	// Heuristic plays the first ActionPlayPriority Action in hand,
	// free (no Action consumed).
	RegisterCard(&Card{ID: "toil", Name: "Toil", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
				owner.Hand[id]--
				owner.CardsInPlay = append(owner.CardsInPlay, id)
				if fn := MustCard(id).PlayAction; fn != nil {
					fn(owner, opponent, kingdom)
				}
				return
			}
		}
	}})

	// Transport $3 — "Choose one: Exile an Action card from the Supply;
	// or put an Action card you have in Exile onto your deck."
	// Heuristic prefers the Exile-to-deck mode when an Action is exiled.
	RegisterCard(&Card{ID: "transport", Name: "Transport", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		for i, id := range owner.Exile {
			if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				owner.Exile = append(owner.Exile[:i], owner.Exile[i+1:]...)
				owner.Deck = append([]string{id}, owner.Deck...)
				return
			}
		}
		if id := menagerieChooseActionFromSupply(owner, opponent, kingdom); id != "" {
			_ = owner.GainToExile(kingdom, id, 1)
		}
	}})
}
