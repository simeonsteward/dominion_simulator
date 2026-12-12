package core

import "sort"

// Renaissance (2018) — 25 Kingdom cards, texts verified against
// dominionstrategy.miraheze.org/wiki/Renaissance and the individual card
// pages. Verified list (cost): Acting Troupe $3, Border Guard $2, Cargo
// Ship $3 (Action-Duration), Ducat $2 (Treasure), Experiment $3, Flag
// Bearer $4, Hideout $4, Improve $3, Inventor $4, Lackeys $2, Mountain
// Village $4, Old Witch $5 (Action-Attack), Patron $4 (Action-Reaction),
// Priest $4, Recruiter $5, Research $4 (Action-Duration), Scholar $5,
// Sculptor $5, Seer $5, Silk Merchant $4, Spices $5 (Treasure),
// Swashbuckler $5, Treasurer $5, Villain $5 (Action-Attack), Scepter $5
// (Treasure-Command).
//
// Several costs/texts differ from common misrememberings, and the wiki was
// followed over those: Cargo Ship is $3 (not $4), Hideout $4 (not $2),
// Improve $3 (not "Improvise" $5), Lackeys $2 (not $4), Research $4 (not
// $3), Scholar $5 "Discard your hand. +7 Cards" (not $3 draw-2), Sculptor
// $5 gains to hand up to $4 (not trash-for-VP), Swashbuckler $5 (not $4).
//
// Phase-4 plug-in status (this revision):
//   - On-gain/on-trash SELF-hooks (Phase-2 foundation, docs/mechanics-hooks.md)
//     are wired for Ducat, Lackeys, Silk Merchant and Spices, and Experiment's
//     on-gain second copy (Kingdom.hookDepth suppresses the nested refire, so
//     exactly one extra copy is gained). Improve's Clean-up trash/gain is a
//     CleanupEffect; Scepter uses PlayTreasureFull; Cargo Ship and Research
//     use DurationMat+DurationEffect. Flag Bearer's on-gain/on-trash Flag
//     payoff stays omitted (see its comment): there is no artifact-holding
//     state to record taking the Flag in.
//   - Wave-3 hooks (docs/mechanics-hooks.md) now wire the Projects'
//     ongoing abilities in registerRenaissanceProjects below: TurnStartEffect
//     (Barracks, Canal, Cathedral, City Gate, Crop Rotation, Fair, Piazza,
//     Silos, Sinister Plot), EndOfBuyEffect (Exploration, Pageant),
//     OnShuffleEffect (Star Chart), WatchGainEffect (Academy, Guildhall,
//     Innovation, Road Network) and WatchTrashEffect (Sewers) — project
//     watchers fire only for their owner via the Projects zone. Priest's
//     rest-of-turn trash bonus is now its WatchTrashEffect (fires only
//     while a Priest is in CardsInPlay). ProjectEffect stays nil for all
//     20 (no Renaissance Project prints a one-shot buy effect; nothing is
//     faked at buy time). Still deferred, precisely documented per card:
//     Capitalism (needs PlayTreasures classification in frozen core),
//     Citadel (no first-Action-played tracking / play hook), Fleet
//     (extra round needs RunGame end-condition support).
//   - Wave-5B choice policy (docs/mechanics-hooks.md, choices.go) is
//     wired at: Treasurer (ChooseMode: "trash_treasure" /
//     "gain_from_trash" / "key", default = the old gain-if-available
//     heuristic), Border Guard (ChooseMode with the mode as a card ID
//     naming the revealed card to keep, default = the old heuristic
//     pick), Improve (MayDo around the Clean-up trash/gain), and the
//     Pageant/Sewers Project "may" riders (MayDo, default true).
//     Defaults preserve Wave-4 behaviour. Left unmigrated, documented
//     per card: Patron's reactive Coffer (no choice point), Research /
//     Cargo Ship set-aside handling (no pick to decide here),
//     Exploration (conditional, not a "may"), Cathedral (mandatory
//     trash), Innovation's free play (taken whenever it triggers).
//   - All 5 Renaissance Artifacts remain omitted (documented): Flag, Horn,
//     Key, Lantern, Treasure Chest — no artifact-holding state exists.
//     Local, one-time approximations of their payoffs are noted on Flag
//     Bearer / Border Guard / Swashbuckler / Treasurer below. ("Sarchive"
//     does not exist: the wiki has no such page; it is not registered.)
//   - Scepter is registered Treasure-Command (CardTypeCommand exists in
//     the shared enum).
//
// Remaining engine limitations hit below:
//   - Wave-3 observer hooks exist now, with their documented limits:
//     watchers fire once per unique watched ID per event (so multi-copy
//     gains/trashes and multiple Priest copies in play pay once, not per
//     copy), nested hook firings are suppressed by Kingdom.hookDepth
//     (e.g. a card trashed by Sewers does not fire its own OnTrashEffect),
//     and standalone Gain/Trash paths with a nil opponent scan only the
//     actor's zones (Road Network needs the opponent-aware buy/gain path).
//     No general reveal hook (Patron stays a local Border Guard/Seer
//     approximation) and no artifact-holding state. Sinister Plot tokens
//     are stored as "sinister_plot_token" markers in Player.SetAside.
//     Cargo Ship/Research remain documented DurationEffect-draw
//     approximations (no gained-card set-aside capture).
//   - Villagers/Coffers are plain counters: coordinator spends Villagers
//     into Actions at turn start and Coffers into Coins at Buy start
//     (player.go), so "+1 Villager/Coffers" here is just an increment.
//   - PlayActionFromHand appends the played card to CardsInPlay AFTER
//     PlayAction returns, so a played card cannot cleanly remove itself
//     in all paths (see Experiment return-to-pile). Acting Troupe's
//     self-trash follows the treasure_map/pixie precedent in this codebase.
//   - Supply piles are auto-added for every registered non-landscape card
//     (supply.go auto-add skips Event/Project/Landmark/Way/Prophecy types),
//     so the 25 Kingdom cards need no supply edits and the 20 Projects
//     correctly get no piles.

func init() {
	registerRenaissanceCards()
}

