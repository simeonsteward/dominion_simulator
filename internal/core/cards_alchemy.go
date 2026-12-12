package core

// Alchemy expansion (12 Kingdom cards + Potion), implemented from the
// Dominion Wiki card pages (dominionstrategy.miraheze.org/wiki/<Card>).
//
// Wiki-verified costs that differ from the task brief's parenthetical list:
//   - Scrying Pool is $2+Potion (not $3+Potion).
//   - Transmute is $0+Potion (not $1+Potion).
//   - Possession is Action only (not Attack/Duration; the wiki FAQ states
//     explicitly "Possession is not an Attack" and "is not a Duration card").
//
// Final approximation state:
//   - Possession is the only remaining engine-limit approximation: a
//     documented stand-in (see the comment on the card for precisely what
//     remains unmodelled and why Wave-3 ExtraTurns is deliberately not
//     wired). No ownership is faked. The Wave-5 choice policy cannot
//     express it yet (decision-control transfer on a future turn, not a
//     may/mode/amount on the owner's turn), so it is deliberately
//     unmigrated — see the card comment.
//   - Alchemist / Herbalist CleanupEffects are faithful: Wave-3 cleanup
//     discards the LIVE CardsInPlay remainder after firing CleanupEffects,
//     so a copy a CleanupEffect topdecks is not also discarded (no snapshot
//     double-discard). Full-Turn tests cover both cards.
//   - Attacks (Scrying Pool, Familiar) consult AttackBlocked(opponent) for
//     the opponent-affecting part; owner benefits are unchanged.
//   - Wave-5 choice policy (defaults preserve the pre-Wave-5 behaviour
//     exactly when no strategy entry exists): Herbalist's and Alchemist's
//     cleanup topdecks and University's gain are gated by
//     MayDo(cardID, ..., defaultAllow=true) ("you may" in the real text);
//     Scrying Pool's "discard or put back" reveal choice is
//     ChooseMode("scrying_pool", ..., default "discard" for Curse/Victory
//     cards, "put_back" otherwise; modes "discard"/"put_back"); Golem's
//     play order is ChooseMode("golem", ..., default "revealed"; modes
//     "revealed"/"reverse"); Apothecary's put-back order is
//     ChooseMode("apothecary", ..., default "revealed"; modes
//     "revealed"/"reverse"). Any other mode string falls back to the
//     default branch.
//   - Remaining fixed heuristics: Herbalist's which-Treasure pick (most
//     valuable Treasure in play; the pick is from play, not hand, so no
//     Wave-5 named-pick API applies — MayDo only gates whether to
//     topdeck at all) and University's which-card fallback (BuyPriority
//     first, else the most expensive qualifying pile; that pick is
//     already strategy-driven via BuyPriority).
//   - Potion-cost "up to $X" rules: a cost of "up to $X" with no Potion in it
//     cannot gain a Potion-cost card (wiki, Alchemy "Potion" rules). This is
//     enforced for University.

func init() { alchemyRegisterCards() }

