package core

func registerIntrigueCards() {
	RegisterCard(&Card{ID: "courtyard", Name: "Courtyard", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID != "" {
			_ = owner.TopDeckFromHand(cardID, 1)
		}
	}})
	RegisterCard(&Card{ID: "lurker", Name: "Lurker", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions += 1
		// Ordered queues: only fronts are trashable from the supply.
		// Iterating candidateSupplyIDs (sorted) also makes this pick
		// deterministic, where ranging the Supply map was not.
		for _, id := range kingdom.candidateSupplyIDs() {
			if kingdom.PileAvailable(id) && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				_ = kingdom.RemoveFromSupply(id, 1)
				kingdom.AddTrash(id, 1)
				return
			}
		}
		for cardID, n := range kingdom.Trash {
			if n > 0 && MustCard(cardID).HasType(CardTypeAction) && kingdom.RemoveFromTrash(cardID, 1) {
				owner.addToDiscard(cardID, 1)
				return
			}
		}
	}})
	// Pawn (real text): choose two different options (+1 Card, +1
	// Action, +1 Buy, +$1). Wave-5 not migrated: ModePriority is keyed
	// only by card ID, so one entry yields one mode string; two
	// ChooseMode("pawn", ...) calls would return the same mode twice
	// (the same-key pair problem documented for Kitsune in
	// cards_risingsun.go, where a heuristic fallback supplies the
	// second slot). Pawn's current fixed +1 Card/+1 Action pair has no
	// such heuristic pair to fall back to, so it is left as is rather
	// than inventing a pair encoding.
	RegisterCard(&Card{ID: "pawn", HasCoinInText: true, Name: "Pawn", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
	}})
	RegisterCard(&Card{ID: "masquerade", Name: "Masquerade", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		opponent.Draw(2)
		passOwner := chooseDiscardCard(owner, opponent, kingdom, false)
		passOpp := chooseDiscardCard(opponent, owner, kingdom, false)
		if passOwner != "" {
			_ = owner.DiscardCardFromHand(passOwner, 1)
			opponent.Hand[passOwner]++
		}
		if passOpp != "" {
			_ = opponent.DiscardCardFromHand(passOpp, 1)
			owner.Hand[passOpp]++
		}
		if trash := owner.chooseTrashFromHand(opponent, kingdom, true); trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
		}
	}})
	RegisterCard(&Card{ID: "shanty_town", Name: "Shanty Town", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		hasAction := false
		for cardID, n := range owner.Hand {
			if n > 0 && MustCard(cardID).HasType(CardTypeAction) {
				hasAction = true
				break
			}
		}
		if !hasAction {
			owner.Draw(2)
		}
	}})
	RegisterCard(&Card{ID: "steward", HasCoinInText: true, Name: "Steward", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5 choice policy: choose one mode -- "trash" (trash 2),
		// "draw" (+2 Cards) or "coins" (+$2). The default is the old
		// heuristic: "trash" when at least 2 Curse/Estate/Copper are
		// in hand, otherwise "draw" (the "coins" branch was never
		// chosen by that heuristic and is reachable only via a
		// ModePriority override). Unknown mode strings fall back to
		// the heuristic default.
		trashable := 0
		for _, id := range []string{"curse", "estate", "copper"} {
			trashable += owner.Hand[id]
		}
		defaultMode := "draw"
		if trashable >= 2 {
			defaultMode = "trash"
		}
		mode := owner.ChooseMode("steward", opponent, kingdom, defaultMode)
		switch mode {
		case "trash", "draw", "coins":
		default:
			mode = defaultMode
		}
		switch mode {
		case "trash":
			for i := 0; i < 2; i++ {
				if trash := owner.chooseTrashFromHand(opponent, kingdom, true); trash != "" {
					_ = owner.TrashCardFromHand(kingdom, trash, 1)
				}
			}
		case "coins":
			owner.Coins += 2
		default: // "draw"
			owner.Draw(2)
		}
	}})
	RegisterCard(&Card{ID: "swindler", HasCoinInText: true, Name: "Swindler", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if AttackBlocked(opponent) {
			return
		}
		cardID, ok := opponent.RemoveTopDeck()
		if !ok {
			return
		}
		cost := MustCard(cardID).Cost
		kingdom.AddTrash(cardID, 1)
		opponent.Cards[cardID]--
		if gain := gainByExactCost(kingdom, cost); gain != "" {
			_ = opponent.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "wishing_well", Name: "Wishing Well", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if len(owner.Deck) == 0 {
			return
		}
		guess := mostCommonCard(owner)
		top := owner.Deck[0]
		if guess == top {
			owner.Draw(1)
		}
	}})
	RegisterCard(&Card{ID: "baron", HasCoinInText: true, Name: "Baron", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Buys += 1
		if owner.Hand["estate"] > 0 {
			_ = owner.DiscardCardFromHand("estate", 1)
			owner.Coins += 4
		} else {
			_ = owner.Gain(kingdom, "estate", 1)
		}
	}})
	RegisterCard(&Card{ID: "bridge", HasCoinInText: true, Name: "Bridge", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 1
		owner.CostReduction += 1
	}})
	RegisterCard(&Card{ID: "conspirator", HasCoinInText: true, Name: "Conspirator", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		actionsPlayed := 0
		for _, id := range owner.CardsInPlay {
			if MustCard(id).HasType(CardTypeAction) {
				actionsPlayed++
			}
		}
		if actionsPlayed >= 2 {
			owner.Draw(1)
			owner.Actions += 1
		}
	}})
	RegisterCard(&Card{ID: "diplomat", Name: "Diplomat", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		if totalInHand(owner) <= 5 {
			owner.Actions += 2
		}
	}})
	RegisterCard(&Card{ID: "ironworks", HasCoinInText: true, Name: "Ironworks", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false)
		if gain == "" {
			return
		}
		_ = owner.Gain(kingdom, gain, 1)
		gained := MustCard(gain)
		if gained.HasType(CardTypeAction) {
			owner.Actions += 1
		}
		if gained.HasType(CardTypeTreasure) {
			owner.Coins += 1
		}
		if gained.HasType(CardTypeVictory) {
			owner.Draw(1)
		}
	}})
	RegisterCard(&Card{ID: "mill", HasCoinInText: true, Name: "Mill", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeVictory), Points: func(*Player) int { return 1 }, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if totalInHand(owner) >= 2 {
			a := chooseDiscardCard(owner, opponent, kingdom, true)
			b := chooseDiscardCard(owner, opponent, kingdom, true)
			if a != "" && owner.DiscardCardFromHand(a, 1) {
				if b != "" && owner.DiscardCardFromHand(b, 1) {
					owner.Coins += 2
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "mining_village", HasCoinInText: true, Name: "Mining Village", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		// Real text: "When you discard this from play, you may trash this.
		// If you do, +$2." The trash decision happens in CleanupEffect
		// (discard-from-play timing), not during PlayAction as the old
		// approximation did. Wave-5: the "may" is
		// MayDo("mining_village", default true) there -- with no entry
		// the copy is always taken as before; a deny leaves the copy
		// in play so cleanup discards it normally instead of trashing.
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil || owner == nil {
			return
		}
		if !owner.MayDo("mining_village", opponent, kingdom, true) {
			return
		}
		// Remove one copy of this card from play, trash it, gain +$2.
		// Ownership (Cards) drops by one; the copy goes to the trash.
		// Wave-3 cleanup discards the LIVE CardsInPlay remainder, so
		// the copy removed here goes to the trash exactly once and
		// not also to the discard pile. (The +$2 is granted here and
		// then reset to 0 by cleanup's final step, as with any
		// end-of-turn coins.)
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			if owner.CardsInPlay[i] == "mining_village" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				break
			}
		}
		owner.Cards["mining_village"]--
		kingdom.AddTrash("mining_village", 1)
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "secret_passage", Name: "Secret Passage", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID == "" || owner.Hand[cardID] <= 0 {
			return
		}
		owner.Hand[cardID]--
		idx := len(owner.Deck) / 2
		owner.Deck = append(owner.Deck[:idx], append([]string{cardID}, owner.Deck[idx:]...)...)
	}})
	RegisterCard(&Card{ID: "courtier", HasCoinInText: true, Name: "Courtier", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		if totalInHand(owner) == 0 {
			return
		}
		owner.Coins += 3
	}})
	RegisterCard(&Card{ID: "duke", Name: "Duke", Cost: 5, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int { return owner.Cards["duchy"] }})
	RegisterCard(&Card{ID: "minion", HasCoinInText: true, Name: "Minion", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		// Wave-5 choice policy: modes "coins" (+$2) and "discard_hand"
		// (discard hand, draw 4, attack). The default is the old
		// heuristic evaluated here, before either branch mutates
		// Coins/hand: "coins" when Coins < 5, else "discard_hand".
		// Unknown mode strings fall back to that default.
		defaultMode := "discard_hand"
		if owner.Coins < 5 {
			defaultMode = "coins"
		}
		mode := owner.ChooseMode("minion", opponent, kingdom, defaultMode)
		switch mode {
		case "coins", "discard_hand":
		default:
			mode = defaultMode
		}
		if mode == "coins" {
			owner.Coins += 2
			return
		}
		owner.DiscardHand()
		owner.Draw(4)
		if !AttackBlocked(opponent) && totalInHand(opponent) >= 5 {
			opponent.DiscardHand()
			opponent.Draw(4)
		}
	}})
	RegisterCard(&Card{ID: "patrol", Name: "Patrol", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(3)
		revealed := revealTopNCards(owner, 4)
		rest := make([]string, 0, len(revealed))
		for _, cardID := range revealed {
			card := MustCard(cardID)
			if cardID == "curse" || card.HasType(CardTypeVictory) {
				owner.Hand[cardID]++
			} else {
				rest = append(rest, cardID)
			}
		}
		for i := len(rest) - 1; i >= 0; i-- {
			owner.Deck = append([]string{rest[i]}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "replace", Name: "Replace", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		maxCost := MustCard(trash).Cost + 2
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false)
		if gain == "" {
			return
		}
		gainCard := MustCard(gain)
		if gainCard.HasType(CardTypeVictory) {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
			owner.VPTokens += 1
		} else {
			_ = owner.Gain(kingdom, gain, 1)
		}
		if (gainCard.HasType(CardTypeTreasure) || gainCard.HasType(CardTypeAction)) && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})
	RegisterCard(&Card{ID: "torturer", Name: "Torturer", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		if AttackBlocked(opponent) {
			return
		}
		if totalInHand(opponent) > 3 {
			for i := 0; i < 2; i++ {
				cardID := chooseDiscardCard(opponent, owner, kingdom, false)
				if cardID == "" || !opponent.DiscardCardFromHand(cardID, 1) {
					break
				}
			}
		} else {
			_ = opponent.GainToHand(kingdom, "curse", 1)
		}
	}})
	RegisterCard(&Card{ID: "trading_post", Name: "Trading Post", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for i := 0; i < 2; i++ {
			trash := owner.chooseTrashFromHand(opponent, kingdom, true)
			if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
				return
			}
		}
		_ = owner.GainToHand(kingdom, "silver", 1)
	}})
	RegisterCard(&Card{ID: "upgrade", Name: "Upgrade", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		cost := MustCard(trash).Cost + 1
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gain := gainByExactCost(kingdom, cost); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "harem", Name: "Harem", Cost: 6, Types: cardTypes(CardTypeTreasure, CardTypeVictory), Coin: 2, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 2 * quantity }, Points: func(*Player) int { return 2 }})
	RegisterCard(&Card{ID: "nobles", Name: "Nobles", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeVictory), Points: func(*Player) int { return 2 }, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		if owner.Actions == 0 {
			owner.Actions += 2
		} else {
			owner.Draw(3)
		}
	}})
}