func registerRenaissanceCards() {
	// Acting Troupe ($3, Action) — "+4 Villagers. Trash this."
	// Approx: the self-trash uses TrashCardFromHand on the copy still in
	// hand at effect time (treasure_map/pixie precedent); via
	// PlayActionFromHand the caller re-appends it to CardsInPlay, so the
	// trash is exact for direct PlayAction calls and approximate in full
	// turns. Villager count is exact.
	RegisterCard(&Card{ID: "acting_troupe", Name: "Acting Troupe", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Villagers += 4
		if kingdom != nil && owner.Hand["acting_troupe"] > 0 {
			_ = owner.TrashCardFromHand(kingdom, "acting_troupe", 1)
		}
	}})

	// Border Guard ($2, Action) — "+1 Action. Reveal the top 2 cards of
	// your deck. Put one into your hand and discard the other. If both
	// were Actions, take the Lantern or Horn."
	// Approx: the keep/discard choice is routed through the Wave-5
	// choice policy: ChooseMode("border_guard", ..., default) where the
	// mode string is a card ID naming the revealed card to keep (the
	// Doctor-style "mode as card ID" encoding). The default is the old
	// heuristic pick (Action first, then Treasure, then highest cost;
	// see renaissanceBorderGuardKeepIndex); a returned ID that is one
	// of the revealed cards is kept, anything else falls back to the
	// heuristic pick. The Lantern/Horn artifact payoff is omitted
	// (Artifacts not implemented). Patron reveals during this reveal
	// do grant Coffers (see renaissancePatronCoffers); that reaction
	// is reactive and has no choice point, so it stays unmigrated.
	RegisterCard(&Card{ID: "border_guard", Name: "Border Guard", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 2)
		if len(revealed) == 0 {
			return
		}
		renaissancePatronCoffers(owner, revealed)
		keep := renaissanceBorderGuardKeepIndex(revealed)
		keepID := owner.ChooseMode("border_guard", opponent, kingdom, revealed[keep])
		for i, id := range revealed {
			if id == keepID {
				keep = i
				break
			}
		}
		for i, id := range revealed {
			if i == keep {
				owner.Hand[id]++
			} else {
				owner.Discard = append(owner.Discard, id)
			}
		}
	}})

	// Cargo Ship ($3, Action-Duration) — "+$2. Once this turn, when you
	// gain a card, you may set it aside face up (on this). At the start of
	// your next turn, put it into your hand."
	// Phase-3 remodel: PlayAction puts a DurationMat entry on the mat
	// (copy retained in play across Clean-up by the engine), and
	// DurationEffect fires at the start of the next turn, removes the
	// entry, and Draw(1). Approx (documented deviation): the specific
	// gained card cannot be set aside — there is no gain-observer hook and
	// no set-aside zone — so the DurationEffect draw is unconditional (it
	// overstates Cargo Ship on a turn where nothing was gained) and the
	// arriving card comes from the deck, not the Supply pile.
	// Wave-5B: deliberately unmigrated — the set-aside pick has no
	// choice point here (no gained-card capture), so there is nothing
	// for MayDo/ChooseMode to decide.
	RegisterCard(&Card{ID: "cargo_ship", Name: "Cargo Ship", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		owner.DurationMat = append(owner.DurationMat, "cargo_ship")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		renaissanceRemoveDurationMatEntry(owner, "cargo_ship")
		owner.Draw(1)
	}})

	// Ducat ($2, Treasure) — "+1 Coffers, +1 Buy. When you gain this, you
	// may trash a Copper from your hand." (Coin value 0.)
	// Phase-3: the on-gain clause is the OnGainEffect self-hook (fires via
	// Gain/GainToHand/GainToTopDeck/GainToExile and PurchasePhase buys).
	// Choice heuristic: always take the beneficial option and trash a
	// Copper from hand if one is held. Note the real text has no
	// on-trash/VP effect at all.
	RegisterCard(&Card{ID: "ducat", Name: "Ducat", Cost: 2, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coffers += quantity
		owner.Buys += quantity
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil && owner.Hand["copper"] > 0 {
			_ = owner.TrashCardFromHand(kingdom, "copper", 1)
		}
	}})

	// Experiment ($3, Action) — "+2 Cards, +1 Action. Return this to its
	// pile. When you gain this, gain another Experiment (that doesn't
	// come with another)."
	// Phase-3: the on-gain clause is the OnGainEffect self-hook, which
	// gains one more Experiment. Kingdom.hookDepth is > 0 while the hook
	// fires, so the nested gain's OnGainEffect is suppressed by the
	// engine's non-reentrant guard — verified: gaining one Experiment
	// yields exactly two copies total, never an unbounded refire. Still
	// omitted: return-to-pile on play (Horse/Wish precedent:
	// PlayActionFromHand appends the played card to CardsInPlay after
	// PlayAction, so a clean self-removal mid-effect is not possible);
	// the played copy is discarded at Clean-up like a normal Action.
	RegisterCard(&Card{ID: "experiment", Name: "Experiment", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = owner.Gain(kingdom, "experiment", 1)
		}
	}})

	// Flag Bearer ($4, Action) — "+$2. When you gain or trash this, take
	// the Flag."
	// Approx: +$2 is exact. The Flag artifact ("at Clean-up, draw +1 Card
	// when drawing your hand" while held) is omitted: on-gain/on-trash
	// self-hooks now exist, but there is NO artifact-holding state to
	// record who took the Flag, and Cleanup draws a fixed 5 — so no
	// OnGainEffect/OnTrashEffect is registered and no benefit is faked.
	// Deferred: engine artifact-holder state + Clean-up draw hook.
	RegisterCard(&Card{ID: "flag_bearer", Name: "Flag Bearer", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
	}})

	// Hideout ($4, Action) — "+1 Card, +2 Actions. Trash a card from your
	// hand. If it's a Victory card, gain a Curse."
	// Exact, with the wiki clarification that Curses are not Victory
	// cards (this engine types Curse as Victory, so it is excluded
	// explicitly).
	RegisterCard(&Card{ID: "hideout", Name: "Hideout", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		trashed := renaissanceTrashMandatory(owner, opponent, kingdom)
		if trashed != "" && trashed != "curse" && MustCard(trashed).HasType(CardTypeVictory) {
			_ = owner.Gain(kingdom, "curse", 1)
		}
	}})

	// Improve ($3, Action) — "+$2. At the start of Clean-up, you may trash
	// an Action card you would discard from play this turn, to gain a card
	// costing exactly $1 more than it."
	// Phase-3: +$2 on play is exact; the Clean-up trash/gain is now the
	// CleanupEffect self-hook (fires once per non-retained in-play copy at
	// Clean-up, before discarding). renaissanceImproveCleanup heuristically
	// always takes the option: trash the highest-cost Action in play whose
	// exactly-$1-more gain exists (gainByExactCost, which skips
	// potion/debt), preferring other Actions and falling back to trashing
	// an Improve copy itself (the wiki expressly allows that). Remaining
	// timing nuance (documented, engine snapshot): Cleanup computes the
	// discard list from a snapshot and CleanupEffects "should not rely on
	// modifying CardsInPlay" (player.go) — this effect does remove the
	// trashed Action from CardsInPlay and decrement Cards, but the
	// snapshot discard in the same Cleanup still appends that copy to the
	// discard pile, so in full Turns the trashed card is double-located
	// (trash + discard) until drawn. The trash/gain/Cards bookkeeping
	// itself is exact for direct CleanupEffect calls. Also: direct
	// Cleanup() calls pass a nil kingdom, in which case the effect no-ops
	// (no supply/trash to record against); Turn passes the real kingdom.
	// The trash is recorded with kingdom.AddTrash directly (the card is
	// in play, not in hand, so TrashCardFromHand cannot be used) and
	// therefore does not fire the trashed card's OnTrashEffect.
	// Wave-5B: the whole Clean-up trash/gain is Improve's printed
	// "may", so CleanupEffect is gated on MayDo("improve", ..., true)
	// — the default preserves the always-take behaviour above. Which
	// Action is trashed keeps the highest-cost heuristic pick (the
	// trash-priority lists rank hand cards, not in-play cards, so
	// migrating the pick itself would change behaviour).
	RegisterCard(&Card{ID: "improve", Name: "Improve", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.MayDo("improve", opponent, kingdom, true) {
			renaissanceImproveCleanup(owner, kingdom)
		}
	}})

	// Inventor ($4, Action) — "Gain a card costing up to $4, then cards
	// cost $1 less this turn."
	// Exact amounts: gain bound is $4 (not $5); the -$1 is applied after
	// gaining via CostReduction (reset at Cleanup; applied in
	// PurchasePhase). Gain target uses buy-priority heuristics
	// (renaissanceChooseGainUpTo).
	RegisterCard(&Card{ID: "inventor", Name: "Inventor", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := renaissanceChooseGainUpTo(owner, opponent, kingdom, 4, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
		owner.CostReduction += 1
	}})

	// Lackeys ($2, Action) — "+2 Cards. When you gain this, +2 Villagers."
	// Phase-3: +2 Cards on play exact; on-gain +2 Villagers is the
	// OnGainEffect self-hook (fires on buys and Gain* gains alike).
	RegisterCard(&Card{ID: "lackeys", Name: "Lackeys", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Villagers += 2
	}})

	// Mountain Village ($4, Action) — "+2 Actions. Put a card from your
	// discard pile into your hand; if you can't, +1 Card."
	// Exact structure: when the discard pile is non-empty a card must be
	// taken (heuristic choice in renaissanceDiscardCardToHand); only an
	// empty discard pile draws instead.
	RegisterCard(&Card{ID: "mountain_village", Name: "Mountain Village", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		if !renaissanceDiscardCardToHand(owner) {
			owner.Draw(1)
		}
	}})

	// Old Witch ($5, Action-Attack) — "+3 Cards. Each other player gains
	// a Curse and may trash a Curse from their hand."
	// Exact for the single opponent here: the gained Curse goes to the
	// discard pile (Gain), then a pre-existing Curse in hand is trashed
	// (the simulated player takes the beneficial option).
	RegisterCard(&Card{ID: "old_witch", Name: "Old Witch", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		if opponent != nil {
			_ = opponent.Gain(kingdom, "curse", 1)
			if opponent.Hand["curse"] > 0 {
				_ = opponent.TrashCardFromHand(kingdom, "curse", 1)
			}
		}
	}})

	// Patron ($4, Action-Reaction) — "+1 Villager, +$2. When something
	// causes you to reveal this (using the word "reveal") in an Action
	// phase, +1 Coffers."
	// Approx: the printed part is exact. There is no general reveal
	// hook, so the Reaction is approximated locally: when this player's
	// own Border Guard/Seer reveals a Patron, renaissancePatronCoffers
	// grants the Coffers (the wiki's own FAQ example is Border Guard).
	// Reveals by other cards/effects do not trigger it here.
	// Wave-5B: unmigrated — this Reaction is reactive (no decision
	// point when it fires), so MayDo/ChooseMode have nothing to gate.
	RegisterCard(&Card{ID: "patron", Name: "Patron", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Villagers += 1
		owner.Coins += 2
	}})

	// Priest ($4, Action) — "+$2. Trash a card from your hand. For the
	// rest of this turn, when you trash a card, +$2."
	// Phase-4: +$2 and the mandatory trash are exact. The rest-of-turn
	// bonus is the Wave-3 WatchTrashEffect: it pays +$2 on the owner's
	// later trashes, but ONLY while a Priest is in CardsInPlay. The
	// in-play guard matters: PlayAction runs before PlayActionFromHand
	// appends the played Priest to CardsInPlay (and the Hand zone is
	// also scanned for watchers), so during Priest's own PlayAction —
	// including its mandatory trash — the guard correctly withholds the
	// bonus, matching "when you trash a card" applying only after
	// Priest has taken effect. Documented deviation: watcher dispatch
	// dedups per watched ID per event, so two Priests in play pay +$2
	// total per trash here, not +$2 each as printed.
	RegisterCard(&Card{ID: "priest", Name: "Priest", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		_ = renaissanceTrashMandatory(owner, opponent, kingdom)
	}, WatchTrashEffect: func(owner, other *Player, _ *Kingdom, _ string) {
		if owner == nil || owner != other {
			return
		}
		for _, id := range owner.CardsInPlay {
			if id == "priest" {
				owner.Coins += 2
				return
			}
		}
	}})

	// Recruiter ($5, Action) — "+2 Cards. Trash a card from your hand.
	// +1 Villager per $1 it costs."
	// Exact (draw first, then mandatory trash; Villagers = the trashed
	// card's coin Cost — potion/debt amounts are separate fields and
	// correctly do not count).
	RegisterCard(&Card{ID: "recruiter", Name: "Recruiter", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		trashed := renaissanceTrashMandatory(owner, opponent, kingdom)
		if trashed != "" {
			owner.Villagers += MustCard(trashed).Cost
		}
	}})

	// Research ($4, Action-Duration) — "+1 Action. Trash a card from your
	// hand. Per $1 it costs, set aside a card from your deck face down
	// (on this). At the start of your next turn, put those cards into
	// your hand."
	// Phase-3 remodel: +1 Action and the mandatory trash are exact.
	// DurationMat is a plain []string with no per-entry count storage, so
	// the set-aside count (trashed card's Cost) is encoded as that many
	// DurationMat entries: Clean-up retention counts entries but only one
	// Research copy is in play, so extras do not over-retain; at the next
	// Turn the engine fires DurationEffect once per entry, each firing
	// removes one entry and draws 1 — exact total count and timing.
	// Approx (documented deviation): the set-aside cards are not
	// physically removed from the deck now and handed over next turn;
	// the DurationEffect draws come from the then-current deck. A $0
	// trash adds zero entries (no draw; the copy is discarded at this
	// Clean-up instead of being retained — negligible).
	// Wave-5B: deliberately unmigrated — the set-aside count is fixed
	// by the trashed card's cost (a mandatory amount, not a choice)
	// and the arriving cards are drawn at DurationEffect time, so
	// there is no set-aside pick for the choice policy to decide.
	RegisterCard(&Card{ID: "research", Name: "Research", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trashed := renaissanceTrashMandatory(owner, opponent, kingdom)
		if trashed != "" {
			for i := 0; i < MustCard(trashed).Cost; i++ {
				owner.DurationMat = append(owner.DurationMat, "research")
			}
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		renaissanceRemoveDurationMatEntry(owner, "research")
		owner.Draw(1)
	}})

	// Scepter ($5, Treasure-Command) — "Choose one: +$2; or replay a
	// non-Command Action card you played this turn that's still in play."
	// (Coin 0; CardTypeCommand now exists, so both types registered.)
	// Phase-3: PlayTreasureFull (preferred over PlayTreasure by
	// PlayTreasures, which threads the real opponent/kingdom), applied
	// PER COPY: quantity is looped, and each copy independently replays
	// or pays +$2. Choice heuristic: always replay when a non-Command
	// Action with a PlayAction is still in CardsInPlay — the most recent
	// such copy, whose PlayAction is invoked once more directly (it is
	// already in play; no Action is spent and no card moves). Replay
	// requires a non-nil kingdom; direct nil-kingdom calls fall back to
	// +$2 rather than risk panics inside target effects that gain/trash.
	// With no eligible Action in play, each copy gives +$2.
	RegisterCard(&Card{ID: "scepter", Name: "Scepter", Cost: 5, Types: cardTypes(CardTypeTreasure, CardTypeCommand), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		for i := 0; i < quantity; i++ {
			if kingdom != nil {
				if target := renaissanceScepterReplayTarget(owner); target != "" {
					MustCard(target).PlayAction(owner, opponent, kingdom)
					continue
				}
			}
			owner.Coins += 2
		}
	}})

	// Scholar ($5, Action) — "Discard your hand. +7 Cards."
	// Exact amounts (a $5 terminal draw-7 after discarding hand; at
	// effect time DiscardHand also discards the Scholar copy still in
	// hand under PlayActionFromHand timing — same precedent as Tactician).
	RegisterCard(&Card{ID: "scholar", Name: "Scholar", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DiscardHand()
		owner.Draw(7)
	}})

	// Sculptor ($5, Action) — "Gain a card to your hand costing up to $4.
	// If it's a Treasure, +1 Villager."
	// Exact (gain is to hand via GainToHand, bound $4, Treasure check on
	// the gained card); target uses buy-priority heuristics.
	RegisterCard(&Card{ID: "sculptor", Name: "Sculptor", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		gain := renaissanceChooseGainUpTo(owner, opponent, kingdom, 4, false)
		if gain != "" && owner.GainToHand(kingdom, gain, 1) && MustCard(gain).HasType(CardTypeTreasure) {
			owner.Villagers += 1
		}
	}})

	// Seer ($5, Action) — "+1 Card, +1 Action. Reveal the top 3 cards of
	// your deck. Put the ones costing from $2 to $4 into your hand. Put
	// the rest back in any order."
	// Exact, including the FAQ exclusion of potion/debt cards from
	// "$2-$4" (checked via PotionCost/DebtCost). Rest are put back on
	// top in reveal order ("any order"). Patron reveals grant Coffers
	// locally (see Patron).
	RegisterCard(&Card{ID: "seer", Name: "Seer", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		revealed := revealTopNCards(owner, 3)
		renaissancePatronCoffers(owner, revealed)
		rest := make([]string, 0, len(revealed))
		for _, id := range revealed {
			card := MustCard(id)
			if card.PotionCost == 0 && card.DebtCost == 0 && card.Cost >= 2 && card.Cost <= 4 {
				owner.Hand[id]++
			} else {
				rest = append(rest, id)
			}
		}
		owner.Deck = append(rest, owner.Deck...)
	}})

	// Silk Merchant ($4, Action) — "+2 Cards, +1 Buy. When you gain or
	// trash this, +1 Coffers and +1 Villager."
	// Phase-3: +2 Cards/+1 Buy on play exact; both token clauses are
	// self-hooks — OnGainEffect on any Gain*/buy of this card, and
	// OnTrashEffect on any TrashCardFromHand trash of this card (direct
	// kingdom.AddTrash calls bypass hooks per the engine contract).
	RegisterCard(&Card{ID: "silk_merchant", Name: "Silk Merchant", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Buys += 1
	}, OnGainEffect: renaissanceSilkMerchantTokens, OnTrashEffect: renaissanceSilkMerchantTokens})

	// Spices ($5, Treasure) — "$2, +1 Buy. When you gain this, +2 Coffers."
	// Phase-3: $2/+1 Buy per copy on play are exact; the on-gain +2
	// Coffers is the OnGainEffect self-hook.
	RegisterCard(&Card{ID: "spices", Name: "Spices", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 2 * quantity
		owner.Buys += quantity
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coffers += 2
	}})

	// Swashbuckler ($5, Action) — "+3 Cards. If your discard pile has any
	// cards in it: +1 Coffers, then if you have at least 4 Coffers
	// tokens, take the Treasure Chest."
	// Approx: +3 Cards and the +1 Coffers (checked after drawing, so a
	// shuffle during the draw correctly leaves an empty discard and no
	// Coffer) are exact. The Treasure Chest artifact is omitted; as a
	// one-time approximation of its payoff ("at the start of your Buy
	// phase, gain a Gold" while held), meeting the ">=4 Coffers after
	// gaining" condition immediately gains one Gold here. It does not
	// recur on later turns (no artifact state).
	RegisterCard(&Card{ID: "swashbuckler", Name: "Swashbuckler", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(3)
		if len(owner.Discard) > 0 {
			owner.Coffers += 1
			if owner.Coffers >= 4 {
				_ = owner.Gain(kingdom, "gold", 1)
			}
		}
	}})

	// Treasurer ($5, Action) — "+$3. Choose one: Trash a Treasure from
	// your hand; or gain a Treasure from the trash to your hand; or take
	// the Key."
	// Approx: +$3 is exact. Wave-5B: the choose-one is routed through
	// ChooseMode("treasurer", ..., defaultMode) with mode strings
	// "trash_treasure" (trash a Treasure from hand), "gain_from_trash"
	// (gain a Treasure from the trash to hand), and "key" (take the
	// Key — a no-op here: Artifacts are not implemented). The default
	// mode preserves the Wave-4 heuristic exactly: "gain_from_trash"
	// when the trash contains a Treasure (best Treasure first), else
	// "trash_treasure". An unrecognized mode string falls back to the
	// default branch. Forcing a branch whose target is absent is a
	// no-op (the chosen branch simply does nothing). There is no
	// Coffers-per-discard effect on the real card.
	RegisterCard(&Card{ID: "treasurer", Name: "Treasurer", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 3
		defaultMode := renaissanceTreasurerDefaultMode(kingdom)
		mode := owner.ChooseMode("treasurer", opponent, kingdom, defaultMode)
		switch mode {
		case "gain_from_trash":
			_ = renaissanceTreasurerGainFromTrash(owner, kingdom)
		case "trash_treasure":
			_ = renaissanceTreasurerTrashHand(owner, opponent, kingdom)
		case "key":
			// Take the Key: omitted (no artifact-holding state).
		default:
			switch defaultMode {
			case "gain_from_trash":
				_ = renaissanceTreasurerGainFromTrash(owner, kingdom)
			default:
				_ = renaissanceTreasurerTrashHand(owner, opponent, kingdom)
			}
		}
	}})

	// Villain ($5, Action-Attack) — "+2 Coffers. Each other player with 5
	// or more cards in hand discards one costing $2 or more (or reveals
	// they can't)."
	// Exact structure (no Exile involved on the real card): +2 Coffers,
	// then the >=5-cards condition and a >=$2 discard; if no card in
	// hand costs >=$2, nothing is discarded ("reveals they can't").
	// Which qualifying card is discarded is a heuristic
	// (renaissanceVillainDiscardChoice).
	RegisterCard(&Card{ID: "villain", Name: "Villain", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coffers += 2
		if opponent != nil && totalInHand(opponent) >= 5 {
			if id := renaissanceVillainDiscardChoice(opponent, owner, kingdom); id != "" {
				_ = opponent.DiscardCardFromHand(id, 1)
			}
		}
	}})

	registerRenaissanceProjects()
}

