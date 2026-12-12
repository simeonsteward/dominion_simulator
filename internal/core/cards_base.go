package core

func init() {
	registerSupplyCards()
	registerBaseCards()
	registerIntrigueCards()
	registerSeasideCards()
	registerProsperityCards()
	registerCornucopiaCards()
	registerHinterlandsCards()
}

func registerSupplyCards() {
	RegisterCard(&Card{ID: "copper", Name: "Copper", Cost: 0, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += quantity }, Points: func(*Player) int { return 0 }})
	RegisterCard(&Card{ID: "silver", Name: "Silver", Cost: 3, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 2 * quantity }, Points: func(*Player) int { return 0 }})
	RegisterCard(&Card{ID: "gold", Name: "Gold", Cost: 6, Types: cardTypes(CardTypeTreasure), Coin: 3, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 3 * quantity }, Points: func(*Player) int { return 0 }})
	RegisterCard(&Card{ID: "curse", Name: "Curse", Cost: 0, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return -1 }})
	RegisterCard(&Card{ID: "estate", Name: "Estate", Cost: 2, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 1 }})
	RegisterCard(&Card{ID: "duchy", Name: "Duchy", Cost: 5, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 3 }})
	RegisterCard(&Card{ID: "province", Name: "Province", Cost: 8, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 6 }})
}

