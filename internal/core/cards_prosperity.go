package core

func registerProsperityCards() {
	RegisterCard(&Card{ID: "platinum", Name: "Platinum", Cost: 9, Type: CardTypeTreasure, Coin: 5, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 5 * quantity }})
	RegisterCard(&Card{ID: "colony", Name: "Colony", Cost: 11, Type: CardTypeVictory, Points: func(*Player) int { return 10 }})

	RegisterCard(&Card{ID: "loan", Name: "Loan", Cost: 3, Type: CardTypeTreasure, Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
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
	RegisterCard(&Card{ID: "trade_route", Name: "Trade Route", Cost: 3, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom)
		if trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
			owner.Coins += 1
		}
	}})
	RegisterCard(&Card{ID: "watchtower", Name: "Watchtower", Cost: 3, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		for totalInHand(owner) < 6 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "bishop", Name: "Bishop", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 1
		owner.VPTokens += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom)
		if trash != "" && owner.TrashCardFromHand(kingdom, trash, 1) {
			owner.VPTokens += MustCard(trash).Cost / 2
		}
	}})
	RegisterCard(&Card{ID: "monument", Name: "Monument", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		owner.VPTokens += 1
	}})
	RegisterCard(&Card{ID: "quarry", Name: "Quarry", Cost: 4, Type: CardTypeTreasure, Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
		owner.CostReduction += 2 * quantity
	}})
	RegisterCard(&Card{ID: "talisman", Name: "Talisman", Cost: 4, Type: CardTypeTreasure, Coin: 1, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += quantity }})
	RegisterCard(&Card{ID: "workers_village", Name: "Worker's Village", Cost: 4, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		owner.Buys += 1
	}})
	RegisterCard(&Card{ID: "city", Name: "City", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		empties := 0
		for _, pile := range kingdom.Supply {
			if pile.Count == 0 {
				empties++
			}
		}
		if empties >= 1 {
			owner.Draw(1)
			owner.Buys += 1
		}
		if empties >= 2 {
			owner.Coins += 1
		}
	}})
	RegisterCard(&Card{ID: "contraband", Name: "Contraband", Cost: 5, Type: CardTypeTreasure, Coin: 3, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
	}})
	RegisterCard(&Card{ID: "counting_house", Name: "Counting House", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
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
	RegisterCard(&Card{ID: "mint", Name: "Mint", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for _, priority := range owner.Priorities.TreasurePlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && MustCard(id).HasType(CardTypeTreasure) {
				_ = owner.GainToHand(kingdom, id, 1)
				return
			}
		}
	}})
	RegisterCard(&Card{ID: "mountebank", Name: "Mountebank", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if opponent.Hand["curse"] > 0 {
			_ = opponent.DiscardCardFromHand("curse", 1)
		} else {
			_ = opponent.Gain(kingdom, "curse", 1)
			_ = opponent.Gain(kingdom, "copper", 1)
		}
	}})
	RegisterCard(&Card{ID: "rabble", Name: "Rabble", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Draw(3)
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
	RegisterCard(&Card{ID: "vault", Name: "Vault", Cost: 5, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		for {
			id := chooseDiscardCard(owner, opponent, kingdom)
			if id == "" || !owner.DiscardCardFromHand(id, 1) {
				break
			}
			owner.Coins += 1
			if totalInHand(owner) <= 3 {
				break
			}
		}
		if totalInHand(opponent) >= 2 {
			id1 := chooseDiscardCard(opponent, owner, kingdom)
			id2 := chooseDiscardCard(opponent, owner, kingdom)
			if id1 != "" && id2 != "" && opponent.DiscardCardFromHand(id1, 1) && opponent.DiscardCardFromHand(id2, 1) {
				opponent.Draw(1)
			}
		}
	}})
	RegisterCard(&Card{ID: "venture", Name: "Venture", Cost: 5, Type: CardTypeTreasure, Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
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
	RegisterCard(&Card{ID: "goons", Name: "Goons", Cost: 6, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Coins += 2
		for totalInHand(opponent) > 3 {
			id := chooseDiscardCard(opponent, owner, kingdom)
			if id == "" || !opponent.DiscardCardFromHand(id, 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "grand_market", Name: "Grand Market", Cost: 6, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "hoard", Name: "Hoard", Cost: 6, Type: CardTypeTreasure, Coin: 2, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 2 * quantity }})
	RegisterCard(&Card{ID: "bank", Name: "Bank", Cost: 7, Type: CardTypeTreasure, Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		treasures := 0
		for _, id := range owner.CardsInPlay {
			if MustCard(id).HasType(CardTypeTreasure) {
				treasures++
			}
		}
		owner.Coins += treasures * quantity
	}})
	RegisterCard(&Card{ID: "expand", Name: "Expand", Cost: 7, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom)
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
	RegisterCard(&Card{ID: "forge", Name: "Forge", Cost: 7, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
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
	RegisterCard(&Card{ID: "kings_court", Name: "King's Court", Cost: 7, Type: CardTypeAction, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && MustCard(id).HasType(CardTypeAction) {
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
	RegisterCard(&Card{ID: "peddler", Name: "Peddler", Cost: 8, Type: CardTypeAction, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
	}})
}

