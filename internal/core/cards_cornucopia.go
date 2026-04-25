package core

func registerCornucopiaCards() {
	RegisterCard(&Card{ID: "hamlet", Name: "Hamlet", Cost: 2, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if discardIfAble(owner, opponent, kingdom) {
			owner.Actions += 1
		}
		if discardIfAble(owner, opponent, kingdom) {
			owner.Buys += 1
		}
	}})
	RegisterCard(&Card{ID: "fortune_teller", Name: "Fortune Teller", Cost: 3, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Coins += 2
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
	RegisterCard(&Card{ID: "menagerie", Name: "Menagerie", Cost: 3, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		if hasAllUniqueInHand(owner) {
			owner.Draw(3)
		} else {
			owner.Draw(1)
		}
	}})
	RegisterCard(&Card{ID: "farming_village", Name: "Farming Village", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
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
	RegisterCard(&Card{ID: "horse_traders", Name: "Horse Traders", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Coins += 3
		for i := 0; i < 2; i++ {
			_ = discardIfAble(owner, opponent, kingdom)
		}
	}})
	RegisterCard(&Card{ID: "remake", Name: "Remake", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for i := 0; i < 2; i++ {
			trash := owner.chooseTrashFromHand(opponent, kingdom)
			if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
				continue
			}
			if gain := gainByExactCost(kingdom, MustCard(trash).Cost+1); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})
	RegisterCard(&Card{ID: "tournament", Name: "Tournament", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions += 1
		if owner.Hand["province"] > 0 && owner.DiscardCardFromHand("province", 1) {
			owner.Draw(1)
			owner.Coins += 1
			owner.VPTokens += 1
			return
		}
		_ = owner.Gain(kingdom, "duchy", 1)
	}})
	RegisterCard(&Card{ID: "young_witch", Name: "Young Witch", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		for i := 0; i < 2; i++ {
			_ = discardIfAble(owner, opponent, kingdom)
		}
		_ = opponent.Gain(kingdom, "curse", 1)
	}})
	RegisterCard(&Card{ID: "harvest", Name: "Harvest", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(owner, 4)
		seen := map[string]bool{}
		for _, id := range revealed {
			seen[id] = true
		}
		owner.Coins += len(seen)
		owner.Discard = append(owner.Discard, revealed...)
	}})
	RegisterCard(&Card{ID: "horn_of_plenty", Name: "Horn of Plenty", Cost: 5, Type: CardTypeTreasure, Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}})
	RegisterCard(&Card{ID: "hunting_party", Name: "Hunting Party", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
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
	RegisterCard(&Card{ID: "jester", Name: "Jester", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		id, ok := opponent.RemoveTopDeck()
		if !ok {
			return
		}
		opponent.Discard = append(opponent.Discard, id)
		if id == "curse" {
			owner.VPTokens += 1
			return
		}
		if kingdom.Supply[id] != nil && kingdom.Supply[id].Count > 0 {
			_ = owner.Gain(kingdom, id, 1)
		}
	}})
	RegisterCard(&Card{ID: "fairgrounds", Name: "Fairgrounds", Cost: 6, Type: CardTypeVictory, Points: func(owner *Player) int {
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
	cardID := chooseDiscardCard(owner, opponent, kingdom)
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