// registerRenaissanceProjects registers all 20 Renaissance Projects (wiki
// costs/texts verified against the Renaissance rulebook and the wiki card
// list, re-verified this revision). All are Types: Project at wiki cost
// with ProjectEffect nil (no Renaissance Project prints a one-shot buy
// effect), buyable through the PurchasePhase landscape path
// (AddLandscape + ProjectBuyPriority, ownership in Player.Projects via
// HasProject). Fidelity classes used below:
//
//	Implemented (Wave-3 hooks): the ongoing ability is wired through
//	TurnStartEffect / EndOfBuyEffect / OnShuffleEffect / WatchGainEffect
//	/ WatchTrashEffect, with any heuristic choice or documented
//	deviation named on the card. Project watchers fire only for their
//	owner via the Projects zone. 17 of 20 are in this class.
//
//	Deferred (remains): Capitalism, Citadel, Fleet — each names the
//	exact missing core support (PlayTreasures classification,
//	first-action-played tracking / play hook, RunGame extra round).
//	Nothing is faked for these.
//
// No project is Buy-effect-only: every printed Project text is a
// continuing ability, not a one-shot.
func registerRenaissanceProjects() {
	// Academy ($5, Project) — "When you gain an Action card, +1 Villager."
	// Phase-4: WatchGainEffect (project watcher, self-gains only).
	// Documented deviation: watchers fire once per gain call, so gaining
	// 2+ Actions in one Gain(n) call pays +1 Villager here, not per copy.
	RegisterCard(&Card{ID: "academy", Name: "Academy", Cost: 5, Types: cardTypes(CardTypeProject), WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if owner != other || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeAction) {
			owner.Villagers++
		}
	}})

	// Barracks ($6, Project) — "At the start of your turn, +1 Action."
	// Phase-4: TurnStartEffect (owned projects only, at the owner's
	// turn start after DurationEffects, before the Action phase).
	RegisterCard(&Card{ID: "barracks", Name: "Barracks", Cost: 6, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
	}})

	// Canal ($7, Project) — "During your turns, cards cost $1 less, but
	// not less than $0."
	// Phase-4: TurnStartEffect adds owner.CostReduction++ at the owner's
	// turn start; Cleanup resets CostReduction to 0 at turn end, so it
	// is re-added every turn the owner takes (and never applies on
	// opponents' turns — the field is per-player). PurchasePhase
	// subtracts CostReduction (floored at $0) when buying supply cards,
	// which is where the reduction takes effect. Documented deviation:
	// other cost checks in frozen core/card files (gain bounds via
	// chooseBuyUpToCost, "costs at least $2" discards, ...) keep using
	// raw Cost, so Canal is a half-Canal outside PurchasePhase buys.
	// Landscape (Event/Project) buys are never reduced by
	// CostReduction in PurchasePhase — correct: paying for a Project
	// is not "buying a card" and is not made cheaper.
	RegisterCard(&Card{ID: "canal", Name: "Canal", Cost: 7, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.CostReduction++
	}})

	// Capitalism ($5, Project) — "During your turns, Actions with +$
	// amounts in their text are also Treasures."
	// Deferred (remains): needs PlayTreasures classification in frozen
	// core. playTreasureFromHand (player.go) refuses any card without
	// CardTypeTreasure, and Card has no "+$ in text" classification
	// field, so neither core nor this file can mark an Action as
	// Capitalism-playable-as-Treasure. When core adds it, PlayTreasures
	// must accept Actions whose text has a +$ amount (this file's
	// qualifying cards: cargo_ship, flag_bearer, improve, patron,
	// priest, treasurer — Inventor is expressly excluded by the
	// rulebook: its text has -$1, not +$). Not faked here.
	RegisterCard(&Card{ID: "capitalism", Name: "Capitalism", Cost: 5, Types: cardTypes(CardTypeProject)})

	// Cathedral ($3, Project) — "At the start of your turn, trash a card
	// from your hand." (Mandatory; the cube cannot be removed.)
	// Phase-4: TurnStartEffect trashes one card from hand
	// (renaissanceTrashMandatory heuristic with the real
	// opponent/kingdom) at the owner's turn start. An empty hand
	// trashes nothing. Note this trash is a central trash, so
	// WatchTrash watchers (Priest in play, opponent/self Sewers) see
	// it — correct, Cathedral is a way of trashing.
	RegisterCard(&Card{ID: "cathedral", Name: "Cathedral", Cost: 3, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = renaissanceTrashMandatory(owner, opponent, kingdom)
	}})

	// Citadel ($8, Project) — "The first time you play an Action card
	// during each of your turns, play it again afterwards."
	// Deferred (remains): needs first-action-played tracking (no
	// play-watch hook). Wave-3 watchers cover gain/trash/buy only; there
	// is no after-Action-play project hook (CallReserve("after_action")
	// reaches TavernMat cards, not Projects) and Player has no
	// Actions-played-this-turn field, so this file cannot know which
	// Action play was the owner's first this turn or replay it at the
	// right moment. Needs a core PlayActionFromHand hook + per-turn
	// counter. Not faked here.
	RegisterCard(&Card{ID: "citadel", Name: "Citadel", Cost: 8, Types: cardTypes(CardTypeProject)})

	// City Gate ($3, Project) — "At the start of your turn, +1 Card, then
	// put a card from your hand onto your deck."
	// Phase-4: TurnStartEffect draws 1, then topdecks the heuristically
	// weakest card in hand (renaissanceWeakestInHand: Curse, then
	// Victory, then Copper, then lowest cost — the same scoring as the
	// mandatory-trash fallback; the just-drawn card may be the one
	// topdecked). If the draw found no card (empty deck+discard), the
	// pre-existing hand is still topdecked from, matching the printed
	// mandatory "then put a card from your hand onto your deck".
	RegisterCard(&Card{ID: "city_gate", Name: "City Gate", Cost: 3, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		if id := renaissanceWeakestInHand(owner); id != "" {
			owner.TopDeckFromHand(id, 1)
		}
	}})

	// Crop Rotation ($6, Project) — "At the start of your turn, you may
	// discard a Victory card for +2 Cards."
	// Phase-4: TurnStartEffect heuristically always takes the option
	// when a Victory card is in hand: discard the lowest-cost Victory
	// (renaissanceWeakestVictoryInHand; the engine types Curse as
	// Victory, so Curse is excluded — it is not a Victory card in the
	// real game) before drawing, so a shuffle during the draw includes
	// it, then Draw(2).
	RegisterCard(&Card{ID: "crop_rotation", Name: "Crop Rotation", Cost: 6, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		if id := renaissanceWeakestVictoryInHand(owner); id != "" && owner.DiscardCardFromHand(id, 1) {
			owner.Draw(2)
		}
	}})

	// Exploration ($4, Project) — "At the end of your Buy phase, if you
	// didn't gain any cards during it, +1 Coffers and +1 Villager."
	// (Wiki text verified; the deprecated FAQ said "didn't buy".)
	// Phase-4: EndOfBuyEffect pays +1 Coffers/+1 Villager when
	// len(owner.BoughtThisTurn)==0. EndOfBuy runs inside PurchasePhase
	// before Cleanup resets BoughtThisTurn, so the tracking is intact;
	// buying Exploration itself does not append to BoughtThisTurn, so
	// it triggers the turn it is bought (wiki FAQ). Approximation,
	// documented: the engine has no per-phase gain tracking
	// (GainedThisTurn is turn-wide and includes Action-phase gains,
	// which the wiki expressly does not count), so Buy-phase gains
	// other than buys (which append to BoughtThisTurn) are missed —
	// buys are the normal Buy-phase gains, and BoughtThisTurn empty
	// matches the deprecated "didn't buy any cards" reading.
	RegisterCard(&Card{ID: "exploration", Name: "Exploration", Cost: 4, Types: cardTypes(CardTypeProject), EndOfBuyEffect: func(owner, _ *Player, _ *Kingdom) {
		if len(owner.BoughtThisTurn) == 0 {
			owner.Coffers++
			owner.Villagers++
		}
	}})

	// Fair ($4, Project) — "At the start of your turn, +1 Buy."
	// Phase-4: TurnStartEffect (owned projects only). Clean-up resets
	// Buys to 1, so this yields the printed +1 Buy for the turn.
	RegisterCard(&Card{ID: "fair", Name: "Fair", Cost: 4, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Fleet ($5, Project) — "After the game ends, there's an extra round
	// of turns just for players with this."
	// Deferred (remains): the extra round needs RunGame support in
	// frozen core (game.go). RunGame's Wave-3 turn queue does support
	// ExtraTurns, but that is an immediate extra turn for the current
	// player — not a post-end-condition round taken in turn order by
	// every Fleet owner before final scoring. Needs a RunGame
	// end-condition change: when the normal end triggers, run one
	// extra Turn per Fleet-owning player (in order), then score.
	// Not faked here (no TurnStart/buy-time stand-in).
	RegisterCard(&Card{ID: "fleet", Name: "Fleet", Cost: 5, Types: cardTypes(CardTypeProject)})

	// Guildhall ($5, Project) — "When you gain a Treasure, +1 Coffers."
	// Phase-4: WatchGainEffect (project watcher, self-gains only;
	// buys included — PurchasePhase gains go through gainInternal).
	// The +1 is a Coffers token (the coordinator spends Coffers into
	// Coins at Buy start). Documented deviation: once per gain call,
	// not per copy, for multi-copy single-call gains (watcher dedup).
	RegisterCard(&Card{ID: "guildhall", Name: "Guildhall", Cost: 5, Types: cardTypes(CardTypeProject), WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if owner != other || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeTreasure) {
			owner.Coffers++
		}
	}})

	// Innovation ($6, Project) — "The first time you gain an Action card
	// in each of your turns, you may set it aside. If you do, play it."
	// Phase-4: WatchGainEffect (self-gains only). First-Action-gain
	// heuristic (documented): GainedThisTurn already includes the
	// current gain when watchers fire (gains append before the watch
	// dispatch), so this is the first Action gain of the turn iff it
	// is the only Action entry in GainedThisTurn so far (see
	// renaissanceIsFirstActionGainThisTurn). The "may" is heuristically
	// always taken: one gained copy is located (Hand, then Discard
	// most-recent-first for Gain/buys, then deck top for
	// GainToTopDeck, then Exile/SetAside), moved to hand, and played
	// for free (renaissancePlayFromHandFree — no Action is spent, so
	// it works in the Buy phase too; the played copy ends in
	// CardsInPlay and discards at Clean-up like any played Action).
	// Documented deviations: gains/trashes inside the played card's
	// effect do not fire On*/Watch* hooks (Kingdom.hookDepth is held
	// while watchers dispatch); an OnGainEffect that gains another
	// Action before the watch fires makes the Action count >= 2, so
	// Innovation then misses this gain (see the helper).
	RegisterCard(&Card{ID: "innovation", Name: "Innovation", Cost: 6, Types: cardTypes(CardTypeProject), WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner != other || !IsCard(gainedID) || !MustCard(gainedID).HasType(CardTypeAction) {
			return
		}
		if !renaissanceIsFirstActionGainThisTurn(owner, gainedID) {
			return
		}
		renaissancePlayGainedCardFree(owner, other, kingdom, gainedID)
	}})

	// Pageant ($3, Project) — "At the end of your Buy phase, you may pay
	// $1 for +1 Coffers." (Once per turn; wiki verified.)
	// Phase-4: EndOfBuyEffect (fires exactly once per PurchasePhase on
	// every exit path — once per turn in this engine). Wave-5B: the
	// "may" is gated on MayDo("pageant", ..., true) — the default
	// preserves the old always-pay heuristic when the owner has at
	// least $1 unspent: Coins--, Coffers++ (a Coffers token, spendable
	// next Buy phase).
	RegisterCard(&Card{ID: "pageant", Name: "Pageant", Cost: 3, Types: cardTypes(CardTypeProject), EndOfBuyEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.Coins >= 1 && owner.MayDo("pageant", opponent, kingdom, true) {
			owner.Coins--
			owner.Coffers++
		}
	}})

	// Piazza ($5, Project) — "At the start of your turn, reveal the top
	// card of your deck. If it's an Action, play it." (Wiki verified;
	// mandatory once claimed. Non-Actions return to the top.)
	// Phase-4: TurnStartEffect reveals via RemoveTopDeck (which
	// shuffles first if the deck is empty). A non-Action (or unknown
	// ID) goes straight back on top. An Action is put into hand and
	// played via renaissancePlayFromHandFree: PlayActionFromHand runs
	// the effect-then-move order, and the Action it consumed is
	// refunded (owner.Actions++), because the printed Piazza play is
	// free and spends no Action — at turn start the owner normally
	// has Actions >= 1, and the refund makes the net Action count
	// exactly the Piazza card's own +/-Actions. If Actions < 1 the
	// helper falls back to a manual free play (effect, then
	// hand -> CardsInPlay, then CallReserve("after_action")).
	RegisterCard(&Card{ID: "piazza", Name: "Piazza", Cost: 5, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if !IsCard(id) || !MustCard(id).HasType(CardTypeAction) {
			owner.Deck = append([]string{id}, owner.Deck...)
			return
		}
		owner.Hand[id]++
		renaissancePlayFromHandFree(owner, opponent, kingdom, id)
	}})

	// Road Network ($5, Project) — "When another player gains a Victory
	// card, +1 Card."
	// Phase-4: WatchGainEffect with owner = Road Network owner,
	// other = gainer; the owner draws 1 when other != owner and the
	// gained card is a Victory card. Curse is excluded (the engine
	// types it as Victory; it is not one in the real game). Limitation
	// (Wave-3 semantics): cross-player watches only scan the
	// opponent's zones on paths that know both players (PurchasePhase
	// buys / gainInternal with a real opponent); standalone Gain calls
	// pass a nil opponent and scan only the gainer, so those gains
	// cannot trigger Road Network.
	RegisterCard(&Card{ID: "road_network", Name: "Road Network", Cost: 5, Types: cardTypes(CardTypeProject), WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if owner == nil || other == nil || owner == other || gainedID == "curse" || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeVictory) {
			owner.Draw(1)
		}
	}})

	// Sewers ($3, Project) — "When you trash a card other than with this,
	// you may trash a card from your hand." (Wiki verified — it is a
	// second trash, NOT a draw.)
	// Phase-4: WatchTrashEffect (self-trashes only) trashes one more
	// card from hand (renaissanceTrashMandatory heuristic). Wave-5B:
	// the "may" is gated on MayDo("sewers", ..., true) queried on the
	// watcher (owner) — the default preserves the old always-take
	// behaviour when a card is held. The recursion
	// guard is Kingdom.hookDepth: watchers dispatch with the guard
	// held, so the Sewers-caused trash does not re-trigger Sewers
	// ("other than with this") — and, as a documented side effect, the
	// card trashed by Sewers does not fire its own OnTrashEffect.
	RegisterCard(&Card{ID: "sewers", Name: "Sewers", Cost: 3, Types: cardTypes(CardTypeProject), WatchTrashEffect: func(owner, other *Player, kingdom *Kingdom, _ string) {
		if owner == nil || owner != other {
			return
		}
		if !owner.MayDo("sewers", other, kingdom, true) {
			return
		}
		_ = renaissanceTrashMandatory(owner, other, kingdom)
	}})

	// Silos ($4, Project) — "At the start of your turn, discard any number
	// of Coppers, revealed, and draw that many cards." (Wiki verified.)
	// Phase-4: TurnStartEffect heuristically discards ALL Coppers in
	// hand (DiscardCardFromHand, so OnDiscard hooks fire), then draws
	// that many — discarding first, so a shuffle during the draw
	// includes the Coppers (wiki FAQ). No Coppers: nothing happens.
	RegisterCard(&Card{ID: "silos", Name: "Silos", Cost: 4, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		if n := owner.Hand["copper"]; n > 0 && owner.DiscardCardFromHand("copper", n) {
			owner.Draw(n)
		}
	}})

	// Sinister Plot ($4, Project) — "At the start of your turn, add a
	// token here, or remove your tokens here for +1 Card each."
	// (Wiki verified: each turn either add one token, or remove ALL
	// tokens to draw that many cards — there is no gain trigger.)
	// Phase-4: TurnStartEffect. Token storage (documented): markers
	// named "sinister_plot_token" in Player.SetAside (the Wave-3
	// set-aside zone; Cleanup never touches SetAside, so tokens persist
	// across turns, and the marker ID is not a registered card so it
	// never fires watchers or scores). Heuristic choice: accumulate
	// until 3 tokens are held, then remove them all and draw that many
	// (renaissanceSinisterPlotThreshold).
	RegisterCard(&Card{ID: "sinister_plot", Name: "Sinister Plot", Cost: 4, Types: cardTypes(CardTypeProject), TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		renaissanceSinisterPlotTurnStart(owner)
	}})

	// Star Chart ($3, Project) — "When you shuffle, you may pick one of
	// the cards to go on top." (Wiki verified.)
	// Phase-4: OnShuffleEffect (fires after the shuffle and Shadow
	// partition; opponent is always nil and kingdom is the player's
	// lastKingdom, per Wave 3). Heuristic: always take the option and
	// move the highest-cost card in the shuffled deck to the top
	// (earliest such card on ties; renaissanceMoveHighestCostToTop).
	// The card goes on top of the shuffled cards, i.e. Deck[0] here.
	RegisterCard(&Card{ID: "star_chart", Name: "Star Chart", Cost: 3, Types: cardTypes(CardTypeProject), OnShuffleEffect: func(owner, _ *Player, _ *Kingdom) {
		renaissanceMoveHighestCostToTop(owner)
	}})
}

