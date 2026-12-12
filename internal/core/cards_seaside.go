package core

func registerSeasideCards() {
	RegisterCard(&Card{ID: "lighthouse", HasCoinInText: true, Name: "Lighthouse", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.Coins += 1
		owner.NextTurnCoins += 1
	}})
	RegisterCard(&Card{ID: "pearl_diver", Name: "Pearl Diver", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		// Printed: look at the top card; you MAY put it on the bottom
		// of your deck (move top -> bottom, shifting the rest up; the
		// previous swap-top-with-bottom was wrong). Choice via
		// MayDo("pearl_diver", default true).
		if len(owner.Deck) > 1 && owner.MayDo("pearl_diver", opponent, kingdom, true) {
			top := owner.Deck[0]
			owner.Deck = append(owner.Deck[1:], top)
		}
	}})
	RegisterCard(&Card{ID: "ambassador", Name: "Ambassador", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID == "" || owner.Hand[cardID] <= 0 {
			return
		}
		// Amount returned is a strategy choice (default: return 2).
		amount := owner.ChooseAmount("ambassador", opponent, kingdom, 2, 2)
		returns := 0
		for returns < amount && owner.Hand[cardID] > 0 {
			owner.Hand[cardID]--
			owner.Cards[cardID]--
			// Return-to-pile is a raw pile write (kept): queued
			// cards have no Supply pile, so the copy simply vanishes
			// instead of panicking on a nil pile.
			if pile := kingdom.Supply[cardID]; pile != nil {
				pile.Count++
			}
			returns++
		}
		if returns > 0 && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, cardID, 1)
		}
	}})
	RegisterCard(&Card{ID: "fishing_village", HasCoinInText: true, Name: "Fishing Village", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		owner.Coins += 1
		owner.NextTurnActions += 1
		owner.NextTurnCoins += 1
	}})
	RegisterCard(&Card{ID: "lookout", Name: "Lookout", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 3)
		if len(revealed) > 0 {
			kingdom.AddTrash(revealed[0], 1)
			owner.Cards[revealed[0]]--
		}
		if len(revealed) > 1 {
			owner.Discard = append(owner.Discard, revealed[1])
		}
		if len(revealed) > 2 {
			owner.Deck = append([]string{revealed[2]}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "smugglers", Name: "Smugglers", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 0
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 6, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
	// Warehouse: discard exactly 3 cards is instructed by the card
	// text (not a "discard any number" choice), so the count is not a
	// Wave-5 amount choice and is left fixed at 3; which cards are
	// discarded stays discard-priority-shaped via chooseDiscardCard.
	RegisterCard(&Card{ID: "warehouse", Name: "Warehouse", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		owner.Actions += 1
		for i := 0; i < 3; i++ {
			cardID := chooseDiscardCard(owner, opponent, kingdom, false)
			if cardID == "" || !owner.DiscardCardFromHand(cardID, 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "caravan", Name: "Caravan", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.NextTurnCards += 1
	}})
	RegisterCard(&Card{ID: "cutpurse", HasCoinInText: true, Name: "Cutpurse", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Coins += 2
		if !AttackBlocked(opponent) && opponent.Hand["copper"] > 0 {
			_ = opponent.DiscardCardFromHand("copper", 1)
		}
	}})
	RegisterCard(&Card{ID: "salvager", HasCoinInText: true, Name: "Salvager", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		cost := MustCard(trash).Cost
		if owner.TrashCardFromHand(kingdom, trash, 1) {
			owner.Coins += cost
		}
	}})
	RegisterCard(&Card{ID: "sea_hag", Name: "Sea Hag", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(_ *Player, opponent *Player, kingdom *Kingdom) {
		if AttackBlocked(opponent) {
			return
		}
		cardID, ok := opponent.RemoveTopDeck()
		if ok {
			opponent.Discard = append(opponent.Discard, cardID)
		}
		_ = opponent.GainToTopDeck(kingdom, "curse", 1)
	}})
	RegisterCard(&Card{ID: "treasure_map", Name: "Treasure Map", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if owner.Hand["treasure_map"] > 0 {
			_ = owner.TrashCardFromHand(kingdom, "treasure_map", 1)
			owner.Cards["treasure_map"]--
			for i := 0; i < 4; i++ {
				_ = owner.GainToTopDeck(kingdom, "gold", 1)
			}
		}
	}})
	RegisterCard(&Card{ID: "bazaar", HasCoinInText: true, Name: "Bazaar", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		owner.Coins += 1
	}})
	RegisterCard(&Card{ID: "explorer", Name: "Explorer", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if owner.Hand["province"] > 0 {
			_ = owner.GainToHand(kingdom, "gold", 1)
		} else {
			_ = owner.GainToHand(kingdom, "silver", 1)
		}
	}})
	RegisterCard(&Card{ID: "merchant_ship", HasCoinInText: true, Name: "Merchant Ship", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		owner.NextTurnCoins += 2
	}})
	RegisterCard(&Card{ID: "tactician", Name: "Tactician", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		if totalInHand(owner) == 0 {
			return
		}
		owner.DiscardHand()
		owner.NextTurnCards += 5
		owner.NextTurnActions += 1
		owner.NextTurnBuys += 1
	}})
	RegisterCard(&Card{ID: "wharf", Name: "Wharf", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Buys += 1
		owner.NextTurnCards += 2
		owner.NextTurnBuys += 1
	}})
	// Island (real text): "Put this onto your Island mat. Put exactly one
	// card from your hand onto your Island mat." Mat cards are set aside
	// for the rest of the game and count for VP. The old approximation
	// trashed a hand card, which is wrong (the card is kept, not trashed).
	// Engine stand-in: there is no Island mat zone, so the Exile slice is
	// used as the mat (documented approximation): PlayAction exiles one
	// hand card (ExileFromHand; Cards ownership unchanged), and
	// CleanupEffect moves this Island copy from play to Exile. VP still
	// counts because Points is computed from Cards (ownership), which is
	// unchanged by exiling. Wave-3 cleanup discards the LIVE CardsInPlay
	// remainder, so the Island copy removed here lands in Exile exactly
	// once and not also in the discard pile.
	RegisterCard(&Card{ID: "island", Name: "Island", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeVictory), Points: func(*Player) int { return 2 }, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		chosen := owner.chooseTrashFromHand(opponent, kingdom, true)
		if chosen != "" {
			_ = owner.ExileFromHand(chosen)
		}
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner == nil {
			return
		}
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			if owner.CardsInPlay[i] == "island" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				owner.Exile = append(owner.Exile, "island")
				break
			}
		}
	}})
	// Haven (real text): "+1 Card, +1 Action. Set aside a card from your
	// hand. At the start of your next turn, put the set-aside card into
	// your hand." Wave-3 remodel (the topdeck+NextTurnCards approximation
	// is gone): PlayAction sets the chosen hand card aside into the
	// dedicated SetAside zone and appends Haven itself to DurationMat,
	// so cleanup retains the played Haven copy in play while the chosen
	// card sits in SetAside untouched. DurationEffect at the start of
	// the next turn takes the FIRST SetAside entry back into hand and
	// removes one Haven mat entry. Ambiguity (documented): SetAside is a
	// single flat zone shared with Gear/Crypt/Archive-style effects, so
	// with several such effects in flight the first entry may belong to
	// another effect (FIFO pooling); there is no per-entry owner tag.
	// The Haven copy being played is still counted in Hand during
	// PlayAction (the engine moves it to CardsInPlay afterwards), so a
	// "haven" choice is skipped in favour of another hand card (or no
	// set-aside if Haven is the only card) to avoid double-counting it.
	// The mat entry is appended only when a card was actually set aside,
	// so an empty-hand Haven creates no spurious DurationEffect.
	RegisterCard(&Card{ID: "haven", Name: "Haven", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		cardID := chooseDiscardCard(owner, opponent, kingdom, false)
		if cardID == "haven" {
			cardID = ""
			// Deterministic fallback (alphabetically first other
			// card) when the heuristic chose the Haven copy itself.
			for _, id := range SortedHandIDs(owner) {
				if id != "haven" {
					cardID = id
					break
				}
			}
		}
		if cardID != "" && owner.SetAsideFromHand(cardID) {
			owner.DurationMat = append(owner.DurationMat, "haven")
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner == nil {
			return
		}
		if len(owner.SetAside) > 0 {
			_ = owner.TakeFromSetAside(owner.SetAside[0])
		}
		RemoveDurationEntry(owner, "haven")
	}})
	RegisterCard(&Card{ID: "navigator", HasCoinInText: true, Name: "Navigator", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		revealed := revealTopNCards(owner, 5)
		for i := len(revealed) - 1; i >= 0; i-- {
			owner.Deck = append([]string{revealed[i]}, owner.Deck...)
		}
	}})
	// Pirate Ship approximation (pre-existing): real Pirate Ship puts a
	// COIN token on its Pirate Ship mat (at most one per play, if any
	// Treasure was trashed), and its other mode is worth +$1 per mat
	// token. Verified against the card text: those tokens are Coin
	// tokens, NOT VP tokens — they are worth 0 VP at game end, so the
	// VPTokens stand-in below does NOT match scoring (it overstates VP
	// by 1 per trashed Treasure and never grants the future-coin
	// value). PileCounter cannot stand in either: it is one global
	// supply counter, whereas Pirate tokens are per-player mat state.
	// Kept as the documented approximation; the reveal/trash part
	// below is guarded as an Attack.
	RegisterCard(&Card{ID: "pirate_ship", HasCoinInText: true, Name: "Pirate Ship", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 2)
		trashed := false
		for _, id := range revealed {
			if !trashed && MustCard(id).HasType(CardTypeTreasure) {
				kingdom.AddTrash(id, 1)
				opponent.Cards[id]--
				owner.VPTokens++
				trashed = true
			} else {
				opponent.Discard = append(opponent.Discard, id)
			}
		}
	}})
	RegisterCard(&Card{ID: "ghost_ship", Name: "Ghost Ship", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		if AttackBlocked(opponent) {
			return
		}
		for totalInHand(opponent) > 3 {
			cardID := chooseDiscardCard(opponent, owner, kingdom, false)
			if cardID == "" {
				break
			}
			_ = opponent.TopDeckFromHand(cardID, 1)
		}
	}})
}
