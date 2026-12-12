package core

func registerProsperityCards() {
	RegisterCard(&Card{ID: "platinum", Name: "Platinum", Cost: 9, Types: cardTypes(CardTypeTreasure), Coin: 5, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 5 * quantity }})
	RegisterCard(&Card{ID: "colony", Name: "Colony", Cost: 11, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 10 }})

	// Loan verified against wiki: "+$1. Reveal cards from your deck until
	// you reveal a Treasure. Discard it or trash it. Discard the other
	// cards." The loop below reveals until a Treasure (RemoveTopDeck
	// reshuffles the discard pile when the deck empties, matching the
	// engine's usual draw behaviour; already-revealed cards are not in
	// the discard yet, so they cannot be reshuffled in), discards every
	// revealed card including the Treasure, and breaks. Heuristic: the
	// real "discard it or trash it" choice is always resolved as discard
	// here (a legal choice), so no kingdom is needed and
	// PlayTreasureFull is not required.
	RegisterCard(&Card{ID: "loan", Name: "Loan", Cost: 3, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
		for i := 0; i < quantity; i++ {
			for {
				cardID, ok := owner.RemoveTopDeck()
				if !ok {
					break
				}
				if MustCard(cardID).HasType(CardTypeTreasure) {
					owner.Discard = append(owner.Discard, cardID)
					break
				}
				owner.Discard = append(owner.Discard, cardID)
			}
		}
	}})
	// Trade Route approx (comment only, logic unchanged): real Trade
	// Route puts a Coin token on its mat for each differently-named
	// card trashed, and is worth +$1 per token on the mat when played
	// (the tokens are Coin tokens, NOT VP tokens, ending the game
	// worth 0 VP). The Wave-3 pile counter (Kingdom.AddPileCounter)
	// cannot stand in: it is one global supply counter, whereas Trade
	// Route tokens are per-player (and per distinct trashed name).
	// The simplified effect below (+$1 when a card is trashed now,
	// no mat accumulation / future per-token coins) is kept as the
	// documented approximation.
	RegisterCard(&Card{ID: "trade_route", HasCoinInText: true, Name: "Trade Route", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
			owner.Coins += 1
		}
	}})
	// Watchtower (real text): "Draw until you have 6 cards in hand.
	// When you gain a card, you may reveal this from your hand. If you
	// do, trash that card, or put it on top of your deck."
	// Reaction part (Wave 3): WatchGainEffect fires for watchers in
	// Hand (and the other scanned zones) on any central Gain* path.
	// Wave-5: the topdeck-vs-trash choice is
	// ChooseMode("watchtower", default "topdeck") queried on the
	// watcher (owner, the deciding player), with modes "topdeck" and
	// "trash". The default preserves the previous always-topdeck
	// behaviour. Both branches act only if the just-gained copy is in
	// the gainer's Discard (the most recent copy): "topdeck" moves it
	// to the top of the deck; "trash" removes it from Discard, drops
	// Cards ownership by one and adds it to the trash. If the card was
	// gained to hand/topdeck/exile instead, it is not in Discard and
	// is left alone. The guard owner == other scopes it to the
	// gainer's own gains (real text: "when YOU gain"); an opponent's
	// gain never moves a stale copy from the watcher's discard.
	// There is no OnGainEffect: that self-hook fired only when
	// Watchtower itself was gained, not on gains while it sat in hand.
	RegisterCard(&Card{ID: "watchtower", Name: "Watchtower", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		for totalInHand(owner) < 6 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || owner != other {
			return
		}
		idx := -1
		for i := len(owner.Discard) - 1; i >= 0; i-- {
			if owner.Discard[i] == gainedID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
		if owner.ChooseMode("watchtower", other, kingdom, "topdeck") == "trash" {
			owner.Discard = append(owner.Discard[:idx], owner.Discard[idx+1:]...)
			if owner.Cards != nil {
				owner.Cards[gainedID]--
			}
			if kingdom != nil {
				kingdom.AddTrash(gainedID, 1)
			}
			return
		}
		owner.Discard = append(owner.Discard[:idx], owner.Discard[idx+1:]...)
		owner.Deck = append([]string{gainedID}, owner.Deck...)
	}})
	// Bishop (module text): "+$1, +1 VP. Trash a card from your hand.
	// +1 VP per $2 it costs (rounded down). Each other player may trash
	// a card from their hand." Owner part is mandatory (the +$1/+1VP
	// are granted even with an empty hand). Opponent part (Phase 6B):
	// consulted on the OPPONENT via MayDo("bishop", default true) --
	// with no entry the opponent trashes their weakest/priority pick
	// (chooseTrashFromHand, beneficial=true) as before for the owner;
	// a deny leaves their hand untouched. Bishop is NOT an Attack
	// (printed types: Action only), so AttackBlocked does not guard
	// the opponent part. On a successful opponent trash they get
	// +1 VP and +$1 per $1 of the trashed card's printed Cost (module
	// text; the FAQ's token note only restricts VP *tokens* to the
	// Bishop player — opponents' VP is tracked via VPTokens here,
	// indistinguishable in VP totals).
	RegisterCard(&Card{ID: "bishop", HasCoinInText: true, Name: "Bishop", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 1
		owner.VPTokens += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash != "" && owner.TrashCardFromHand(kingdom, trash, 1) {
			owner.VPTokens += MustCard(trash).Cost / 2
		}
		if opponent == nil || kingdom == nil {
			return
		}
		if !opponent.MayDo("bishop", owner, kingdom, true) {
			return
		}
		oppTrash := opponent.chooseTrashFromHand(owner, kingdom, true)
		if oppTrash != "" && opponent.TrashCardFromHand(kingdom, oppTrash, 1) {
			opponent.Coins += MustCard(oppTrash).Cost
			opponent.VPTokens += 1
		}
	}})
	RegisterCard(&Card{ID: "monument", HasCoinInText: true, Name: "Monument", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		owner.VPTokens += 1
	}})
	RegisterCard(&Card{ID: "quarry", Name: "Quarry", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
		owner.CostReduction += 2 * quantity
	}})
	RegisterCard(&Card{ID: "talisman", Name: "Talisman", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += quantity }})
	RegisterCard(&Card{ID: "workers_village", Name: "Worker's Village", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		owner.Buys += 1
	}})
	RegisterCard(&Card{ID: "city", HasCoinInText: true, Name: "City", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		empties := emptyPileCount(kingdom)
		if empties >= 1 {
			owner.Draw(1)
			owner.Buys += 1
		}
		if empties >= 2 {
			owner.Coins += 1
		}
	}})
	RegisterCard(&Card{ID: "contraband", Name: "Contraband", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 3, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
	}})
	RegisterCard(&Card{ID: "counting_house", Name: "Counting House", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		newDiscard := make([]string, 0, len(owner.Discard))
		coppers := 0
		for _, cardID := range owner.Discard {
			if cardID == "copper" {
				coppers++
			} else {
				newDiscard = append(newDiscard, cardID)
			}
		}
		owner.Discard = newDiscard
		owner.Hand["copper"] += coppers
	}})
	RegisterCard(&Card{ID: "mint", Name: "Mint", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for _, priority := range owner.Priorities.TreasurePlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && MustCard(id).HasType(CardTypeTreasure) {
				_ = owner.GainToHand(kingdom, id, 1)
				return
			}
		}
	}})
	RegisterCard(&Card{ID: "mountebank", HasCoinInText: true, Name: "Mountebank", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if AttackBlocked(opponent) {
			return
		}
		if opponent.Hand["curse"] > 0 {
			_ = opponent.DiscardCardFromHand("curse", 1)
		} else {
			_ = opponent.Gain(kingdom, "curse", 1)
			_ = opponent.Gain(kingdom, "copper", 1)
		}
	}})
	RegisterCard(&Card{ID: "rabble", Name: "Rabble", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Draw(3)
		if AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 3)
		kept := make([]string, 0, 3)
		for _, id := range revealed {
			card := MustCard(id)
			if card.HasType(CardTypeAction) || card.HasType(CardTypeTreasure) {
				opponent.Discard = append(opponent.Discard, id)
			} else {
				kept = append(kept, id)
			}
		}
		for i := len(kept) - 1; i >= 0; i-- {
			opponent.Deck = append([]string{kept[i]}, opponent.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "vault", HasCoinInText: true, Name: "Vault", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		// Wave-5 choice policy: discard any number of cards, +$1 per
		// card discarded. The amount is queried after the draw with
		// max = current hand size; the default is the old heuristic
		// loop count (discard down to 3 cards in hand, i.e.
		// max(0, handSize-3)), so with no AmountPriority entry the
		// loop below discards exactly as many cards as before. Picks
		// still come from chooseDiscardCard (beneficial=true).
		handSize := totalInHand(owner)
		defaultAmount := handSize - 3
		if defaultAmount < 0 {
			defaultAmount = 0
		}
		amount := owner.ChooseAmount("vault", opponent, kingdom, handSize, defaultAmount)
		for i := 0; i < amount; i++ {
			id := chooseDiscardCard(owner, opponent, kingdom, true)
			if id == "" || !owner.DiscardCardFromHand(id, 1) {
				break
			}
			owner.Coins += 1
		}
		// Opponent part (module text): "Each other player may discard
		// 2 cards, to draw a card." Phase 6B: the may is
		// MayDo("vault", default true) consulted on the OPPONENT
		// before the discard pair; a deny means no discard and no
		// draw for them. Caveat (documented same-key collision): the
		// owner's own discard amount above also uses the "vault" key
		// (ChooseAmount), so a strategy cannot independently key the
		// two Vault decisions by card ID alone.
		if opponent != nil && totalInHand(opponent) >= 2 && opponent.MayDo("vault", owner, kingdom, true) {
			id1 := chooseDiscardCard(opponent, owner, kingdom, false)
			id2 := chooseDiscardCard(opponent, owner, kingdom, false)
			if id1 != "" && id2 != "" && opponent.DiscardCardFromHand(id1, 1) && opponent.DiscardCardFromHand(id2, 1) {
				opponent.Draw(1)
			}
		}
	}})
	RegisterCard(&Card{ID: "venture", Name: "Venture", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		for i := 0; i < quantity; i++ {
			owner.Coins += 1
			revealed := []string{}
			for {
				id, ok := owner.RemoveTopDeck()
				if !ok {
					break
				}
				if MustCard(id).HasType(CardTypeTreasure) {
					owner.Hand[id]++
					_ = owner.PlayTreasureFromHand(id, 1)
					break
				}
				revealed = append(revealed, id)
			}
			owner.Discard = append(owner.Discard, revealed...)
		}
	}})
	RegisterCard(&Card{ID: "goons", HasCoinInText: true, Name: "Goons", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Coins += 2
		if AttackBlocked(opponent) {
			return
		}
		for totalInHand(opponent) > 3 {
			id := chooseDiscardCard(opponent, owner, kingdom, false)
			if id == "" || !opponent.DiscardCardFromHand(id, 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "grand_market", HasCoinInText: true, Name: "Grand Market", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "hoard", Name: "Hoard", Cost: 6, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 2 * quantity }})
	RegisterCard(&Card{ID: "bank", Name: "Bank", Cost: 7, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		treasures := 0
		for _, id := range owner.CardsInPlay {
			if MustCard(id).HasType(CardTypeTreasure) {
				treasures++
			}
		}
		owner.Coins += treasures * quantity
	}})
	RegisterCard(&Card{ID: "expand", Name: "Expand", Cost: 7, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		maxCost := MustCard(trash).Cost + 3
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "forge", Name: "Forge", Cost: 7, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		totalCost := 0
		for _, id := range []string{"curse", "estate", "copper"} {
			if owner.Hand[id] > 0 && owner.TrashCardFromHand(kingdom, id, 1) {
				totalCost += MustCard(id).Cost
			}
		}
		if gain := gainByExactCost(kingdom, totalCost); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "kings_court", Name: "King's Court", Cost: 7, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			// Self-target guard (Wave-3 plug-in): never target another
			// King's Court copy (triple self-replay would run away
			// exponentially with 2+ copies in hand).
			if id != "kings_court" && owner.Hand[id] > 0 && MustCard(id).HasType(CardTypeAction) {
				owner.Hand[id]--
				owner.CardsInPlay = append(owner.CardsInPlay, id)
				for i := 0; i < 3; i++ {
					if MustCard(id).PlayAction != nil {
						MustCard(id).PlayAction(owner, opponent, kingdom)
					}
				}
				return
			}
		}
	}})
	RegisterCard(&Card{ID: "peddler", HasCoinInText: true, Name: "Peddler", Cost: 8, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
	}})
}