// renaissanceTrashMandatory trashes one card from owner's hand using the
// mandatory trash priorities (chooseTrashFromHand with beneficial=false),
// returning the trashed card ID or "". Used by the mandatory-trash cards
// (Hideout, Priest, Recruiter, Research).
func renaissanceTrashMandatory(owner, opponent *Player, kingdom *Kingdom) string {
	if owner == nil || kingdom == nil {
		return ""
	}
	// chooseTrashFromHand dereferences Priorities; a player without
	// priorities (direct hook calls in tests, zero-value players)
	// falls back to the same weakest-card scoring.
	trash := ""
	if owner.Priorities != nil {
		trash = owner.chooseTrashFromHand(opponent, kingdom, false)
	} else {
		trash = renaissanceWeakestInHand(owner)
	}
	if trash == "" {
		return ""
	}
	if !owner.TrashCardFromHand(kingdom, trash, 1) {
		return ""
	}
	return trash
}

// renaissanceChooseGainUpTo picks a supply card costing at most maxCost,
// preferring the owner's buy priorities (chooseBuyUpToCost) and falling
// back to a deterministic scan: highest cost first, alphabetical on ties,
// pile non-empty, no potion/debt (gaining is not buying).
func renaissanceChooseGainUpTo(owner, opponent *Player, kingdom *Kingdom, maxCost int, treasureOnly bool) string {
	if owner == nil || kingdom == nil {
		return ""
	}
	if gain := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, treasureOnly); gain != "" {
		return gain
	}
	ids := make([]string, 0, len(kingdom.Supply))
	for id := range kingdom.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	best := ""
	bestCost := -1
	for _, id := range ids {
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 {
			continue
		}
		card := MustCard(id)
		if card.Cost > maxCost || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if treasureOnly && !card.HasType(CardTypeTreasure) {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// renaissancePatronCoffers grants +1 Coffers per Patron among revealed
// cards. This is the local approximation of Patron's Reaction ("when
// something causes you to reveal this in an Action phase, +1 Coffers")
// for the revealing cards implemented in this file (Border Guard, Seer);
// there is no general reveal hook in the engine.
func renaissancePatronCoffers(owner *Player, revealed []string) {
	for _, id := range revealed {
		if id == "patron" {
			owner.Coffers += 1
		}
	}
}

// renaissanceBorderGuardKeepIndex heuristically chooses which revealed
// card Border Guard puts into hand (the Wave-5 default pick; a
// ModePriority card-ID override wins when it names a revealed card):
// prefer Actions, then Treasures, then
// the highest cost; earliest card wins ties.
func renaissanceBorderGuardKeepIndex(revealed []string) int {
	best := 0
	bestScore := -1
	for i, id := range revealed {
		card := MustCard(id)
		score := card.Cost
		switch {
		case card.HasType(CardTypeAction):
			score += 100
		case card.HasType(CardTypeTreasure):
			score += 50
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

// renaissanceDiscardCardToHand moves one card from owner's discard pile
// into hand (Mountain Village's mandatory take). Heuristic choice when
// looking through the discard pile: Actions first, then Treasures, then
// highest cost, alphabetical on ties. Returns false only when the
// discard pile is empty.
func renaissanceDiscardCardToHand(owner *Player) bool {
	if len(owner.Discard) == 0 {
		return false
	}
	distinct := map[string]bool{}
	ids := make([]string, 0)
	for _, id := range owner.Discard {
		if !distinct[id] {
			distinct[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestScore := -1
	for _, id := range ids {
		card := MustCard(id)
		score := card.Cost
		switch {
		case card.HasType(CardTypeAction):
			score += 100
		case card.HasType(CardTypeTreasure):
			score += 50
		}
		if score > bestScore {
			best, bestScore = id, score
		}
	}
	for i := len(owner.Discard) - 1; i >= 0; i-- {
		if owner.Discard[i] == best {
			owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
			break
		}
	}
	owner.Hand[best]++
	return true
}

// renaissanceVillainDiscardChoice picks the card Villain makes the
// opponent discard: the mandatory-discard choice if it costs >=$2,
// otherwise the cheapest qualifying (>= $2) card in hand, alphabetical
// on ties. Returns "" when no card in hand costs >=$2.
func renaissanceVillainDiscardChoice(target, attacker *Player, kingdom *Kingdom) string {
	if choice := chooseDiscardCard(target, attacker, kingdom, false); choice != "" && MustCard(choice).Cost >= 2 {
		return choice
	}
	ids := make([]string, 0, len(target.Hand))
	for id, n := range target.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestCost := 1 << 30
	for _, id := range ids {
		cost := MustCard(id).Cost
		if cost >= 2 && cost < bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

// renaissanceImproveCleanup implements Improve's Clean-up effect (see the
// Improve comment; the "may" gate lives in the registration, this helper
// is the always-take body it guards): find the
// highest-cost Action in CardsInPlay whose exactly-$1-more gain exists
// (gainByExactCost skips potion/debt cards), remove it from play
// (Cards--, kingdom.AddTrash), and gain the exact-cost card. A first pass
// excludes Improve copies themselves (so one Improve's Clean-up does not
// eat another Improve that still gets its own CleanupEffect firing); a
// second pass may trash an Improve itself, which the wiki expressly
// allows. Returns true if a trash+gain happened. Nil kingdom (direct
// Cleanup() calls) no-ops; the trash via AddTrash does not fire the
// trashed card's OnTrashEffect.
func renaissanceImproveCleanup(owner *Player, kingdom *Kingdom) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	for _, includeImprove := range []bool{false, true} {
		bestIdx := -1
		bestCost := -1
		bestGain := ""
		for i, id := range owner.CardsInPlay {
			if !includeImprove && id == "improve" {
				continue
			}
			if !IsCard(id) || !MustCard(id).HasType(CardTypeAction) {
				continue
			}
			cost := MustCard(id).Cost
			gain := gainByExactCost(kingdom, cost+1)
			if gain != "" && cost > bestCost {
				bestIdx, bestCost, bestGain = i, cost, gain
			}
		}
		if bestIdx >= 0 {
			id := owner.CardsInPlay[bestIdx]
			owner.CardsInPlay = append(owner.CardsInPlay[:bestIdx], owner.CardsInPlay[bestIdx+1:]...)
			if owner.Cards[id] > 0 {
				owner.Cards[id]--
			}
			kingdom.AddTrash(id, 1)
			_ = owner.Gain(kingdom, bestGain, 1)
			return true
		}
	}
	return false
}

// renaissanceRemoveDurationMatEntry removes the first DurationMat entry
// equal to cardID (used by DurationEffects, which own removing their own
// entry; iteration uses a snapshot, so this is safe mid-Turn).
func renaissanceRemoveDurationMatEntry(owner *Player, cardID string) {
	for i, id := range owner.DurationMat {
		if id == cardID {
			owner.DurationMat = append(owner.DurationMat[:i], owner.DurationMat[i+1:]...)
			return
		}
	}
}

// renaissanceScepterReplayTarget returns the most recent non-Command
// Action with a PlayAction still in owner's CardsInPlay (Scepter's replay
// target), or "" if none is eligible. CardsInPlay is in play order, so
// scanning backwards finds the most recently played Action first.
func renaissanceScepterReplayTarget(owner *Player) string {
	for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
		id := owner.CardsInPlay[i]
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeAction) && !card.HasType(CardTypeCommand) && card.PlayAction != nil {
			return id
		}
	}
	return ""
}

// renaissanceSilkMerchantTokens is Silk Merchant's shared on-gain and
// on-trash token clause: +1 Coffers and +1 Villager per copy.
func renaissanceSilkMerchantTokens(owner, _ *Player, _ *Kingdom) {
	owner.Coffers++
	owner.Villagers++
}

// renaissanceTreasurerDefaultMode is Treasurer's Wave-5 default mode
// (see the Treasurer registration): "gain_from_trash" when the trash
// contains a Treasure, else "trash_treasure". A nil kingdom defaults
// to "trash_treasure" (both branches no-op without a kingdom).
func renaissanceTreasurerDefaultMode(kingdom *Kingdom) string {
	if kingdom != nil {
		for id, n := range kingdom.Trash {
			if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				return "gain_from_trash"
			}
		}
	}
	return "trash_treasure"
}

// renaissanceTreasurerGainFromTrash gains the best Treasure from the
// trash to owner's hand ("gain a Treasure from the trash to your hand"):
// highest cost, alphabetical on ties. Returns false when the trash holds
// no Treasure. Ownership (Cards) increases; the card leaves the trash.
func renaissanceTreasurerGainFromTrash(owner *Player, kingdom *Kingdom) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	ids := make([]string, 0, len(kingdom.Trash))
	for id, n := range kingdom.Trash {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestCost := -1
	for _, id := range ids {
		if !IsCard(id) || !MustCard(id).HasType(CardTypeTreasure) {
			continue
		}
		if cost := MustCard(id).Cost; cost > bestCost {
			best, bestCost = id, cost
		}
	}
	if best == "" || !kingdom.RemoveFromTrash(best, 1) {
		return false
	}
	owner.Cards[best]++
	owner.Hand[best]++
	owner.GainedThisTurn = append(owner.GainedThisTurn, best)
	return true
}

// renaissanceTreasurerTrashHand trashes a Treasure from owner's hand
// ("Trash a Treasure from your hand"): trash-priority choice restricted
// to Treasures, else the cheapest Treasure in hand (alphabetical on
// ties). Returns true if a Treasure was trashed.
func renaissanceTreasurerTrashHand(owner, opponent *Player, kingdom *Kingdom) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	if owner.Priorities != nil {
		for _, ordered := range [][]CardCondition{owner.Priorities.BeneficialTrashPriority, owner.Priorities.TrashPriority} {
			for _, priority := range ordered {
				if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeTreasure) && priority.Condition(owner, opponent, kingdom) {
					return owner.TrashCardFromHand(kingdom, priority.CardID, 1)
				}
			}
		}
	}
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && MustCard(id).HasType(CardTypeTreasure) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestCost := 1 << 30
	for _, id := range ids {
		if cost := MustCard(id).Cost; cost < bestCost {
			best, bestCost = id, cost
		}
	}
	if best == "" {
		return false
	}
	return owner.TrashCardFromHand(kingdom, best, 1)
}

// renaissanceWeakestInHand returns the heuristically weakest card in
// owner's hand, "" if the hand is empty (or holds only unknown IDs).
// Scoring mirrors chooseTrashFromHand's fallback: Curse, then Victory
// cards, then Copper, then lowest printed cost; alphabetical on ties.
func renaissanceWeakestInHand(owner *Player) string {
	if owner == nil {
		return ""
	}
	best := ""
	bestScore := 1 << 30
	for cardID, count := range owner.Hand {
		if count <= 0 || !IsCard(cardID) {
			continue
		}
		card := MustCard(cardID)
		score := card.Cost * 10
		switch {
		case cardID == "curse":
			score -= 1000
		case card.HasType(CardTypeVictory):
			score -= 100
		case cardID == "copper":
			score -= 50
		}
		if score < bestScore || (score == bestScore && cardID < best) {
			best, bestScore = cardID, score
		}
	}
	return best
}

// renaissanceWeakestVictoryInHand returns the lowest-cost Victory card
// in owner's hand (alphabetical on ties), "" if none. Curse is
// excluded: the engine types it as Victory, but it is not a Victory
// card in the real game (Crop Rotation cannot discard it).
func renaissanceWeakestVictoryInHand(owner *Player) string {
	if owner == nil {
		return ""
	}
	best := ""
	bestCost := 1 << 30
	for cardID, count := range owner.Hand {
		if count <= 0 || cardID == "curse" || !IsCard(cardID) {
			continue
		}
		card := MustCard(cardID)
		if !card.HasType(CardTypeVictory) {
			continue
		}
		if card.Cost < bestCost || (card.Cost == bestCost && cardID < best) {
			best, bestCost = cardID, card.Cost
		}
	}
	return best
}

// renaissancePlayFromHandFree plays one Action copy from owner's hand
// for free (Piazza / Innovation): the printed play spends no Action.
// It uses PlayActionFromHand (effect-then-move order, then
// CallReserve("after_action")) and refunds the Action it consumed, so
// the net Action count changes only by the played card's own
// +/-Actions. PlayActionFromHand can only fail here when
// owner.Actions < 1 (hand/type are checked first) — e.g. Innovation
// during the Buy phase — in which case it falls back to a manual free
// play mirroring PlayActionFromHand's order. Returns false when no
// copy is in hand or the card is not a registered Action.
func renaissancePlayFromHandFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool {
	if owner == nil || !IsCard(cardID) || owner.Hand[cardID] < 1 {
		return false
	}
	card := MustCard(cardID)
	if !card.HasType(CardTypeAction) {
		return false
	}
	if owner.PlayActionFromHand(cardID, opponent, kingdom) {
		owner.Actions++ // refund: the Piazza/Innovation play is free
		return true
	}
	if card.PlayAction != nil {
		card.PlayAction(owner, opponent, kingdom)
	}
	owner.Hand[cardID]--
	owner.CardsInPlay = append(owner.CardsInPlay, cardID)
	owner.CallReserve("after_action", opponent, kingdom)
	return true
}

// renaissanceIsFirstActionGainThisTurn reports whether the gain that
// just fired is the owner's first Action-card gain this turn. The
// central gain paths append to GainedThisTurn BEFORE watchers
// dispatch, so at watch time the current gain is already counted:
// this gain is the first Action gain iff it is the ONLY Action entry
// in GainedThisTurn (earlier non-Action gains, e.g. a Copper bought
// earlier in the turn, do not block Innovation — matching "first
// time you gain an Action card"). gainedID is unused beyond the
// caller's Action check. Documented deviation: a first Action gain
// of 2+ copies in a single Gain(n) call leaves >= 2 Action entries,
// so Innovation does not trigger for it — from GainedThisTurn alone
// that is indistinguishable from a later single gain, and most gains
// in this engine are single-copy.
func renaissanceIsFirstActionGainThisTurn(owner *Player, _ string) bool {
	if owner == nil {
		return false
	}
	actions := 0
	for _, id := range owner.GainedThisTurn {
		if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			actions++
		}
	}
	return actions == 1
}

// renaissancePlayGainedCardFree locates one just-gained copy of cardID
// for Innovation ("you may set it aside. If you do, play it") and
// plays it for free. Zones are searched in an order matching the
// central gain paths: Hand (GainToHand; an older identical hand copy
// is indistinguishable in the string model), then Discard
// most-recent-first (Gain/buys), then the deck top (GainToTopDeck
// prepends and the watch fires immediately), then Exile, then
// SetAside. The copy is moved to hand and played via
// renaissancePlayFromHandFree, ending in CardsInPlay. Returns false
// when no copy can be located (the gain then stands unplayed).
func renaissancePlayGainedCardFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool {
	if owner == nil {
		return false
	}
	if owner.Hand[cardID] < 1 {
		removed := false
		for i := len(owner.Discard) - 1; i >= 0 && !removed; i-- {
			if owner.Discard[i] == cardID {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				removed = true
			}
		}
		if !removed && len(owner.Deck) > 0 && owner.Deck[0] == cardID {
			owner.Deck = owner.Deck[1:]
			removed = true
		}
		for i := len(owner.Exile) - 1; i >= 0 && !removed; i-- {
			if owner.Exile[i] == cardID {
				owner.Exile = append(owner.Exile[:i], owner.Exile[i+1:]...)
				removed = true
			}
		}
		for i := len(owner.SetAside) - 1; i >= 0 && !removed; i-- {
			if owner.SetAside[i] == cardID {
				owner.SetAside = append(owner.SetAside[:i], owner.SetAside[i+1:]...)
				removed = true
			}
		}
		if !removed {
			return false
		}
	}
	if owner.Hand == nil {
		owner.Hand = map[string]int{}
	}
	owner.Hand[cardID]++
	return renaissancePlayFromHandFree(owner, opponent, kingdom, cardID)
}

// renaissanceMoveHighestCostToTop moves the highest-cost card in
// owner's deck to the top (Deck[0]; earliest such card on ties).
// Star Chart's heuristic pick after a shuffle. Unknown IDs are
// skipped; an empty/unknown-only deck is unchanged.
func renaissanceMoveHighestCostToTop(owner *Player) {
	if owner == nil || len(owner.Deck) == 0 {
		return
	}
	best := -1
	bestCost := -1
	for i, id := range owner.Deck {
		if !IsCard(id) {
			continue
		}
		if cost := MustCard(id).Cost; cost > bestCost {
			best, bestCost = i, cost
		}
	}
	if best < 0 {
		return
	}
	id := owner.Deck[best]
	owner.Deck = append(owner.Deck[:best], owner.Deck[best+1:]...)
	owner.Deck = append([]string{id}, owner.Deck...)
}

// renaissanceSinisterPlotMarker is the SetAside marker ID storing one
// Sinister Plot token (see the Sinister Plot registration comment).
const renaissanceSinisterPlotMarker = "sinister_plot_token"

// renaissanceSinisterPlotThreshold is the token count at which the
// simulated player spends Sinister Plot's tokens (remove all, draw
// that many) instead of adding another token.
const renaissanceSinisterPlotThreshold = 3

// renaissanceSinisterPlotTurnStart is Sinister Plot's TurnStartEffect:
// with at least renaissanceSinisterPlotThreshold tokens held, remove
// all of them and draw that many cards; otherwise add one token.
func renaissanceSinisterPlotTurnStart(owner *Player) {
	if owner == nil {
		return
	}
	tokens := 0
	for _, id := range owner.SetAside {
		if id == renaissanceSinisterPlotMarker {
			tokens++
		}
	}
	if tokens >= renaissanceSinisterPlotThreshold {
		kept := make([]string, 0, len(owner.SetAside)-tokens)
		for _, id := range owner.SetAside {
			if id != renaissanceSinisterPlotMarker {
				kept = append(kept, id)
			}
		}
		owner.SetAside = kept
		owner.Draw(tokens)
		return
	}
	owner.SetAside = append(owner.SetAside, renaissanceSinisterPlotMarker)
}