func registerBaseCards() {
	RegisterCard(&Card{ID: "cellar", Name: "Cellar", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		// Wave-5 choice policy: discard any number of cards, then draw
		// that many. The default amount is the old junk-only count
		// (Victory cards in hand), capped by hand size via ChooseAmount.
		// Picks come from chooseDiscardCard with beneficial=true, so an
		// AmountPriority override discards the strategy's
		// BeneficialDiscardPriority-ranked cards even when they are not
		// junk; with no entry the fallback picks Victory cards first,
		// reproducing the previous behaviour.
		junkCount := 0
		for _, cardID := range SortedHandIDs(owner) {
			if !IsCard(cardID) {
				continue
			}
			if MustCard(cardID).HasType(CardTypeVictory) {
				junkCount += owner.Hand[cardID]
			}
		}
		amount := owner.ChooseAmount("cellar", opponent, kingdom, totalInHand(owner), junkCount)
		discards := 0
		for i := 0; i < amount; i++ {
			cardID := ""
			if owner.Priorities == nil {
				// chooseDiscardCard dereferences Priorities; preserve
				// the old Victory-only scan when there are none.
				for id, count := range owner.Hand {
					if count > 0 && IsCard(id) && MustCard(id).HasType(CardTypeVictory) {
						cardID = id
						break
					}
				}
			} else {
				cardID = chooseDiscardCard(owner, opponent, kingdom, true)
			}
			if cardID == "" || !owner.DiscardCardFromHand(cardID, 1) {
				break
			}
			discards++
		}
		owner.Draw(discards)
	}})
	RegisterCard(&Card{ID: "chancellor", HasCoinInText: true, Name: "Chancellor", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		// Simulator heuristic: if deck has cards, dump it to discard for faster cycling.
		if len(owner.Deck) > 0 {
			owner.Discard = append(owner.Discard, owner.Deck...)
			owner.Deck = nil
		}
	}})
	RegisterCard(&Card{ID: "moat", Name: "Moat", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) { owner.Draw(2) }})
	RegisterCard(&Card{ID: "harbinger", Name: "Harbinger", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if len(owner.Discard) > 0 {
			cardID := owner.Discard[len(owner.Discard)-1]
			owner.Discard = owner.Discard[:len(owner.Discard)-1]
			owner.Deck = append([]string{cardID}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "merchant", HasCoinInText: true, Name: "Merchant", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.MerchantBonus += 1
	}})
	RegisterCard(&Card{ID: "vassal", HasCoinInText: true, Name: "Vassal", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		cardID, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if MustCard(cardID).HasType(CardTypeAction) {
			owner.Hand[cardID]++
			_ = owner.PlayActionFromHand(cardID, opponent, kingdom)
		} else {
			owner.Discard = append(owner.Discard, cardID)
		}
	}})
	RegisterCard(&Card{ID: "smithy", Name: "Smithy", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) { owner.Draw(3) }})
	RegisterCard(&Card{ID: "village", Name: "Village", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) { owner.Draw(1); owner.Actions += 2 }})
	RegisterCard(&Card{ID: "workshop", Name: "Workshop", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "bureaucrat", Name: "Bureaucrat", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Owner part (gain a Silver onto the deck) is not an attack.
		_ = owner.GainToTopDeck(kingdom, "silver", 1)
		// Attack part: each other player topdecks a Victory card.
		if !AttackBlocked(opponent) {
			for cardID, count := range opponent.Hand {
				if count <= 0 {
					continue
				}
				if MustCard(cardID).HasType(CardTypeVictory) {
					_ = opponent.TopDeckFromHand(cardID, 1)
					break
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "gardens", Name: "Gardens", Cost: 4, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		totalCards := 0
		for _, qty := range owner.Cards {
			totalCards += qty
		}
		return totalCards / 10
	}})
	RegisterCard(&Card{ID: "militia", HasCoinInText: true, Name: "Militia", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if !AttackBlocked(opponent) {
			for totalInHand(opponent) > 3 {
				cardID := chooseDiscardCard(opponent, owner, kingdom, false)
				if cardID == "" || !opponent.DiscardCardFromHand(cardID, 1) {
					break
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "moneylender", HasCoinInText: true, Name: "Moneylender", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if owner.TrashCardFromHand(kingdom, "copper", 1) {
			owner.Coins += 3
		}
	}})
	RegisterCard(&Card{ID: "poacher", HasCoinInText: true, Name: "Poacher", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
		empties := emptyPileCount(kingdom)
		for i := 0; i < empties; i++ {
			cardID := chooseDiscardCard(owner, opponent, kingdom, false)
			if cardID == "" || !owner.DiscardCardFromHand(cardID, 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "remodel", Name: "Remodel", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		maxCost := MustCard(trash).Cost + 2
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "feast", Name: "Feast", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 5, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "throne_room", Name: "Throne Room", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			cardID := priority.CardID
			// Self-target guard (Wave-3 plug-in): never target another
			// Throne Room copy. Without this, 2+ Throne Rooms in hand
			// recursively replay each other (exponential runaway).
			if cardID != "throne_room" && owner.Hand[cardID] > 0 && MustCard(cardID).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
				owner.Hand[cardID]--
				owner.CardsInPlay = append(owner.CardsInPlay, cardID)
				if MustCard(cardID).PlayAction != nil {
					MustCard(cardID).PlayAction(owner, opponent, kingdom)
					MustCard(cardID).PlayAction(owner, opponent, kingdom)
				}
				return
			}
		}
	}})
	RegisterCard(&Card{ID: "bandit", Name: "Bandit", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Owner part (gain a Gold) is not an attack.
		_ = owner.Gain(kingdom, "gold", 1)
		if !AttackBlocked(opponent) {
			revealed := revealTopNCards(opponent, 2)
			trashedTreasure := false
			for _, cardID := range revealed {
				card := MustCard(cardID)
				if !trashedTreasure && card.HasType(CardTypeTreasure) && cardID != "copper" {
					kingdom.AddTrash(cardID, 1)
					opponent.Cards[cardID]--
					trashedTreasure = true
				} else {
					opponent.Discard = append(opponent.Discard, cardID)
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "spy", Name: "Spy", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		// Spy is an Attack: the opponent's reveal is skipped when blocked;
		// the owner's own reveal (above/below) still happens.
		players := []*Player{owner}
		if !AttackBlocked(opponent) {
			players = append(players, opponent)
		}
		for _, p := range players {
			cardID, ok := p.RemoveTopDeck()
			if !ok {
				continue
			}
			card := MustCard(cardID)
			// Discard weak cards, keep stronger cards on top.
			if cardID == "curse" || card.HasType(CardTypeVictory) {
				p.Discard = append(p.Discard, cardID)
			} else {
				p.Deck = append([]string{cardID}, p.Deck...)
			}
		}
	}})
	RegisterCard(&Card{ID: "thief", Name: "Thief", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 2)
		trashed := ""
		for _, cardID := range revealed {
			card := MustCard(cardID)
			if card.HasType(CardTypeTreasure) && cardID != "copper" {
				if trashed == "" || MustCard(cardID).Cost > MustCard(trashed).Cost {
					if trashed != "" {
						opponent.Discard = append(opponent.Discard, trashed)
					}
					trashed = cardID
				} else {
					opponent.Discard = append(opponent.Discard, cardID)
				}
			} else {
				opponent.Discard = append(opponent.Discard, cardID)
			}
		}
		if trashed != "" {
			kingdom.AddTrash(trashed, 1)
			opponent.Cards[trashed]--
			// Simulator heuristic: gain trashed treasure.
			owner.addToDiscard(trashed, 1)
		}
	}})
	// Council Room is not an Attack: the opponent's draw is never blocked.
	RegisterCard(&Card{ID: "council_room", Name: "Council Room", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, _ *Kingdom) { owner.Draw(4); owner.Buys += 1; opponent.Draw(1) }})
	RegisterCard(&Card{ID: "chapel", Name: "Chapel", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5 choice policy: trash up to 4 cards. The default amount
		// is the number of junk cards in hand (Curse/Estate/Copper/
		// Ruins/Shelters and other Victory cards costing <=$2), capped
		// at 4 — with no AmountPriority entry this matches the old
		// junk-only gate under the default junk-first trash priorities.
		// An AmountPriority entry for "chapel" overrides the amount,
		// and the picks themselves come from chooseTrashFromHand, so
		// strategy-ranked picks are trashed even when they are not junk.
		// Local junk predicate (deliberately NOT common JunkCountInHand /
		// IsJunkTrash, whose union also counts Duchy/Province and cheap
		// <=$2 non-Victory cards): only the cards below count toward the
		// default amount, so expensive Victory cards are never junk here.
		junkCount := 0
		for _, id := range SortedHandIDs(owner) {
			if !IsCard(id) {
				continue
			}
			card := MustCard(id)
			if id == "curse" || id == "estate" || id == "copper" ||
				card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter) ||
				(card.HasType(CardTypeVictory) && card.Cost <= 2) {
				junkCount += owner.Hand[id]
			}
		}
		defaultAmount := junkCount
		if defaultAmount > 4 {
			defaultAmount = 4
		}
		amount := owner.ChooseAmount("chapel", opponent, kingdom, 4, defaultAmount)
		for i := 0; i < amount; i++ {
			if owner.Priorities == nil {
				break
			}
			id := owner.chooseTrashFromHand(opponent, kingdom, true)
			if id == "" || !IsCard(id) {
				break
			}
			if !owner.TrashCardFromHand(kingdom, id, 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "library", Name: "Library", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		for totalInHand(owner) < 7 {
			cardID, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			owner.Hand[cardID]++
		}
	}})
	RegisterCard(&Card{ID: "laboratory", Name: "Laboratory", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) { owner.Draw(2); owner.Actions += 1 }})
	RegisterCard(&Card{ID: "market", HasCoinInText: true, Name: "Market", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
		owner.Coins += 1
	}})
	RegisterCard(&Card{ID: "festival", HasCoinInText: true, Name: "Festival", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) { owner.Actions += 2; owner.Buys += 1; owner.Coins += 2 }})
	RegisterCard(&Card{ID: "adventurer", Name: "Adventurer", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		treasuresFound := 0
		revealed := []string{}
		for treasuresFound < 2 {
			cardID, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			card := MustCard(cardID)
			if card.HasType(CardTypeTreasure) {
				owner.Hand[cardID]++
				treasuresFound++
			} else {
				revealed = append(revealed, cardID)
			}
		}
		owner.Discard = append(owner.Discard, revealed...)
	}})
	RegisterCard(&Card{ID: "woodcutter", HasCoinInText: true, Name: "Woodcutter", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "mine", Name: "Mine", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trashID := ""
		for _, priority := range owner.Priorities.TrashPriority {
			if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeTreasure) && priority.Condition(owner, opponent, kingdom) {
				trashID = priority.CardID
				break
			}
		}
		if trashID == "" {
			for cardID, count := range owner.Hand {
				if count > 0 && MustCard(cardID).HasType(CardTypeTreasure) {
					trashID = cardID
					break
				}
			}
		}
		if trashID == "" {
			return
		}
		maxCost := MustCard(trashID).Cost + 3
		if !owner.TrashCardFromHand(kingdom, trashID, 1) {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, true); gain != "" {
			_ = owner.GainToHand(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "sentry", Name: "Sentry", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		revealed := revealTopNCards(owner, 2)
		for _, cardID := range revealed {
			card := MustCard(cardID)
			if cardID == "curse" || card.HasType(CardTypeVictory) {
				kingdom.AddTrash(cardID, 1)
				owner.Cards[cardID]--
				continue
			}
			owner.Discard = append(owner.Discard, cardID)
		}
	}})
	RegisterCard(&Card{ID: "witch", Name: "Witch", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		if !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})
	RegisterCard(&Card{ID: "artisan", Name: "Artisan", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 5, false); gain != "" {
			_ = owner.GainToHand(kingdom, gain, 1)
		}
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID != "" {
			_ = owner.TopDeckFromHand(cardID, 1)
		}
	}})
}
