package core

func registerCornucopiaCards() {
	RegisterCard(&Card{ID: "hamlet", Name: "Hamlet", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if discardIfAble(owner, opponent, kingdom) {
			owner.Actions += 1
		}
		if discardIfAble(owner, opponent, kingdom) {
			owner.Buys += 1
		}
	}})
	RegisterCard(&Card{ID: "fortune_teller", HasCoinInText: true, Name: "Fortune Teller", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Coins += 2
		if AttackBlocked(opponent) {
			return
		}
		revealed := []string{}
		for {
			id, ok := opponent.RemoveTopDeck()
			if !ok {
				break
			}
			if id == "curse" || MustCard(id).HasType(CardTypeVictory) {
				opponent.Deck = append([]string{id}, opponent.Deck...)
				break
			}
			revealed = append(revealed, id)
		}
		opponent.Discard = append(opponent.Discard, revealed...)
	}})
	RegisterCard(&Card{ID: "menagerie", Name: "Menagerie", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		if hasAllUniqueInHand(owner) {
			owner.Draw(3)
		} else {
			owner.Draw(1)
		}
	}})
	RegisterCard(&Card{ID: "farming_village", Name: "Farming Village", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		revealed := []string{}
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if MustCard(id).HasType(CardTypeAction) || MustCard(id).HasType(CardTypeTreasure) {
				owner.Hand[id]++
				break
			}
			revealed = append(revealed, id)
		}
		owner.Discard = append(owner.Discard, revealed...)
	}})
	RegisterCard(&Card{ID: "horse_traders", HasCoinInText: true, Name: "Horse Traders", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Coins += 3
		for i := 0; i < 2; i++ {
			_ = discardIfAble(owner, opponent, kingdom)
		}
	}})
	RegisterCard(&Card{ID: "remake", Name: "Remake", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for i := 0; i < 2; i++ {
			trash := owner.chooseTrashFromHand(opponent, kingdom, true)
			if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
				continue
			}
			if gain := gainByExactCost(kingdom, MustCard(trash).Cost+1); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})
	RegisterCard(&Card{ID: "tournament", HasCoinInText: true, Name: "Tournament", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions += 1
		if owner.Hand["province"] > 0 && owner.DiscardCardFromHand("province", 1) {
			owner.Draw(1)
			owner.Coins += 1
			owner.VPTokens += 1
			return
		}
		_ = owner.Gain(kingdom, "duchy", 1)
	}})
	RegisterCard(&Card{ID: "young_witch", Name: "Young Witch", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		for i := 0; i < 2; i++ {
			_ = discardIfAble(owner, opponent, kingdom)
		}
		if !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})
	RegisterCard(&Card{ID: "harvest", HasCoinInText: true, Name: "Harvest", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(owner, 4)
		seen := map[string]bool{}
		for _, id := range revealed {
			seen[id] = true
		}
		owner.Coins += len(seen)
		owner.Discard = append(owner.Discard, revealed...)
	}})
	// Horn of Plenty verified against wiki (this corrects the brief's
	// "distinct types / exactly that cost" summary): real text is
	// "Worth $0. When you play this, gain a card costing up to $1 per
	// differently named card you have in play, counting this. If it's a
	// Victory card, trash this." So: $0 (no coin bonus — the old
	// +Quantity coins was wrong), count is distinct card *names* in
	// play (not distinct types), and the gain is costing *up to* that
	// count (not exactly). Choice heuristic: owner's BuyPriority via
	// chooseBuyUpToCost, which also skips potion/debt cards. Engine
	// simplification: gainByExactCost/chooseBuyUpToCost skip potion/debt
	// cards entirely (gaining is not buying in this engine), whereas
	// real Dominion cost comparison includes potion/debt components.
	// Also not implemented: trashing this Horn when a Victory card is
	// gained — PlayTreasureFull runs before the card moves hand->play,
	// so there is no clean point in this hook to trash the just-played
	// copy without corrupting the subsequent move.
	RegisterCard(&Card{ID: "horn_of_plenty", Name: "Horn of Plenty", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		if owner == nil || kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			// Distinct names in play, counting this Horn (which the
			// engine has not moved to CardsInPlay yet).
			limit := distinctInPlayCount(owner)
			if countInPlay(owner, "horn_of_plenty") == 0 {
				limit++
			}
			if gain := owner.chooseBuyUpToCost(opponent, kingdom, limit, false); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})
	RegisterCard(&Card{ID: "hunting_party", Name: "Hunting Party", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		seen := map[string]bool{}
		for id, n := range owner.Hand {
			if n > 0 {
				seen[id] = true
			}
		}
		revealed := []string{}
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if !seen[id] {
				owner.Hand[id]++
				break
			}
			revealed = append(revealed, id)
		}
		owner.Discard = append(owner.Discard, revealed...)
	}})
	RegisterCard(&Card{ID: "jester", HasCoinInText: true, Name: "Jester", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if AttackBlocked(opponent) {
			return
		}
		id, ok := opponent.RemoveTopDeck()
		if !ok {
			return
		}
		opponent.Discard = append(opponent.Discard, id)
		if id == "curse" {
			owner.VPTokens += 1
			return
		}
		if kingdom.PileAvailable(id) {
			_ = owner.Gain(kingdom, id, 1)
		}
	}})
	RegisterCard(&Card{ID: "fairgrounds", Name: "Fairgrounds", Cost: 6, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		distinct := 0
		for _, n := range owner.Cards {
			if n > 0 {
				distinct++
			}
		}
		return 2 * (distinct / 5)
	}})
}

func discardIfAble(owner, opponent *Player, kingdom *Kingdom) bool {
	cardID := chooseDiscardCard(owner, opponent, kingdom, false)
	if cardID == "" {
		return false
	}
	return owner.DiscardCardFromHand(cardID, 1)
}

func hasAllUniqueInHand(p *Player) bool {
	for _, n := range p.Hand {
		if n > 1 {
			return false
		}
	}
	return true
}