// Capitalism (HasCoinInText): set only on Action cards whose printed
// wiki text (Module_<Card>.txt en) contains a +Coin amount such as
// +[N] (including the split |+|[N] form and "+[N] per ..." scaling).
// Bare [N] cost references ("costing up to [N]") do not count;
// Treasures, Victory and other non-Action cards are not flagged.
func alchemyRegisterCards() {
	// Potion is a basic Treasure (not a Kingdom card): $4, worth 1 Potion.
	RegisterCard(&Card{ID: "potion", Name: "Potion", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		owner.Potions += quantity
	}})

	// Herbalist $2, Action: +1 Buy, +$1. Once this turn, when you discard
	// a Treasure from play, you may put it onto your deck. (Cumulative: each
	// Herbalist copy in play triggers once at Clean-up.)
	// CleanupEffect is the discard-from-play trigger: it fires once per
	// Herbalist copy being discarded from play in Clean-up, after Treasures
	// have been played, so a Treasure played later in the turn is in play
	// here. The "you may" is Wave-5 policy: MayDo("herbalist", ...,
	// defaultAllow=true) is queried per copy (a deny entry declines the
	// topdeck for every copy). Which-Treasure pick heuristic (unchanged):
	// topdeck the most valuable Treasure in play (highest Coin, then
	// highest Cost; see alchemyBestTreasureInPlay) — there is no Wave-5
	// named-pick API for a pick from play.
	// The move is CardsInPlay -> top of Deck; Cards (owned total) is
	// unchanged. Wave-3 cleanup discards the live CardsInPlay remainder
	// after CleanupEffects, so the topdecked Treasure is not also discarded;
	// cleanup's subsequent Draw(5) normally draws it into the next hand.
	RegisterCard(&Card{ID: "herbalist", Name: "Herbalist", Cost: 2, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 1
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if idx := alchemyBestTreasureInPlay(owner); idx >= 0 && owner.MayDo("herbalist", opponent, kingdom, true) {
			cardID := owner.CardsInPlay[idx]
			owner.CardsInPlay = append(owner.CardsInPlay[:idx], owner.CardsInPlay[idx+1:]...)
			owner.Deck = append([]string{cardID}, owner.Deck...)
		}
	}})

	// Transmute $0+Potion, Action: Trash a card from your hand. If it's an
	// Action card, gain a Duchy; a Treasure card, gain a Transmute; a Victory
	// card, gain a Gold. (Multi-type cards gain each applicable card; Curse
	// gains nothing. Gains go to the discard pile.)
	// Wave-5: deliberately unmigrated. The trash pick is mandatory-if-played
	// and already strategy-driven via chooseTrashFromHand's beneficial
	// priorities; the gains are forced by the trashed card's types. There
	// is no genuine may/mode/amount decision here.
	RegisterCard(&Card{ID: "transmute", Name: "Transmute", Cost: 0, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		card := MustCard(trash)
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if card.HasType(CardTypeAction) {
			_ = owner.Gain(kingdom, "duchy", 1)
		}
		if card.HasType(CardTypeTreasure) {
			_ = owner.Gain(kingdom, "transmute", 1)
		}
		if card.HasType(CardTypeVictory) {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Vineyard $0+Potion, Victory: worth 1 VP per 3 Action cards you have
	// (rounded down). Multi-type Action-Victory cards count as Actions.
	RegisterCard(&Card{ID: "vineyard", Name: "Vineyard", Cost: 0, PotionCost: 1, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		actions := 0
		for id, n := range owner.Cards {
			if n > 0 && MustCard(id).HasType(CardTypeAction) {
				actions += n
			}
		}
		return actions / 3
	}})

	// Apothecary $2+Potion, Action: +1 Card, +1 Action. Reveal the top 4
	// cards of your deck. Put the revealed Coppers and Potions into your
	// hand. Put the rest back in any order.
	// Wave-5: the "any order" put-back is ChooseMode("apothecary", ...,
	// default "revealed") — "revealed" keeps the put-back cards in the
	// order revealed (the previous behaviour), "reverse" reverses that
	// order; any other mode string behaves as "revealed".
	RegisterCard(&Card{ID: "apothecary", Name: "Apothecary", Cost: 2, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		revealed := revealTopNCards(owner, 4)
		putBack := make([]string, 0, len(revealed))
		for _, id := range revealed {
			if id == "copper" || id == "potion" {
				owner.Hand[id]++
			} else {
				putBack = append(putBack, id)
			}
		}
		if len(putBack) > 1 && owner.ChooseMode("apothecary", opponent, kingdom, "revealed") == "reverse" {
			for i, j := 0, len(putBack)-1; i < j; i, j = i+1, j-1 {
				putBack[i], putBack[j] = putBack[j], putBack[i]
			}
		}
		for i := len(putBack) - 1; i >= 0; i-- {
			owner.Deck = append([]string{putBack[i]}, owner.Deck...)
		}
	}})

	// Scrying Pool $2+Potion, Action-Attack: +1 Action. Each player
	// (including you) reveals the top card of their deck and either discards
	// it or puts it back, your choice. Then reveal cards from your deck
	// until revealing one that isn't an Action. Put all of those revealed
	// cards into your hand.
	// Wave-5 choice policy (owner decides for every player, as on the
	// card): ChooseMode("scrying_pool", ..., default) per reveal, with
	// modes "discard" and "put_back". The default is the old Spy-style
	// heuristic: "discard" for Curse/Victory cards, "put_back" for
	// everything else; any other mode string behaves as "put_back".
	// Caveat: entries are keyed only by card ID, so one strategy entry
	// governs both the owner's and the opponent's reveal (conditions are
	// re-evaluated at each reveal but cannot see the revealed card) — an
	// unconditional entry is therefore a uniform-handling override.
	// The opponent's reveal/discard is skipped when AttackBlocked(opponent)
	// (e.g. Moat in hand); the owner's own reveal and the
	// draw-until-non-Action below are owner benefits and unchanged.
	RegisterCard(&Card{ID: "scrying_pool", Name: "Scrying Pool", Cost: 2, PotionCost: 1, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		revealDiscardOrPutBack := func(p *Player) {
			id, ok := p.RemoveTopDeck()
			if !ok {
				return
			}
			defaultMode := "put_back"
			if id == "curse" || MustCard(id).HasType(CardTypeVictory) {
				defaultMode = "discard"
			}
			if owner.ChooseMode("scrying_pool", opponent, kingdom, defaultMode) == "discard" {
				p.Discard = append(p.Discard, id)
			} else {
				p.Deck = append([]string{id}, p.Deck...)
			}
		}
		revealDiscardOrPutBack(owner)
		if opponent != nil && !AttackBlocked(opponent) {
			revealDiscardOrPutBack(opponent)
		}
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			owner.Hand[id]++
			if !MustCard(id).HasType(CardTypeAction) {
				break
			}
		}
	}})

	// University $2+Potion, Action: +2 Actions. You may gain an Action card
	// costing up to $5. Cards with Potion in their cost cannot be gained.
	// Wave-5: the "you may" is MayDo("university", ..., defaultAllow=true)
	// (default preserves the old always-gain behaviour). Which-card pick
	// is already strategy-driven: the common ChooseGainUpToCost (via
	// GainUpToCost, ActionOnly) honours BuyPriority first, then the most
	// expensive qualifying pile. Documented deviation from the deleted
	// alchemyGainActionUpTo: Debt-cost cards (e.g. Overlord) are now
	// skipped, and priority handling is nil-safe (docs §3).
	RegisterCard(&Card{ID: "university", Name: "University", Cost: 2, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 2
		if !owner.MayDo("university", opponent, kingdom, true) {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, 5, GainOptions{ActionOnly: true}, GainToDiscard)
	}})

	// Alchemist $3+Potion, Action: +2 Cards, +1 Action. At the start of
	// Clean-up this turn, if you have a Potion in play, you may put this
	// onto your deck. Wave-5: that "you may" is
	// MayDo("alchemist", ..., defaultAllow=true), queried per copy after
	// the Potion-in-play precondition (the default preserves the old
	// always-topdeck behaviour).
	// CleanupEffect is that start-of-Clean-up trigger: it fires once per
	// Alchemist copy being discarded from play, and only when a Potion is
	// in play at that moment (CardsInPlay contains "potion"; a Potion in
	// hand does not count, and the played copy itself is the one moved,
	// not a spare copy from hand). The move removes one Alchemist copy
	// from CardsInPlay and puts it on top of the Deck; Cards (owned total)
	// is unchanged. Without a Potion in play nothing is moved, so the copy
	// is discarded normally. Wave-3 cleanup discards the live CardsInPlay
	// remainder after CleanupEffects, so the topdecked Alchemist is not also
	// discarded; cleanup's subsequent Draw(5) normally draws it (from the
	// deck top) into the next hand.
	RegisterCard(&Card{ID: "alchemist", Name: "Alchemist", Cost: 3, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alchemyHasInPlay(owner, "potion") {
			return
		}
		if !owner.MayDo("alchemist", opponent, kingdom, true) {
			return
		}
		for i, id := range owner.CardsInPlay {
			if id != "alchemist" {
				continue
			}
			owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
			owner.Deck = append([]string{"alchemist"}, owner.Deck...)
			return
		}
	}})

	// Familiar $3+Potion, Action-Attack: +1 Card, +1 Action. Each other
	// player gains a Curse. The Curse gain is skipped when
	// AttackBlocked(opponent) (e.g. Moat in hand); the owner's +1 Card /
	// +1 Action are unchanged.
	RegisterCard(&Card{ID: "familiar", Name: "Familiar", Cost: 3, PotionCost: 1, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if opponent != nil && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// Philosopher's Stone $3+Potion, Treasure: count your deck and discard
	// pile. Worth 1 Coin per 5 cards total between them (rounded down), per
	// copy, counted at the moment each copy is played.
	RegisterCard(&Card{ID: "philosophers_stone", Name: "Philosopher's Stone", Cost: 3, PotionCost: 1, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		perCopy := (len(owner.Deck) + len(owner.Discard)) / 5
		owner.Coins += perCopy * quantity
	}})

	// Golem $4+Potion, Action: Reveal cards from your deck until you reveal
	// 2 Action cards other than Golems. Discard the other cards, then play
	// the Action cards in either order.
	// Wave-5: ChooseMode("golem", ..., default "revealed") — "revealed"
	// plays them in the order revealed (the previous behaviour), "reverse"
	// plays them in the opposite order; any other mode string behaves as
	// "revealed". Order can matter (+Actions before a terminal Action, or
	// vice versa), so the policy point is wired despite being rarely
	// decisive for bots. The played Actions go straight to play (they are
	// not in hand), as on the card.
	RegisterCard(&Card{ID: "golem", Name: "Golem", Cost: 4, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		found := make([]string, 0, 2)
		for len(found) < 2 {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if id != "golem" && MustCard(id).HasType(CardTypeAction) {
				found = append(found, id)
			} else {
				owner.Discard = append(owner.Discard, id)
			}
		}
		if len(found) > 1 && owner.ChooseMode("golem", opponent, kingdom, "revealed") == "reverse" {
			for i, j := 0, len(found)-1; i < j; i, j = i+1, j-1 {
				found[i], found[j] = found[j], found[i]
			}
		}
		for _, id := range found {
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			if card := MustCard(id); card.PlayAction != nil {
				card.PlayAction(owner, opponent, kingdom)
			}
		}
	}})

	// Apprentice $5, Action: +1 Action. Trash a card from your hand. +1 Card
	// per Coin it costs. +2 Cards if it has Potion in its cost. (The Potion
	// component itself is ignored; Debt likewise contributes nothing.)
	// Wave-5: deliberately unmigrated. The trash is mandatory-if-played
	// (not a "may") and the pick already flows through
	// chooseTrashFromHand's beneficial priorities; the draw amount is
	// forced by the trashed card's cost. Gating it with TrashPickIsExplicit
	// would wrongly suppress fallback picks.
	RegisterCard(&Card{ID: "apprentice", Name: "Apprentice", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		card := MustCard(trash)
		if owner.TrashCardFromHand(kingdom, trash, 1) {
			draw := card.Cost
			if card.PotionCost > 0 {
				draw += 2
			}
			owner.Draw(draw)
		}
	}})

	// Possession $6+Potion, Action (not Attack, not Duration). Real text
	// (Dominion Wiki): "The player to your left takes an extra turn after
	// this one (but not a 2nd extra turn in a row), in which you can see
	// all cards they can and make all decisions for them. Any cards or
	// Debt they would gain on that turn, you gain instead; any cards of
	// theirs that are trashed are set aside and put in their discard pile
	// at end of turn." Trash set-aside/return on the possessed turn happens
	// after Clean-up, and the extra turn happens only after this turn is
	// completely over.
	//
	// Approximation (documented deviation; the only remaining engine-limit
	// approximation in this file): Possession cannot be played faithfully
	// yet, and no ownership is faked. Precisely what remains unmodelled:
	//   - Extra turn in the right slot: Wave-3 Player.ExtraTurns exists and
	//     RunGame consumes it (consumeExtraTurn), but only after the SAME
	//     player's Turn completes. Setting opponent.ExtraTurns++ here would
	//     therefore insert the opponent's extra turn after their NEXT normal
	//     turn, not immediately after this one, and would also need the
	//     "not a 2nd extra turn in a row" guard, for which there is no
	//     state. It is deliberately NOT set.
	//   - Decision control: Turn() always drives the opponent from their
	//     own Priorities; there is no hook to make the possessing player see
	//     their cards and make their decisions during a possessed turn (and
	//     no reliable card-file-only point to swap and restore priorities).
	//   - Gain/Debt redirection: there is no gain-redirection hook; Watch
	//     gain hooks fire only for watchers in CardsInPlay/DurationMat/
	//     TavernMat/Hand/Projects, and by the opponent's possessed turn this
	//     copy is in the owner's discard pile, not in any watched zone.
	//     Debt incurred on a possessed turn likewise cannot be redirected.
	//   - Trash set-aside-and-return: WatchTrashEffect has the same watcher
	//     limitation, and although the SetAside zone now exists there is no
	//     interception hook for the opponent's trashes or end-of-possessed-
	//     turn return timing.
	// Stand-in used here (unchanged): the opponent discards their hand and
	// draws a fresh hand of 5 (a forced new hand, as a stand-in for their
	// controlled extra turn), and you bank the value of that turn as
	// next-turn resources (+5 Cards, +1 Action, +1 Buy next turn). Cards
	// (ownership), supply, and opponent.ExtraTurns are unchanged by this
	// stand-in apart from the opponent's hand redraw.
	// Wave-5: deliberately unmigrated. The choice policy cannot express
	// Possession yet: it is not a binary may/mode/amount decision by the
	// owner on their own turn, but a transfer of decision control (and
	// gain/trash redirection) spanning the opponent's future extra turn.
	// Gating the stand-in with MayDo would only decline the approximation,
	// not model the real card.
	RegisterCard(&Card{ID: "possession", Name: "Possession", Cost: 6, PotionCost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		if opponent != nil {
			opponent.DiscardHand()
			opponent.Draw(5)
		}
		owner.NextTurnCards += 5
		owner.NextTurnActions += 1
		owner.NextTurnBuys += 1
	}})
}

// alchemyHasInPlay reports whether cardID is currently in p's play area.
func alchemyHasInPlay(p *Player, cardID string) bool {
	for _, id := range p.CardsInPlay {
		if id == cardID {
			return true
		}
	}
	return false
}

// alchemyBestTreasureInPlay returns the index in p.CardsInPlay of the most
// valuable Treasure there (highest Coin value, then highest Cost), or -1.
func alchemyBestTreasureInPlay(p *Player) int {
	best := -1
	for i, id := range p.CardsInPlay {
		card := MustCard(id)
		if !card.HasType(CardTypeTreasure) {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		cur := MustCard(p.CardsInPlay[best])
		if card.Coin > cur.Coin || (card.Coin == cur.Coin && card.Cost > cur.Cost) {
			best = i
		}
	}
	return best
}
