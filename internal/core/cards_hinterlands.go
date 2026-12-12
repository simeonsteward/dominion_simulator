package core

func registerHinterlandsCards() {
	RegisterCard(&Card{ID: "duchess", HasCoinInText: true, Name: "Duchess", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		for _, p := range []*Player{owner, opponent} {
			id, ok := p.RemoveTopDeck()
			if !ok {
				continue
			}
			// Keep useful topdecks, discard low-value cards.
			if id == "curse" || id == "estate" {
				p.Discard = append(p.Discard, id)
			} else {
				p.Deck = append([]string{id}, p.Deck...)
			}
		}
		_ = kingdom
	}})
	// Fool's Gold verified against wiki: Treasure-Reaction. "$1 the first
	// time you play a Fool's Gold this turn, otherwise $4. When another
	// player gains a Province, you may trash this from your hand. If you
	// do, gain a Gold onto your deck." NOTE: there is NO real
	// "when you trash this, gain a Gold" text (that premise in the brief
	// does not match the wiki), so no OnTrashEffect is added — trashing a
	// Fool's Gold by other means (e.g. Chapel) must not gain a Gold. The
	// Province reaction is now wired as a Wave-3 WatchGainEffect
	// (watcher in Hand): when OTHER != owner and the gained card is a
	// Province, trash one Fool's Gold from the watcher's hand (heuristic:
	// always take) and gain a Gold onto the watcher's deck. The reaction
	// is a watch, not an on-trash trigger, so OnTrashEffect stays nil.
	// The $1/$4 counting below relies on PlayTreasure running before the
	// move to CardsInPlay: copies already in play are earlier same-turn
	// plays (Cleanup discards in-play cards each turn), and a grouped
	// play of n copies yields 1 + 4*(n-1) when none are in play yet.
	RegisterCard(&Card{ID: "fools_gold", Name: "Fool's Gold", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeReaction), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		played := countInPlay(owner, "fools_gold")
		if played > 0 {
			owner.Coins += 4 * quantity
		} else {
			owner.Coins += 1 + 4*(quantity-1)
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || kingdom == nil {
			return
		}
		if other == owner || gainedID != "province" {
			return
		}
		if owner.TrashCardFromHand(kingdom, "fools_gold", 1) {
			_ = owner.GainToTopDeck(kingdom, "gold", 1)
		}
	}})
	RegisterCard(&Card{ID: "develop", Name: "Develop", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		c := MustCard(trash).Cost
		if gain := gainByExactCost(kingdom, c+1); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
		if gain := gainByExactCost(kingdom, c-1); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
	}})
	RegisterCard(&Card{ID: "oasis", HasCoinInText: true, Name: "Oasis", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
		_ = owner.DiscardCardFromHand(chooseDiscardCard(owner, opponent, kingdom, false), 1)
	}})
	RegisterCard(&Card{ID: "oracle", Name: "Oracle", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Draw(2)
		for _, p := range []*Player{owner, opponent} {
			revealed := revealTopNCards(p, 2)
			for _, id := range revealed {
				if id == "curse" || id == "estate" {
					p.Discard = append(p.Discard, id)
				} else {
					p.Deck = append([]string{id}, p.Deck...)
				}
			}
		}
	}})
	// Scheme (real text): "+1 Card, +1 Action. At end of turn, you may
	// put an Action card from play on top of your deck." Wave-5: the
	// "may" is MayDo("scheme", default true) in CleanupEffect (no
	// entry preserves the previous always-take behaviour; a deny
	// leaves the Action in play to be discarded normally), choosing
	// the most recently played Action = the last
	// non-Scheme Action in CardsInPlay (Scheme itself is in play at
	// CleanupEffect time). Cards (ownership) is unchanged. Wave-3
	// cleanup discards the LIVE CardsInPlay remainder, so the copy
	// removed here does not also land in the discard pile (exactly
	// once, on top of the deck — from where cleanup's Draw(5)
	// immediately draws it into the next hand).
	RegisterCard(&Card{ID: "scheme", Name: "Scheme", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil {
			return
		}
		if !owner.MayDo("scheme", opponent, kingdom, true) {
			return
		}
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			id := owner.CardsInPlay[i]
			if id != "scheme" && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				owner.Deck = append([]string{id}, owner.Deck...)
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "tunnel", Name: "Tunnel", Cost: 3, Types: cardTypes(CardTypeVictory, CardTypeReaction), Points: func(*Player) int { return 2 }})
	RegisterCard(&Card{ID: "crossroads", Name: "Crossroads", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		vpInHand := 0
		for id, n := range owner.Hand {
			if n > 0 && MustCard(id).HasType(CardTypeVictory) {
				vpInHand += n
			}
		}
		owner.Draw(vpInHand)
		owner.Actions += 3
	}})
	RegisterCard(&Card{ID: "jack_of_all_trades", Name: "Jack of All Trades", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = owner.Gain(kingdom, "silver", 1)
		id, ok := owner.RemoveTopDeck()
		if ok && (id == "curse" || id == "estate") {
			owner.Discard = append(owner.Discard, id)
		} else if ok {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
		for totalInHand(owner) < 5 {
			owner.Draw(1)
		}
		nonTreasure := ""
		for id, n := range owner.Hand {
			if n > 0 && !MustCard(id).HasType(CardTypeTreasure) {
				nonTreasure = id
				break
			}
		}
		if nonTreasure != "" {
			_ = owner.TrashCardFromHand(kingdom, nonTreasure, 1)
		}
		_ = opponent
	}})
	RegisterCard(&Card{ID: "noble_brigand", HasCoinInText: true, Name: "Noble Brigand", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 2)
		trashed := ""
		for _, id := range revealed {
			if (id == "gold" || id == "silver") && trashed == "" {
				trashed = id
				kingdom.AddTrash(id, 1)
				opponent.Cards[id]--
			} else {
				opponent.Discard = append(opponent.Discard, id)
			}
		}
		if trashed != "" {
			owner.addToDiscard(trashed, 1)
		}
	}})
	RegisterCard(&Card{ID: "nomad_camp", HasCoinInText: true, Name: "Nomad Camp", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "silk_road", Name: "Silk Road", Cost: 4, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		victories := 0
		for id, n := range owner.Cards {
			if n > 0 && MustCard(id).HasType(CardTypeVictory) {
				victories += n
			}
		}
		return victories / 4
	}})
	RegisterCard(&Card{ID: "spice_merchant", HasCoinInText: true, Name: "Spice Merchant", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.Hand["copper"] > 0 && owner.TrashCardFromHand(kingdom, "copper", 1) {
			owner.Draw(2)
			owner.Actions += 1
		} else {
			owner.Buys += 1
			owner.Coins += 2
		}
		_ = opponent
	}})
	// Trader: PlayAction trashes a hand card and gains a Silver per $1
	// it costs (unchanged). Reaction (printed text, Module_Trader):
	// "When you gain a card, you may reveal this from your hand, to
	// exchange the card for a Silver." Implemented as WatchGainEffect:
	// when the watcher in Hand is the gainer (owner == other) and
	// MayDo("trader", default true) allows, find the just-gained copy
	// in Discard (most recent), else Hand, else Deck top; return it to
	// its pile (Supply Count++, or unshift onto its ordered queue, or
	// re-add a pile of 1 if absent) with Cards--, then gain ONE Silver.
	// Exchange requires a Silver in supply (printed FAQ). The nested
	// Silver Gain runs inside fireWatchGain (hookDepth > 0), so nested
	// firings are suppressed and this cannot recurse. (An earlier
	// Phase-6B version exchanged for Cost-many Silvers and trashed the
	// card; corrected to the printed text.)
	RegisterCard(&Card{ID: "trader", Name: "Trader", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		for i := 0; i < MustCard(trash).Cost; i++ {
			_ = owner.Gain(kingdom, "silver", 1)
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || kingdom == nil || owner != other {
			return
		}
		if !IsCard(gainedID) {
			return
		}
		if kingdom.PileCountFor("silver") <= 0 {
			return // cannot exchange without a Silver to take
		}
		if !owner.MayDo("trader", other, kingdom, true) {
			return
		}
		removed := false
		// Discard (Gain path): remove the most recent matching entry.
		for i := len(owner.Discard) - 1; i >= 0; i-- {
			if owner.Discard[i] == gainedID {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				removed = true
				break
			}
		}
		if !removed && owner.Hand[gainedID] > 0 {
			owner.Hand[gainedID]--
			removed = true
		}
		if !removed && len(owner.Deck) > 0 && owner.Deck[0] == gainedID {
			owner.Deck = owner.Deck[1:]
			removed = true
		}
		if !removed {
			return
		}
		if owner.Cards != nil {
			owner.Cards[gainedID]--
		}
		// Return the exchanged card to its pile (printed text).
		returned := false
		for group, queue := range kingdom.OrderedQueues {
			for _, id := range queue {
				if id == gainedID {
					kingdom.OrderedQueues[group] = append([]string{gainedID}, queue...)
					returned = true
					break
				}
			}
			if returned {
				break
			}
		}
		if !returned {
			if pile := kingdom.Supply[gainedID]; pile != nil {
				pile.Count++
			} else {
				kingdom.addSupply(gainedID, 1)
			}
		}
		_ = owner.Gain(kingdom, "silver", 1)
	}})
	// Cache (real text): "Worth $3. When you gain this, gain 2 Coppers."
	RegisterCard(&Card{ID: "cache", Name: "Cache", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 3, PlayTreasure: func(owner *Player, quantity int) { owner.Coins += 3 * quantity }, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if owner == nil || kingdom == nil {
			return
		}
		_ = owner.Gain(kingdom, "copper", 2)
	}})
	RegisterCard(&Card{ID: "cartographer", Name: "Cartographer", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		revealed := revealTopNCards(owner, 4)
		for i := len(revealed) - 1; i >= 0; i-- {
			owner.Deck = append([]string{revealed[i]}, owner.Deck...)
		}
	}})
	// Embassy (module text): "+5 Cards. Discard 3 cards. --- When you
	// gain this, each other player gains a Silver." PlayAction is the
	// draw-5/discard-3 part (unchanged); OnGainEffect is the on-gain
	// part (mandatory for the opponent, nil-opponent safe per the hook
	// contract: standalone Gain passes a nil opponent).
	RegisterCard(&Card{ID: "embassy", Name: "Embassy", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(5)
		for i := 0; i < 3; i++ {
			_ = owner.DiscardCardFromHand(chooseDiscardCard(owner, opponent, kingdom, false), 1)
		}
	}, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil || opponent == nil || kingdom == nil {
			return
		}
		_ = opponent.Gain(kingdom, "silver", 1)
	}})
	RegisterCard(&Card{ID: "haggler", HasCoinInText: true, Name: "Haggler", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
	}})
	RegisterCard(&Card{ID: "highway", Name: "Highway", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.CostReduction += 1
	}})
	// Ill-Gotten Gains verified against wiki/Rio Grande rules: Treasure
	// (NOT an Attack). "Worth $1. When you play this, you may gain a
	// Copper to your hand. When you gain this, each other player gains a
	// Curse." The on-gain Curse is explicitly NOT blocked by Moat or
	// Lighthouse ("Ill-Gotten Gains is not an Attack, and gaining it is
	// not playing an Attack; cards like Moat do not work against it"),
	// so OnGainEffect below has no AttackBlocked guard. On-play heuristic:
	// always take the Copper (into hand, one per copy played). Direct
	// PlayTreasureFromHand calls pass a nil kingdom, in which case only
	// the $1 is granted.
	RegisterCard(&Card{ID: "ill_gotten_gains", Name: "Ill-Gotten Gains", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		if owner == nil {
			return
		}
		owner.Coins += quantity
		if kingdom != nil {
			for i := 0; i < quantity; i++ {
				_ = owner.GainToHand(kingdom, "copper", 1)
			}
		}
	}, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if opponent == nil || kingdom == nil {
			return
		}
		_ = opponent.Gain(kingdom, "curse", 1)
	}})
	RegisterCard(&Card{ID: "inn", Name: "Inn", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		owner.Actions += 2
		for i := 0; i < 2; i++ {
			_ = owner.DiscardCardFromHand(chooseDiscardCard(owner, opponent, kingdom, false), 1)
		}
	}})
	// Mandarin verified against wiki: on play "+$3. Put a card from your
	// hand on top of your deck" (existing PlayAction ✓, choice heuristic
	// picks an arbitrary hand card). Real text also has a self-hook
	// on-gain part the old code omitted: "When you gain this, put all
	// Treasures you have in play onto your deck (in any order)." That is
	// implementable via OnGainEffect (fires exactly when Mandarin is
	// gained) and is added below; ownership (Cards) is unchanged.
	RegisterCard(&Card{ID: "mandarin", HasCoinInText: true, Name: "Mandarin", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
		for id, n := range owner.Hand {
			if n > 0 {
				_ = owner.TopDeckFromHand(id, 1)
				break
			}
		}
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner == nil {
			return
		}
		var treasures []string
		kept := owner.CardsInPlay[:0]
		for _, id := range owner.CardsInPlay {
			if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				treasures = append(treasures, id)
			} else {
				kept = append(kept, id)
			}
		}
		owner.CardsInPlay = kept
		for i := len(treasures) - 1; i >= 0; i-- {
			owner.Deck = append([]string{treasures[i]}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "margrave", Name: "Margrave", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		owner.Buys += 1
		if AttackBlocked(opponent) {
			return
		}
		for totalInHand(opponent) > 3 {
			_ = opponent.DiscardCardFromHand(chooseDiscardCard(opponent, owner, kingdom, false), 1)
		}
	}})
	RegisterCard(&Card{ID: "stables", Name: "Stables", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		treasure := ""
		for id, n := range owner.Hand {
			if n > 0 && MustCard(id).HasType(CardTypeTreasure) {
				treasure = id
				break
			}
		}
		if treasure != "" && owner.DiscardCardFromHand(treasure, 1) {
			owner.Draw(3)
			owner.Actions += 1
		}
	}})
	RegisterCard(&Card{ID: "border_village", Name: "Border Village", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}})
	RegisterCard(&Card{ID: "farmland", Name: "Farmland", Cost: 6, Types: cardTypes(CardTypeVictory), Points: func(*Player) int { return 2 }})
}
