package core

import "sort"

// Empires (2016) — Kingdom cards only. Costs, types and texts verified
// against dominionstrategy.miraheze.org/wiki/Empires and the individual
// card pages (Archive, Capital, Catapult, Rocks, Chariot Race, Charm,
// City Quarter, Crown, Encampment, Plunder, Engineer, Enchantress,
// Farmers' Market, Forum, Gladiator, Fortune, Groundskeeper, Legionary,
// Overlord, Patrician, Emporium, Royal Blacksmith, Sacrifice, Settlers,
// Bustling Village, Temple, Villa, Wild Hunt, and the 8 Castles).
//
// Verified table (Coin Cost / DebtCost; split piles are separate cards):
//
//	Archive $5 Action/Duration; Capital $5 Treasure;
//	Catapult $3 Action/Attack / Rocks $4 Treasure (split);
//	Chariot Race $3 Action; Charm $5 Treasure; City Quarter 0/8Debt Action;
//	Crown $5 Action/Treasure; Encampment $2 Action / Plunder $5 Treasure (split);
//	Engineer 0/4Debt Action; Enchantress $3 Action/Attack/Duration;
//	Farmers' Market $3 Action; Forum $5 Action;
//	Gladiator $3 Action / Fortune $8+8Debt Treasure (split);
//	Groundskeeper $5 Action; Legionary $5 Action/Attack;
//	Overlord 0/8Debt Action; Patrician $2 Action / Emporium $5 Action (split);
//	Royal Blacksmith 0/8Debt Action; Sacrifice $4 Action;
//	Settlers $2 Action / Bustling Village $5 Action (split);
//	Temple $4 Action; Villa $4 Action; Wild Hunt $5 Action.
//	Castles (one pile in paper Dominion): Humble $3 Treasure/Victory 1VP-base,
//	Crumbling $4 Victory 1VP, Small $5 Action/Victory 2VP, Haunted $6 Victory 2VP,
//	Opulent $7 Action/Victory 3VP, Sprawling $8 Victory 4VP, Grand $9 Victory 5VP,
//	King's $10 Victory 2VP-per-Castle.
//
// Debt: cards with DebtCost>0 (City Quarter 8, Engineer 4, Fortune 8,
// Overlord 8, Royal Blacksmith 8) are bought by paying Coin Cost and then
// taking DebtCost Debt (coordinator PurchasePhase, player.go). Effects that
// gain cards by Coin cost (chooseBuyUpToCost / gainByExactCost) skip
// debt/potion cards, so Engineer/Workshop-type gains can never gain them.
//
// Landscapes (registered below, types Event/Landmark, no supply piles —
// the auto-supply loop in supply.go skips landscape types): all 13
// Empires Events (Advance, Annex, Banquet, Conquest, Delve, Dominate,
// Donate, Ritual, Salt the Earth, Tax, Triumph, Wedding, Windfall) with
// EventEffect, and all 21 Landmarks (Aqueduct, Arena, Bandit Fort,
// Basilica, Baths, Battlefield, Colonnade, Defiled Shrine, Fountain,
// Keep, Labyrinth, Mountain Pass, Museum, Obelisk, Orchard, Palace,
// Tomb, Tower, Triumphal Arch, Wall, Wolf Den) with LandmarkScore.
// Texts/costs were verified against the individual wiki pages. Engine
// limits that shape the landscape implementations: PurchasePhase's
// landscape buy path charges only raw Coin Cost (it ignores DebtCost),
// so debt-cost Events (Annex 8 Debt, Donate 8 Debt, Triumph 5 Debt,
// Wedding 3 Debt) add their Debt inside EventEffect. Wave 3 added
// SupplyPile.Counter (Kingdom.AddPileCounter/PileCounter), the
// SetAside zone, and Watch* observer hooks (shared landscapes fire
// with owner == actor), which now wire Tax (pile Debt tokens taken
// on gain), the Gathering pile-VP counters (Farmers' Market, Temple,
// Wild Hunt), Archive's set-aside duration, and Tomb (+1VP per card
// trashed, WatchTrashEffect). Wave 6 LandmarkTokens now wire the
// gain-triggered pool Landmarks (Aqueduct, Basilica, Battlefield,
// Colonnade, Defiled Shrine, Labyrinth) as per-player taken-VP token
// counts read back by LandmarkScore — see registerEmpiresLandscapes
// for the communal-pool and Buy-phase deviations. Arena, Baths,
// Mountain Pass and Obelisk still score 0: each needs a trigger hook
// or setup/bid state that does not exist — see there per Landmark.
//
// HasCoinInText (Wave 6, Capitalism): set on the Empires Action cards
// whose module text contains a +$ amount (a bare $ amount, e.g.
// Engineer's "costing up to $4", does not count): catapult,
// chariot_race, farmers_market, gladiator, legionary, emporium,
// sacrifice, villa, opulent_castle.
//
// Engine approximations (effects otherwise follow wiki text):
//   - Split piles and Castles are separate cards with their own supply
//     piles (auto-supply in supply.go). Paper setup order (cheaper card on
//     top, only the top card buyable/gainable, emptying the top half not
//     counting as an empty pile) is NOT modelled; e.g. Fortune is buyable
//     before Gladiator runs out, and emptying chariot/gladiator piles would
//     count toward the 3-empty-piles end condition via generic supply.
//     Ordered piles for split/Castle piles are deferred in setup.go.
//   - CardTypeGathering (Farmers' Market, Temple, Wild Hunt) and
//     CardTypeCastle (all Castles) do not exist in types.go, so those
//     types are omitted; Castle-ness is tracked by empiresCastleIDs.
//     Attack, Duration, Command (Overlord), Event and Landmark types ARE
//     used where they exist.
//   - Phase-2 hooks wired here: Capital's CleanupEffect (6 Debt per copy
//     discarded from play), Rocks'/Crumbling Castle's OnGain/OnTrash
//     effects, Fortune's OnBuyEffect, the Castles' OnGainEffects
//     (Crumbling/Haunted/Grand/Sprawling), Forum's/Emporium's/Villa's
//     OnGainEffects, and Attacks' AttackBlocked guards. PlayAction still
//     runs while the played card is still in Hand (PlayActionFromHand
//     moves it afterwards), so self-trash/self-discard options remain
//     approximated where documented per card (Engineer, Small Castle,
//     Farmers' Market).
//   - Gathering pile counters are wired via SupplyPile.Counter
//     (Farmers' Market coins/VP, Temple pile VP taken on gain, Wild
//     Hunt pile VP). Archive uses the SetAside zone + DurationMat
//     (see Archive for the FIFO/counting ambiguity). Remaining
//     approximations needing mechanics that do not exist: Villa's
//     Buy-to-Action phase return (no phase-return hook),
//     Enchantress's opponent-cantrip effect (no opponent ActionPhase
//     hook), Charm's next-gain mode (WatchGainEffect now exists, but
//     a SetAside marker was rejected as messy/unsafe — see Charm),
//     the pool Landmarks (Territory tokens are per-player taken counts:
//     no communal pool caps, and Buy-phase-only triggers fire on any
//     gain — see registerEmpiresLandscapes), Arena/Baths (no
//     buy-phase-start / end-of-turn landscape hook) and Mountain
//     Pass/Obelisk (no bid / chosen-pile setup state), and
//     Groundskeeper's observer trigger for non-Empires Victory gains
//     (see Groundskeeper).

func init() {
	registerEmpiresCards()
}

func registerEmpiresCards() {
	// Archive $5, Action/Duration: +1 Action. Set aside the top 3 cards
	// face down; now and at the start of your next two turns, put one
	// into your hand (wiki verified; there is no +1 Card part — the
	// "now" put is the card draw). Wired with the Wave-3 SetAside zone:
	// PlayAction removes the top 3 from the deck (revealTopNCards;
	// heuristic choice: the first revealed card goes to hand now, the
	// rest are appended to owner.SetAside in order), and appends an
	// "archive" DurationMat entry if any cards remain set aside, so
	// the played copy stays in play across Cleanups until its cards
	// run out. DurationEffect (start of the next two turns) takes the
	// OLDEST set-aside card into hand and removes its mat entry once
	// fewer set-aside cards remain than "archive" mat entries (each
	// live entry still needs a future card). Storage ambiguity,
	// precisely: SetAside is a flat []string of card IDs with no
	// per-play grouping, so with multiple Archives (or other effects
	// sharing the zone) the DurationEffect takes cards FIFO and the
	// counting rule above only tracks totals — two Archives played
	// the same turn still put one card per Archive per turn in total
	// (the snapshot fires once per mat entry), but which physical
	// card came from which Archive is not preserved, and a foreign
	// set-aside card ahead in the queue would be taken first and
	// counted. The mat entry is dropped when SetAside runs out, so
	// the played copy is then discarded at that turn's Cleanup.
	RegisterCard(&Card{ID: "archive", Name: "Archive", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 3)
		if len(revealed) == 0 {
			return
		}
		owner.Hand[revealed[0]]++
		rest := revealed[1:]
		owner.SetAside = append(owner.SetAside, rest...)
		if len(rest) > 0 {
			owner.DurationMat = append(owner.DurationMat, "archive")
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresArchiveDuration(owner)
	}})

	// Capital $5, Treasure: +$6, +1 Buy. When discarded from play take
	// 6 Debt (wiki verified: "take 6 Debt, and then you may pay off
	// Debt"). CleanupEffect fires once per copy in play at Cleanup, so
	// each copy adds its own 6 Debt (a Crown-double-played copy is still
	// one copy in play and takes Debt once, per wiki FAQ). The "pay off
	// Debt right then" opportunity is approximated by the engine's
	// normal Debt payment at the next Buy phase.
	RegisterCard(&Card{ID: "capital", Name: "Capital", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 6, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 6 * quantity
		owner.Buys += quantity
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Debt += 6
	}})

	// Catapult $3, Action/Attack: +$1. Trash a card from hand. If it
	// costs $3+, each other player gains a Curse; if it's a Treasure,
	// each other player discards down to 3 cards. The +$1 and the trash
	// are the owner's own effects (always happen); the Curse/discard
	// parts are the Attack and are skipped when AttackBlocked(opponent).
	RegisterCard(&Card{ID: "catapult", Name: "Catapult", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 1
		trash := empiresTrashChosenCard(owner, opponent, kingdom)
		if trash == "" || opponent == nil || AttackBlocked(opponent) {
			return
		}
		trashed := MustCard(trash)
		if trashed.Cost >= 3 {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
		if trashed.HasType(CardTypeTreasure) {
			discardDownTo(opponent, owner, kingdom, 3)
		}
	}})

	// Rocks $4, Treasure: +$1. When you gain or trash this: if it's
	// your Buy phase gain a Silver onto your deck, otherwise gain a
	// Silver to your hand (wiki verified). Real hooks now: OnTrashEffect
	// gains the Silver to hand (trashes here happen in Action phase;
	// off-turn trashes are also "otherwise", so hand is correct), and
	// OnGainEffect gains it to hand with an OnBuyEffect correction: a
	// Rocks bought in PurchasePhase has its just-gained Silver moved
	// from hand to the top of the deck by OnBuyEffect, matching the
	// Buy-phase destination for the common buy case. Remaining approx:
	// a non-buy gain during your own Buy phase (no OnBuyEffect for
	// Rocks) puts the Silver in hand instead of on the deck — the hooks
	// carry no phase information. The former empiresAfterTrash helper
	// is retired; TrashCardFromHand fires OnTrashEffect itself.
	RegisterCard(&Card{ID: "rocks", Name: "Rocks", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, OnTrashEffect: func(owner, _ *Player, kingdom *Kingdom) {
		_ = owner.GainToHand(kingdom, "silver", 1)
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		_ = owner.GainToHand(kingdom, "silver", 1)
	}, OnBuyEffect: func(owner, _ *Player, _ *Kingdom, boughtID string) {
		if boughtID == "rocks" {
			_ = owner.TopDeckFromHand("silver", 1)
		}
	}})

	// Chariot Race $3, Action: +1 Action. Reveal top card of your deck
	// into your hand; player to your left reveals their top card (back on
	// their deck). If yours costs more (component-wise Coin/Debt/Potion),
	// +$1 and +1VP. (Exact, using empiresCostsMore.) Wave-5: no
	// player choice point; nothing to migrate.
	RegisterCard(&Card{ID: "chariot_race", Name: "Chariot Race", Cost: 3, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		owner.Actions += 1
		mine, mineOK := owner.RemoveTopDeck()
		if mineOK {
			owner.Hand[mine]++
		}
		theirs, theirsOK := opponent.RemoveTopDeck()
		if theirsOK {
			opponent.Deck = append([]string{theirs}, opponent.Deck...)
		}
		if mineOK && theirsOK && empiresCostsMore(MustCard(mine), MustCard(theirs)) {
			owner.Coins += 1
			owner.VPTokens += 1
		}
	}})

	// Charm $5, Treasure: choose one — +1 Buy and +$2; or the next time
	// you gain a card this turn, also gain a differently named card
	// with the same cost (wiki verified; 2022 errata: triggers on the
	// next gain by any means, costs must be identical component-wise,
	// and multiple Charms are cumulative). Approx kept: always the
	// first mode (+1 Buy, +$2 per copy). Wave 3 now provides the
	// missing pieces in principle (WatchGainEffect for a Charm in
	// play observing gains, and the SetAside zone where a "charm
	// chose mode 2" marker could be stashed), but the marker remodel
	// was rejected as messy and unsafe: SetAside is a genuine card
	// zone shared with Archive (this file) and Gear/Crypt/Haven-style
	// effects in other files, so a non-card marker string stashed
	// there risks being taken into Hand by another effect's FIFO
	// take-from-set-aside and then panicking MustCard-based
	// consumers; there is also no per-copy expiry (a CleanupEffect
	// per in-play Charm cannot tell mode-1 copies from the mode-2
	// copy that owns the marker). It stays omitted rather than
	// approximated with shared/package state that would leak across
	// games or corrupt the zone.
	//
	// Wave-5 choice policy: PlayTreasureFull now asks
	// ChooseMode("charm", ..., "buy"). Mode strings: "buy" (the
	// default, +1 Buy and +$2 per copy — the pre-Wave-5 behaviour)
	// and "copy" (the next-gain copy mode above). The "copy" branch
	// is the documented-unimplemented stub picked out by that mode
	// selection point: choosing it pays no Coins/Buys today (see the
	// marker rationale above), so a strategy naming "copy" gets the
	// mode string back from ChooseMode but no copy effect yet. Any
	// other mode string falls through to the "buy" branch.
	RegisterCard(&Card{ID: "charm", Name: "Charm", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		if owner.ChooseMode("charm", opponent, kingdom, "buy") == "copy" {
			// Documented-unimplemented next-gain copy mode (see above).
			return
		}
		owner.Buys += quantity
		owner.Coins += 2 * quantity
	}})

	// City Quarter 0 Coin / 8 Debt, Action: +2 Actions. Reveal hand:
	// +1 Card per Action card revealed. Engine timing: PlayAction runs
	// before the played card leaves Hand, whilst Throne-Room-style plays
	// remove it first — subtract one for the played copy only when it is
	// not already counted as in play (empiresSelfInHand heuristic).
	RegisterCard(&Card{ID: "city_quarter", Name: "City Quarter", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		actions := empiresActionCountInHand(owner)
		if owner.Hand["city_quarter"] > 0 && countInPlay(owner, "city_quarter") == 0 {
			actions--
		}
		if actions < 0 {
			actions = 0
		}
		owner.Draw(actions)
	}})

	// Crown $5, Action/Treasure: choose one — +$2; or play an Action
	// from hand twice (Action phase); or play a Treasure from hand
	// twice (Buy phase). No Coin of its own. PlayAction follows the
	// Throne Room pattern (x2); the Treasure replay now uses
	// PlayTreasureFull (kingdom-aware), replaying one Treasure copy
	// twice through its Full hook when set (else legacy PlayTreasure,
	// else 2x its printed Coin): the copy is removed from hand and
	// put in play once to avoid a third normal play. Crown itself is
	// excluded as the Treasure target (documented simplification;
	// nested-Crown treasure lines omitted).
	//
	// Wave-5 choice policy: both phases ask
	// ChooseMode("crown", ..., "replay"). Mode strings: "replay"
	// (play the phase-appropriate hand card twice — Action in the
	// Action phase, Treasure in the Buy phase) and "coins" (+$2 per
	// Crown copy). Default "replay" is the current heuristic: Crown
	// always replayed when a target was available, and the replay
	// branch's legacy no-op when no target exists is preserved
	// verbatim (the +$2 branch was omitted entirely pre-Wave-5, so
	// defaulting to "coins" only when empty-handed would change
	// behaviour; a strategy may force "coins" in either state). Any
	// other mode string falls through to the replay branch. Caveat
	// (Wave-5 keying): ModePriority entries are keyed only by card
	// ID, so one entry governs every Crown played this turn across
	// both phases — a single copy is only ever played as one or the
	// other, but two copies in different phases share the entry.
	RegisterCard(&Card{ID: "crown", Name: "Crown", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeTreasure), Coin: 0, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.ChooseMode("crown", opponent, kingdom, "replay") == "coins" {
			owner.Coins += 2
			return
		}
		id := empiresBestActionInHand(owner, opponent, kingdom)
		if id == "" {
			return
		}
		owner.Hand[id]--
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		if MustCard(id).PlayAction != nil {
			MustCard(id).PlayAction(owner, opponent, kingdom)
			MustCard(id).PlayAction(owner, opponent, kingdom)
		}
	}, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		if owner.ChooseMode("crown", opponent, kingdom, "replay") == "coins" {
			owner.Coins += 2 * quantity
			return
		}
		for i := 0; i < quantity; i++ {
			id := empiresBestTreasureInHand(owner)
			if id == "" {
				continue
			}
			owner.Hand[id]--
			owner.CardsInPlay = append(owner.CardsInPlay, id)
			card := MustCard(id)
			if card.PlayTreasureFull != nil {
				card.PlayTreasureFull(owner, opponent, kingdom, 1)
				card.PlayTreasureFull(owner, opponent, kingdom, 1)
			} else if card.PlayTreasure != nil {
				card.PlayTreasure(owner, 1)
				card.PlayTreasure(owner, 1)
			} else {
				owner.Coins += 2 * card.Coin
			}
			if id == "silver" && owner.MerchantBonus > 0 {
				owner.Coins += owner.MerchantBonus
				owner.MerchantBonus = 0
			}
		}
	}})

	// Encampment $2, Action: +2 Cards, +2 Actions. You may reveal a Gold
	// or Plunder from hand; if you do not, set this aside and return it
	// to its pile at start of Clean-up. Approx: draw/actions exact;
	// set-aside-and-return omitted (no hook — it is discarded normally).
	RegisterCard(&Card{ID: "encampment", Name: "Encampment", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 2
	}})

	// Plunder $5, Treasure: +$2, +1VP per copy played. (Exact.)
	RegisterCard(&Card{ID: "plunder", Name: "Plunder", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 2, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 2 * quantity
		owner.VPTokens += quantity
	}})

	// Engineer 0/4Debt, Action: gain a card costing up to $4 Coin. You
	// may trash this; if you do, gain another up to $4. Approx: gain once
	// (chooseBuyUpToCost skips debt/potion cards); trash-self-for-a-second
	// -gain omitted — PlayAction runs while Engineer is still in Hand and
	// PlayActionFromHand then moves it to play, so trashing it here would
	// resurrect it at Clean-up.
	//
	// Wave-5 choice policy: NOT migrated. There is no second-gain
	// approx branch to wrap: wiring
	// MayDo("engineer", ..., true) around a newly fabricated second
	// gain would change the default (two gains instead of the legacy
	// one, with the Engineer still not trashed), and gating the
	// omitted branch on MayDo(..., false) would be a vacuous no-op
	// toggle. Until self-trash timing from PlayAction is safe, the
	// "may trash this" choice stays documented-unimplemented here.
	RegisterCard(&Card{ID: "engineer", Name: "Engineer", Cost: 0, DebtCost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Enchantress $3, Action/Attack/Duration: until your next turn, the
	// first Action each other player plays becomes +1 Card/+1 Action
	// instead; at start of your next turn +2 Cards (wiki verified).
	// DurationMat pattern: PlayAction appends "enchantress" to the
	// owner's DurationMat, so the played copy stays in play across
	// Cleanup (it still has the +2 replacement to do — wiki: a Duration
	// stays in play until the Cleanup of the last turn it does
	// something, here the owner's next turn, NOT for the rest of the
	// game). DurationEffect at the start of that next turn draws 2 and
	// removes its own mat entry; the retained in-play copy is then
	// discarded at that turn's Cleanup.
	// Omitted precisely: making each opponent's first Action a cantrip
	// needs a per-play hook inside the opponent's ActionPhase
	// (PlayActionFromHand has no such interception point, and this
	// owner's DurationMat is not consulted when the opponent plays), so
	// the Attack part does nothing beyond staying in play — note
	// AttackBlocked is not consulted either, since there is no attack
	// effect to block; a Moat reveal/protection is likewise unmodelled.
	RegisterCard(&Card{ID: "enchantress", Name: "Enchantress", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "enchantress")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		RemoveDurationEntry(owner, "enchantress")
	}})

	// Farmers' Market $3, Action (Gathering type omitted): +1 Buy. If
	// 4+VP are on its pile, take them and trash this; otherwise add
	// 1VP to the pile, then +$1 per VP on the pile (wiki verified;
	// FAQ cycle: the plays give $1, $2, $3, $4, and the NEXT play —
	// with 4VP on the pile — takes the 4VP for no Coins; the cycle
	// then restarts at $1). Wired via the shared pile counter
	// (Kingdom.PileCounter("farmers_market") is kingdom-global pile
	// state, correctly shared by both players): at 4+ counter, take
	// all of it (4 in normal play) into VPTokens and reset the
	// counter to 0; otherwise increment first and pay Coins equal to
	// the new counter (= old counter + 1). Trash-self is omitted for
	// the PlayAction-before-move timing documented at Engineer (the
	// played copy still lands in CardsInPlay and is discarded at
	// Cleanup rather than trashed). Nil/no-pile kingdom fallback:
	// AddPileCounter fails and the card pays a flat $1 (its first-play
	// value), matching the old PileCounter+1 reading of an empty pile.
	RegisterCard(&Card{ID: "farmers_market", Name: "Farmers' Market", Cost: 3, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Buys += 1
		if pile := kingdom.PileCounter("farmers_market"); pile >= 4 {
			owner.VPTokens += pile
			kingdom.AddPileCounter("farmers_market", -pile)
			return
		}
		if kingdom.AddPileCounter("farmers_market", 1) {
			owner.Coins += kingdom.PileCounter("farmers_market")
		} else {
			owner.Coins += 1
		}
	}})

	// Forum $5, Action: +3 Cards, +1 Action, discard 2. When you gain
	// this, +1 Buy (wiki verified; OnGainEffect). Wave-5: left as-is —
	// the discard count is fixed and the discard picks already go
	// through the strategy-shaped discardIfAble, so there is no
	// may/mode/amount point to migrate.
	RegisterCard(&Card{ID: "forum", Name: "Forum", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(3)
		owner.Actions += 1
		for i := 0; i < 2; i++ {
			_ = discardIfAble(owner, opponent, kingdom)
		}
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Gladiator $3, Action (not Attack, per wiki): +$2. Reveal a card
	// from your hand; player to your left may reveal a copy. If they do
	// not, +$1 and trash a Gladiator from the Supply (uncovering Fortune).
	// Approx: reveal heuristic picks a hand card the opponent lacks
	// (cheapest first); on failure the $1 is exact and one Gladiator is
	// removed from its supply pile to the trash — Fortune is a separate
	// pile in this engine, so uncovering is implicit (see file header).
	RegisterCard(&Card{ID: "gladiator", Name: "Gladiator", Cost: 3, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		revealed := empiresGladiatorReveal(owner, opponent)
		if revealed != "" && opponent.Hand[revealed] > 0 {
			return
		}
		owner.Coins += 1
		if kingdom != nil && kingdom.RemoveFromSupply("gladiator", 1) {
			kingdom.AddTrash("gladiator", 1)
		}
	}})

	// Fortune $8 Coin / 8 Debt, Treasure: +1 Buy. Double your Coins if
	// you haven't yet this turn (i.e. only the first Fortune played this
	// turn doubles; later ones give just +1 Buy). When gained, gain a
	// Gold per Gladiator in play (wiki verified). Wired as OnBuyEffect:
	// when boughtID=="fortune", gain a Gold per Gladiator in play
	// (countInPlay(owner, "gladiator")); gains made inside the hook do
	// not refire OnGainEffect (hookDepth guard — Gold has none anyway).
	// Approx: the printed trigger is gain, not buy, so a Fortune gained
	// without buying (rare: it costs 8 Debt, so most gain effects skip
	// it) does not award Golds today.
	RegisterCard(&Card{ID: "fortune", Name: "Fortune", Cost: 8, DebtCost: 8, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		owner.Buys += quantity
		if quantity > 0 && countInPlay(owner, "fortune") == 0 {
			owner.Coins *= 2
		}
	}, OnBuyEffect: func(owner, _ *Player, kingdom *Kingdom, boughtID string) {
		if boughtID != "fortune" || kingdom == nil {
			return
		}
		for i := 0; i < countInPlay(owner, "gladiator"); i++ {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Groundskeeper $5, Action: +1 Card, +1 Action. This turn, when you
	// gain a Victory card, +1VP (wiki verified; multiple copies played
	// this turn are cumulative). OnGainEffect implements the trigger
	// via the last-element pattern: the hook signature carries no
	// gained-card ID, but every Gain* path appends the just-gained card
	// to owner.GainedThisTurn before firing, so the LAST element of
	// GainedThisTurn is the card whose gain fired this hook — if it is
	// a Victory card, award +1VP per Groundskeeper in play
	// (empiresGroundskeeperGainCheck).
	// Limitations, precisely: (1) hooks are self-hooks — this hook
	// fires when Groundskeeper itself is gained (last element is then
	// Groundskeeper, not Victory, so it awards nothing), NOT whenever
	// any Victory card is gained; there is no observer hook. The check
	// is therefore also invoked from the OnGainEffects of the Empires
	// Victory cards this file controls (the Castles), so gaining a
	// Castle while a Groundskeeper is in play awards correctly, but
	// gaining a base-set Victory card (Estate/Duchy/Province/...,
	// registered in other files without this check) does not — that
	// part needs an observer hook or edits outside this file.
	// (2) hookDepth: gains made inside a hook (e.g. Sprawling Castle
	// gaining a Duchy inside its OnGainEffect) do not refire
	// OnGainEffect, so such nested Victory gains get no token.
	RegisterCard(&Card{ID: "groundskeeper", Name: "Groundskeeper", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
	}})

	// Legionary $5, Action/Attack: +$3. You may reveal a Gold from hand;
	// if you do, each other player discards down to 2 cards, then draws
	// a card. Heuristic always reveals Gold when held; the discard/draw
	// Attack part is skipped when AttackBlocked(opponent) (+$3 always).
	RegisterCard(&Card{ID: "legionary", Name: "Legionary", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 3
		if owner.Hand["gold"] > 0 && opponent != nil && !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 2)
			opponent.Draw(1)
		}
	}})

	// Overlord 0/8Debt, Action (Command type omitted): play a non-Command
	// Action card from the Supply costing up to $5, leaving it there.
	// Approx: invokes the chosen supply Action's PlayAction in place
	// (card stays in supply — no hand/in-play movement, so effects that
	// would move/trash the played card diverge). Choice heuristic:
	// owner's BuyPriority order, then alphabetical supply. Fallback if
	// no eligible supply Action: +1 Card, +1 Action (documented).
	RegisterCard(&Card{ID: "overlord", Name: "Overlord", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeAction, CardTypeCommand), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		id := empiresBestSupplyAction(owner, kingdom)
		if id == "" || MustCard(id).PlayAction == nil {
			owner.Draw(1)
			owner.Actions += 1
			return
		}
		MustCard(id).PlayAction(owner, opponent, kingdom)
	}})

	// Patrician $2, Action: +1 Card, +1 Action. Reveal top card; if it
	// costs $5 Coin or more, put it into your hand (otherwise it stays on
	// top of your deck — restored here). (Exact.)
	RegisterCard(&Card{ID: "patrician", Name: "Patrician", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if MustCard(id).Cost >= 5 {
			owner.Hand[id]++
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})

	// Emporium $5, Action: +1 Card, +1 Action, +$1. When you gain this,
	// if you have 5+ Action cards in play, +2VP (wiki verified;
	// OnGainEffect, counting Action copies in play).
	RegisterCard(&Card{ID: "emporium", Name: "Emporium", Cost: 5, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		actions := 0
		for _, id := range owner.CardsInPlay {
			if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				actions++
			}
		}
		if actions >= 5 {
			owner.VPTokens += 2
		}
	}})

	// Royal Blacksmith 0/8Debt, Action: +5 Cards. Reveal your hand;
	// discard the Coppers (including any just drawn). (Exact.)
	RegisterCard(&Card{ID: "royal_blacksmith", Name: "Royal Blacksmith", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(5)
		for owner.Hand["copper"] > 0 {
			if !owner.DiscardCardFromHand("copper", 1) {
				break
			}
		}
	}})

	// Sacrifice $4, Action: trash a card from hand. If Action +2 Cards
	// and +2 Actions; if Treasure +$2; if Victory +2VP (all applicable
	// bonuses for multi-type cards). (Exact.) Wave-5: left as-is —
	// the bonuses are forced by the trashed card's types and the
	// trash pick already follows the owner's trash priorities.
	RegisterCard(&Card{ID: "sacrifice", Name: "Sacrifice", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := empiresTrashChosenCard(owner, opponent, kingdom)
		if trash == "" {
			return
		}
		card := MustCard(trash)
		if card.HasType(CardTypeAction) {
			owner.Draw(2)
			owner.Actions += 2
		}
		if card.HasType(CardTypeTreasure) {
			owner.Coins += 2
		}
		if card.HasType(CardTypeVictory) {
			owner.VPTokens += 2
		}
	}})

	// Settlers $2, Action: +1 Card, +1 Action. You may reveal a Copper
	// from your discard pile and put it into your hand. (Exact heuristic:
	// take it whenever available.)
	RegisterCard(&Card{ID: "settlers", Name: "Settlers", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		empiresMoveDiscardToHand(owner, "copper")
	}})

	// Bustling Village $5, Action: +1 Card, +3 Actions. You may reveal a
	// Settlers from your discard pile and put it into your hand. (Exact.)
	RegisterCard(&Card{ID: "bustling_village", Name: "Bustling Village", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 3
		empiresMoveDiscardToHand(owner, "settlers")
	}})

	// Temple $4, Action (Gathering type omitted): +1VP. Trash 1-3
	// differently named cards from hand. Add 1VP to the Temple pile.
	// When you gain this, take the VP from the Temple pile (wiki
	// verified; FAQ: the pile gets exactly 1VP per Temple PLAY,
	// regardless of whether 1, 2, or 3 cards were trashed, and
	// gaining a Temple by any means takes the whole accumulated
	// pile). Wired via PileCounter("temple"): PlayAction trashes up
	// to 3 distinct names (empiresTempleTrash; TrashCardFromHand
	// fires Rocks/Crumbling OnTrashEffects itself) and adds exactly
	// 1 to the pile counter — NOT 1 per trashed card (contrast the
	// Sacrifice-style reading). OnGainEffect takes the whole counter
	// into VPTokens and resets it to 0 (per gained copy; a pile
	// emptied by the first copy pays 0 to later copies).
	// Wave-5: the trash count is ChooseAmount("temple", ...) inside
	// empiresTempleTrash (legal cap min(3, distinct names in hand),
	// default that same current-heuristic count); see there.
	RegisterCard(&Card{ID: "temple", Name: "Temple", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.VPTokens += 1
		empiresTempleTrash(owner, opponent, kingdom)
		kingdom.AddPileCounter("temple", 1)
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if pile := kingdom.PileCounter("temple"); pile > 0 {
			owner.VPTokens += pile
			kingdom.AddPileCounter("temple", -pile)
		}
	}})

	// Villa $4, Action: +2 Actions, +1 Buy, +$1. When you gain this,
	// put it into your hand, +1 Action, and if it's your Buy phase
	// return to your Action phase (wiki verified). OnGainEffect
	// implements put-into-hand (moving the just-gained copy from
	// discard — or the deck top area if gained there — into hand;
	// already-in-hand gains need no move) and +1 Action. Kept omitted
	// precisely: the Buy-to-Action phase return — Turn() runs
	// ActionPhase -> PlayTreasures -> PurchasePhase in fixed order and
	// no hook can re-enter the Action phase, so buying a Villa does
	// not let the engine play more Actions this turn.
	RegisterCard(&Card{ID: "villa", Name: "Villa", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		owner.Buys += 1
		owner.Coins += 1
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
		empiresMoveZoneToHand(owner, "villa")
	}})

	// Wild Hunt $5, Action (Gathering type omitted): choose one — +3
	// Cards and add 1VP to the Wild Hunt pile; or gain an Estate, and
	// if you do, take the VP from the pile (wiki verified; if the
	// Estate pile is empty the second mode yields no tokens).
	// Wired via PileCounter("wild_hunt").
	//
	// Wave-5 choice policy: ChooseMode("wild_hunt", ..., defaultMode)
	// with modes "draw" (+3 Cards, +1VP to the pile) and "estate"
	// (gain an Estate; if you do, take the whole pile VP into
	// VPTokens and reset the counter to 0). The default is the
	// previous bot heuristic: "estate" once the pile holds 3+VP and
	// the Estate pile is non-empty, otherwise "draw" — so with no
	// ModePriority entry the behaviour is unchanged, including the
	// nil-kingdom fallback to "draw" and never picking "estate"
	// against an empty Estate pile. A strategy forcing "estate"
	// against an empty pile (or nil kingdom) simply gains nothing
	// and takes no tokens, per the printed text. Any other mode
	// string falls through to the draw branch.
	RegisterCard(&Card{ID: "wild_hunt", Name: "Wild Hunt", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		defaultMode := "draw"
		if kingdom != nil && kingdom.PileCounter("wild_hunt") >= 3 &&
			kingdom.PileAvailable("estate") {
			defaultMode = "estate"
		}
		if owner.ChooseMode("wild_hunt", opponent, kingdom, defaultMode) == "estate" {
			if kingdom != nil && owner.Gain(kingdom, "estate", 1) {
				if pile := kingdom.PileCounter("wild_hunt"); pile > 0 {
					owner.VPTokens += pile
					kingdom.AddPileCounter("wild_hunt", -pile)
				}
			}
			return
		}
		owner.Draw(3)
		kingdom.AddPileCounter("wild_hunt", 1)
	}})

	// ---- Castles (Castle type omitted; see empiresCastleIDs) ----

	// Humble Castle $3, Treasure/Victory: +$1 per copy. Worth 1VP per
	// Castle you have (counting itself). No printed on-gain; the
	// OnGainEffect exists only to run the Groundskeeper check (see
	// Groundskeeper) when this Victory card is gained.
	RegisterCard(&Card{ID: "humble_castle", Name: "Humble Castle", Cost: 3, Types: cardTypes(CardTypeTreasure, CardTypeVictory, CardTypeCastle), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += quantity
	}, Points: func(owner *Player) int { return empiresCastleCount(owner) }, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
	}})

	// Crumbling Castle $4, Victory: 1VP. When you gain or trash this,
	// +1VP and gain a Silver (wiki verified: no destination is printed
	// for the Silver, so it is a normal gain to discard — NOT to hand;
	// the former helper's discard gain was correct, its local-only
	// firing was not). Real OnGainEffect + OnTrashEffect now (the
	// nested Silver gain inside a hook does not refire hooks —
	// hookDepth guard; Silver has no OnGainEffect anyway). The
	// OnGainEffect also runs the Groundskeeper check (see there).
	RegisterCard(&Card{ID: "crumbling_castle", Name: "Crumbling Castle", Cost: 4, Types: cardTypes(CardTypeVictory, CardTypeCastle), Points: func(*Player) int { return 1 }, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
		owner.VPTokens++
		_ = owner.Gain(kingdom, "silver", 1)
	}, OnTrashEffect: func(owner, _ *Player, kingdom *Kingdom) {
		owner.VPTokens++
		_ = owner.Gain(kingdom, "silver", 1)
	}})

	// Small Castle $5, Action/Victory: trash this or a Castle from hand;
	// if you do, gain a Castle. 2VP. Approx: trashes another Castle from
	// hand (including itself would resurrect via PlayActionFromHand —
	// self-trash omitted), then gains the cheapest Castle still in a
	// supply pile (paper: only the top Castle card can be gained).
	// (No printed on-gain; OnGainEffect below is only the Groundskeeper
	// check, as for Humble Castle.)
	RegisterCard(&Card{ID: "small_castle", Name: "Small Castle", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeVictory, CardTypeCastle), Points: func(*Player) int { return 2 }, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
	}, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		trash := empiresCastleInHand(owner, "small_castle")
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		// TrashCardFromHand fired the trashed card's OnTrashEffect
		// (e.g. Crumbling Castle) itself; no local helper needed.
		if gain := empiresCheapestCastle(kingdom); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Haunted Castle $6, Victory: 2VP. When you gain this during your
	// turn, gain a Gold, and each other player with 5 or more cards in
	// hand puts 2 of them onto their deck (wiki verified; not an
	// Attack, so no AttackBlocked check). OnGainEffect: gain the Gold,
	// and the opponent (when the gain context carries one — buys in
	// PurchasePhase do; standalone Gain calls pass nil, so the
	// put-on-deck part then cannot apply) puts 2 weakest cards from
	// hand onto their deck (choice heuristic). Also runs the
	// Groundskeeper check. Approx: the "during your turn" qualifier
	// cannot be enforced — hooks carry no turn-owner flag — so a
	// Haunted Castle gained on an opponent's turn also fires here.
	RegisterCard(&Card{ID: "haunted_castle", Name: "Haunted Castle", Cost: 6, Types: cardTypes(CardTypeVictory, CardTypeCastle), Points: func(*Player) int { return 2 }, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
		_ = owner.Gain(kingdom, "gold", 1)
		empiresOpponentPutsOnDeck(owner, opponent, kingdom)
	}})

	// Opulent Castle $7, Action/Victory (not Treasure, per wiki): discard
	// any number of Victory cards revealed; +$2 per card discarded. 3VP.
	// Approx: discard all Victory cards in hand except Opulent itself
	// (discarding the played copy from hand would resurrect it).
	// (No printed on-gain; OnGainEffect below is only the Groundskeeper
	// check, as for Humble Castle.)
	RegisterCard(&Card{ID: "opulent_castle", Name: "Opulent Castle", Cost: 7, Types: cardTypes(CardTypeAction, CardTypeVictory, CardTypeCastle), HasCoinInText: true, Points: func(*Player) int { return 3 }, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
	}, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		ids := make([]string, 0, len(owner.Hand))
		for id, n := range owner.Hand {
			if n > 0 && id != "opulent_castle" && MustCard(id).HasType(CardTypeVictory) {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			for owner.Hand[id] > 0 {
				if owner.DiscardCardFromHand(id, 1) {
					owner.Coins += 2
				} else {
					break
				}
			}
		}
	}})

	// Sprawling Castle $8, Victory: 4VP. When you gain this, gain a
	// Duchy or 3 Estates (wiki verified; either option may be picked
	// regardless of pile counts, gains are as much as possible).
	// OnGainEffect choice heuristic: Duchy if its pile is non-empty,
	// otherwise up to 3 Estates (per-copy gains). Also runs the
	// Groundskeeper check for the Castle itself; nested Duchy/Estate
	// gains inside this hook do not refire OnGainEffect (hookDepth).
	RegisterCard(&Card{ID: "sprawling_castle", Name: "Sprawling Castle", Cost: 8, Types: cardTypes(CardTypeVictory, CardTypeCastle), Points: func(*Player) int { return 4 }, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
		if kingdom != nil && kingdom.PileAvailable("duchy") {
			_ = owner.Gain(kingdom, "duchy", 1)
			return
		}
		for i := 0; i < 3; i++ {
			_ = owner.Gain(kingdom, "estate", 1)
		}
	}})

	// Grand Castle $9, Victory: 5VP. When you gain this, reveal your
	// hand; +1VP per Victory card in hand and/or in play (wiki
	// verified; the just-gained Grand in discard is not counted — its
	// 5VP is the printed Points — but a Grand gained to hand would be,
	// as printed reveal resolves after the gain). OnGainEffect also
	// runs the Groundskeeper check.
	RegisterCard(&Card{ID: "grand_castle", Name: "Grand Castle", Cost: 9, Types: cardTypes(CardTypeVictory, CardTypeCastle), Points: func(*Player) int { return 5 }, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
		owner.VPTokens += empiresVictoryHandAndPlay(owner)
	}})

	// King's Castle $10, Victory: worth 2VP per Castle you have
	// (counting itself). No printed on-gain; OnGainEffect is only the
	// Groundskeeper check (see Humble Castle).
	RegisterCard(&Card{ID: "kings_castle", Name: "King's Castle", Cost: 10, Types: cardTypes(CardTypeVictory, CardTypeCastle), Points: func(owner *Player) int {
		return 2 * empiresCastleCount(owner)
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		empiresGroundskeeperGainCheck(owner)
	}})

	registerEmpiresLandscapes()
}

// empiresCastleIDs lists every Castle card (the Castle type itself is not
// in types.go; Castle-counting cards Humble/King's use this list, ordered
// by Coin cost as in the paper pile).
var empiresCastleIDs = []string{
	"humble_castle",    // $3
	"crumbling_castle", // $4
	"small_castle",     // $5
	"haunted_castle",   // $6
	"opulent_castle",   // $7
	"sprawling_castle", // $8
	"grand_castle",     // $9
	"kings_castle",     // $10
}

func empiresCastleCount(p *Player) int {
	total := 0
	for _, id := range empiresCastleIDs {
		total += p.Cards[id]
	}
	return total
}

// empiresCastleInHand returns a Castle in hand (excluding excludeID),
// preferring the most expensive one so Small Castle trades up the pile.
func empiresCastleInHand(p *Player, excludeID string) string {
	best := ""
	bestCost := -1
	for _, id := range empiresCastleIDs {
		if id == excludeID || p.Hand[id] <= 0 {
			continue
		}
		if cost := MustCard(id).Cost; cost > bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

// empiresCheapestCastle returns the cheapest Castle card (by Coin cost,
// then pile order) with a non-empty supply pile, or "".
func empiresCheapestCastle(kingdom *Kingdom) string {
	if kingdom == nil {
		return ""
	}
	for _, id := range empiresCastleIDs {
		if kingdom.PileAvailable(id) {
			return id
		}
	}
	return ""
}

// empiresCostsMore reports whether card a costs more than card b under
// Dominion's component-wise comparison: every component (Coin, Debt,
// Potion) of a must be >= b's and at least one strictly greater.
func empiresCostsMore(a, b *Card) bool {
	if a.Cost < b.Cost || a.DebtCost < b.DebtCost || a.PotionCost < b.PotionCost {
		return false
	}
	return a.Cost > b.Cost || a.DebtCost > b.DebtCost || a.PotionCost > b.PotionCost
}

func empiresActionCountInHand(p *Player) int {
	total := 0
	for id, n := range p.Hand {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			total += n
		}
	}
	return total
}

// empiresGroundskeeperGainCheck awards the Groundskeeper VP token for
// a just-gained Victory card: +1VP per Groundskeeper in play, if the
// LAST element of owner.GainedThisTurn (the card whose gain fired the
// current OnGainEffect — see the Groundskeeper registration for the
// last-element pattern, its self-hook limitation, and the hookDepth
// limitation for gains inside hooks) is a Victory card. No-op when
// nothing has been gained this turn or no Groundskeeper is in play.
func empiresGroundskeeperGainCheck(owner *Player) {
	if owner == nil || len(owner.GainedThisTurn) == 0 {
		return
	}
	keepers := countInPlay(owner, "groundskeeper")
	if keepers == 0 {
		return
	}
	last := owner.GainedThisTurn[len(owner.GainedThisTurn)-1]
	if IsCard(last) && MustCard(last).HasType(CardTypeVictory) {
		owner.VPTokens += keepers
	}
}

// empiresVictoryHandAndPlay counts Victory copies in hand plus in play
// (Grand Castle's reveal count).
func empiresVictoryHandAndPlay(owner *Player) int {
	total := 0
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeVictory) {
			total += n
		}
	}
	for _, id := range owner.CardsInPlay {
		if IsCard(id) && MustCard(id).HasType(CardTypeVictory) {
			total++
		}
	}
	return total
}

// empiresOpponentPutsOnDeck applies Haunted Castle's opponent part: if
// opponent has 5+ cards in hand, they put 2 onto their deck, choosing
// their weakest cards (mandatory-discard heuristic). A nil opponent
// (gain context carries none) skips this part.
func empiresOpponentPutsOnDeck(owner, opponent *Player, kingdom *Kingdom) {
	if opponent == nil || totalInHand(opponent) < 5 {
		return
	}
	for i := 0; i < 2 && totalInHand(opponent) > 0; i++ {
		id := chooseDiscardCard(opponent, owner, kingdom, false)
		if id == "" || opponent.Hand[id] <= 0 {
			return
		}
		opponent.Hand[id]--
		opponent.Deck = append([]string{id}, opponent.Deck...)
	}
}

// empiresArchiveDuration resolves one Archive DurationEffect firing
// (see the Archive registration for the full model and ambiguity):
// move the oldest set-aside card into hand, then drop this mat entry
// once fewer cards remain set aside than "archive" entries are on
// the mat (each live entry still needs a future card). A nil player
// is a no-op. Non-card entries cannot occur through Archive itself
// (every entry it appends came from the deck), and the first entry
// is taken verbatim per the documented FIFO model.
func empiresArchiveDuration(p *Player) {
	if p == nil {
		return
	}
	if len(p.SetAside) > 0 {
		id := p.SetAside[0]
		p.TakeFromSetAside(id)
	}
	entries := 0
	for _, entry := range p.DurationMat {
		if entry == "archive" {
			entries++
		}
	}
	if len(p.SetAside) < entries {
		RemoveDurationEntry(p, "archive")
	}
}

// empiresMoveZoneToHand moves one copy of cardID into p's hand from
// p's discard pile (most recent copy) or, failing that, from p's deck
// (topmost copy). Ownership (Cards) is unchanged. Used by Villa's
// on-gain put-into-hand. Reports whether a copy was moved.
func empiresMoveZoneToHand(p *Player, cardID string) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == cardID {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			p.Hand[cardID]++
			return true
		}
	}
	for i, id := range p.Deck {
		if id == cardID {
			p.Deck = append(p.Deck[:i], p.Deck[i+1:]...)
			p.Hand[cardID]++
			return true
		}
	}
	return false
}

// empiresTrashChosenCard picks a card to trash via the owner's trash
// priorities (falling back to the cheapest distinct hand card when no
// priorities are set), trashes it via TrashCardFromHand — which fires
// the trashed card's OnTrashEffect (Rocks, Crumbling Castle) itself —
// and returns its ID (or "" if there was nothing to trash).
func empiresTrashChosenCard(owner, opponent *Player, kingdom *Kingdom) string {
	trash := ""
	if owner.Priorities != nil {
		trash = owner.chooseTrashFromHand(opponent, kingdom, true)
	}
	if trash == "" {
		trash = empiresDistinctHandCard(owner, map[string]bool{})
	}
	if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
		return ""
	}
	return trash
}

// empiresTempleTrash trashes up to 3 differently named cards from hand,
// returning how many were trashed. Picks follow the owner's trash
// priorities, skipping names already trashed by this Temple.
//
// Wave-5 choice policy: the trash count is
// ChooseAmount("temple", ..., max, defaultAmount) where max is the
// legal cap min(3, distinct names in hand) and the default is that
// same current-heuristic count — i.e. the pre-Wave-5 loop always
// trashed as many distinct cards as it could, up to 3 — computed
// BEFORE any card is trashed, so with no AmountPriority entry the
// loop bound (and hence the behaviour) is identical to before. An
// AmountPriority entry overrides the count (0 trashes nothing); the
// picks themselves still follow the owner's trash priorities as
// they did. The count can never exceed 3 because the cap is
// min(3, distinctAvailable), matching the printed "trash 1-3
// differently named cards".
func empiresTempleTrash(owner, opponent *Player, kingdom *Kingdom) int {
	distinctAvailable := 0
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) {
			distinctAvailable++
		}
	}
	maxAmount := distinctAvailable
	if maxAmount > 3 {
		maxAmount = 3
	}
	amount := owner.ChooseAmount("temple", opponent, kingdom, maxAmount, maxAmount)
	seen := map[string]bool{}
	trashed := 0
	for trashed < amount {
		id := owner.chooseTrashFromHand(opponent, kingdom, true)
		if id == "" || seen[id] {
			id = empiresDistinctHandCard(owner, seen)
		}
		if id == "" || !owner.TrashCardFromHand(kingdom, id, 1) {
			break
		}
		seen[id] = true
		trashed++
		// TrashCardFromHand fired the trashed card's OnTrashEffect.
	}
	return trashed
}

// empiresDistinctHandCard returns a deterministic in-hand card not in
// seen (lowest Coin cost, then ID), or "".
func empiresDistinctHandCard(p *Player, seen map[string]bool) string {
	ids := make([]string, 0, len(p.Hand))
	for id, n := range p.Hand {
		if n > 0 && !seen[id] && IsCard(id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
		if ci != cj {
			return ci < cj
		}
		return ids[i] < ids[j]
	})
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// empiresMoveDiscardToHand moves one copy of cardID from the discard pile
// (most recently discarded) into hand. Ownership (Cards) is unchanged.
func empiresMoveDiscardToHand(p *Player, cardID string) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == cardID {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			p.Hand[cardID]++
			return true
		}
	}
	return false
}

// empiresGladiatorReveal picks the card to reveal for Gladiator: the
// cheapest hand card the opponent does not hold (falling back to the
// cheapest hand card overall), names compared deterministically.
func empiresGladiatorReveal(owner, opponent *Player) string {
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		ci, cj := MustCard(ids[i]).Cost, MustCard(ids[j]).Cost
		if ci != cj {
			return ci < cj
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		if opponent.Hand[id] <= 0 {
			return id
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// empiresBestActionInHand returns an Action in hand by the owner's
// ActionPlayPriority (respecting conditions), else deterministically
// (lowest ID) any Action in hand, else "".
func empiresBestActionInHand(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
				return priority.CardID
			}
		}
	}
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// empiresBestTreasureInHand returns a Treasure in hand (excluding Crown)
// by the owner's TreasurePlayPriority, else the highest-Coin Treasure
// (ties by ID), else "".
func empiresBestTreasureInHand(owner *Player) string {
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.TreasurePlayPriority {
			if priority.CardID == "crown" {
				continue
			}
			if owner.Hand[priority.CardID] > 0 && MustCard(priority.CardID).HasType(CardTypeTreasure) {
				return priority.CardID
			}
		}
	}
	best := ""
	bestCoin := -1
	for id, n := range owner.Hand {
		if n <= 0 || id == "crown" || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeTreasure) && (card.Coin > bestCoin || (card.Coin == bestCoin && id < best)) {
			best, bestCoin = id, card.Coin
		}
	}
	return best
}

// empiresBestSupplyAction picks an eligible Overlord target: a non-Command
// Action in a non-empty supply pile costing up to $5 Coin, with no Debt or
// Potion cost (debt/potion cards are not "up to $5 Coin"). Preference:
// owner's BuyPriority order, then alphabetical supply order.
func empiresBestSupplyAction(owner *Player, kingdom *Kingdom) string {
	if kingdom == nil {
		return ""
	}
	eligible := func(id string) bool {
		if id == "overlord" {
			return false
		}
		if !kingdom.PileAvailable(id) || !IsCard(id) {
			return false
		}
		card := MustCard(id)
		return card.HasType(CardTypeAction) && card.Cost <= 5 && card.DebtCost == 0 && card.PotionCost == 0
	}
	if owner != nil && owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			if eligible(priority.CardID) {
				return priority.CardID
			}
		}
	}
	for _, id := range kingdom.candidateSupplyIDs() {
		if eligible(id) {
			return id
		}
	}
	return ""
}

// ---- Empires landscapes: Events and Landmarks ----
//
// Costs and texts below were verified against the individual wiki
// pages (Advance, Annex, Banquet, Conquest, Delve, Dominate, Donate,
// Ritual, Salt the Earth, Tax, Triumph, Wedding, Windfall; Aqueduct,
// Arena, Bandit Fort, Basilica, Baths, Battlefield, Colonnade, Defiled
// Shrine, Fountain, Keep, Labyrinth, Mountain Pass, Museum, Obelisk,
// Orchard, Palace, Tomb, Tower, Triumphal Arch, Wall, Wolf Den).
// Landscape cards get no supply piles (auto-supply skips Event/Landmark
// types) and enter a game only via Kingdom.AddLandscape.
func registerEmpiresLandscapes() {
	// Wave-5 choice-policy inventory for the Empires Events (spot
	// migrations here; the rest stay on their documented heuristics):
	//   - Advance (below): migrated — ChooseMode "trash"/"pass".
	//   - Annex (below): migrated — ChooseAmount keep-count.
	//   - Banquet: choosing WHICH non-Victory card up to $5 to gain is
	//     a named gain-priority pick; Wave 5 has no API for it (do
	//     not force it into ChooseMode), so the most-expensive
	//     heuristic stays.
	//   - Donate: the trash set is a type predicate (every Curse/
	//     Victory/Copper), so "how many" and "which" are one combined
	//     decision with no clean amount encoding; deferred to the
	//     DurationEffect heuristic stays.
	//   - Ritual: which card to trash already follows the owner's
	//     trash priorities (strategy-shaped pick); no may/mode/amount.
	//   - Salt the Earth / Tax: choosing WHICH supply pile (trash a
	//     Victory / add 2 Debt) is a named pile pick with no Wave-5
	//     API; the most-expensive-pile heuristics stay.
	//   - Conquest, Delve, Dominate, Triumph, Wedding, Windfall: no
	//     player choice (fixed gains/VP); nothing to migrate.

	// Advance, Event $0 (wiki): You may trash an Action card from your
	// hand. If you do, gain an Action card costing up to $6. Heuristic:
	// trash the weakest Action in hand (trash priorities, else lowest
	// cost), then gain the most expensive eligible Action up to $6.
	//
	// Wave-5 choice policy: ChooseMode("advance", ..., defaultMode)
	// with modes "trash" (trash that Action and gain up to $6) and
	// "pass" (decline the may — no trash, no gain). The default is
	// the previous heuristic ("trash" whenever an Action is in hand
	// to trash, else "pass"), computed from the same pick before any
	// mutation, so with no ModePriority entry the Event behaves
	// exactly as before (including trashing even when no eligible
	// $6 gain is in supply). Any other mode string falls through to
	// the trash branch, which still no-ops when no Action is held.
	RegisterCard(&Card{ID: "advance", Name: "Advance", Cost: 0, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		trash := empiresActionToTrash(owner, opponent, kingdom)
		defaultMode := "pass"
		if trash != "" {
			defaultMode = "trash"
		}
		if owner.ChooseMode("advance", opponent, kingdom, defaultMode) == "pass" {
			return
		}
		if trash != "" && owner.TrashCardFromHand(kingdom, trash, 1) {
			// MAJOR-family sweep (docs/common-mechanics.md §3/§5): the deleted
			// empiresGainUpTo had NO BuyPriority phase (highest-cost fallback
			// only), so preserve exactly via a nil-owner choose + Gain
			// (GainUpToCost with the real owner would gain the BuyPriority
			// pick instead). Canonical eligibility is otherwise identical
			// (cost cap, debt/potion skip, alphabetical ties).
			if gain := ChooseGainUpToCost(nil, opponent, kingdom, 6, GainOptions{Accept: func(c *Card) bool { return c.HasType(CardTypeAction) }}); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})

	// Annex, Event 8 Debt (0 Coin): Shuffle all but up to 5 cards from
	// your discard pile into your deck. Gain a Duchy. The landscape buy
	// path charges only Coin costs, so EventEffect adds the 8 Debt the
	// buyer takes. Heuristic: keep the 5 most valuable discard cards;
	// moved cards are appended to the deck (no shuffle modelled).
	//
	// Wave-5 choice policy: the keep-count is
	// ChooseAmount("annex", ..., max, default) with max =
	// min(5, len(discard)) (you may keep up to 5) and the default
	// that same current-heuristic count (keep 5 most valuable), so
	// with no AmountPriority entry the discard/deck outcome is
	// identical to before. An AmountPriority entry keeps fewer of
	// the most valuable discard cards and shuffles the rest.
	RegisterCard(&Card{ID: "annex", Name: "Annex", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		owner.Debt += 8
		keepMax := len(owner.Discard)
		if keepMax > 5 {
			keepMax = 5
		}
		keep := owner.ChooseAmount("annex", opponent, kingdom, keepMax, keepMax)
		if len(owner.Discard) > keep {
			sorted := append([]string(nil), owner.Discard...)
			sort.Slice(sorted, func(i, j int) bool {
				ci, cj := 0, 0
				if IsCard(sorted[i]) {
					ci = MustCard(sorted[i]).Cost
				}
				if IsCard(sorted[j]) {
					cj = MustCard(sorted[j]).Cost
				}
				if ci != cj {
					return ci > cj
				}
				return sorted[i] < sorted[j]
			})
			owner.Deck = append(owner.Deck, sorted[keep:]...)
			owner.Discard = sorted[:keep]
		}
		_ = owner.Gain(kingdom, "duchy", 1)
	}})

	// Banquet, Event $3: Gain 2 Coppers and a non-Victory card costing
	// up to $5 (most expensive eligible, per-copy gains).
	RegisterCard(&Card{ID: "banquet", Name: "Banquet", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for i := 0; i < 2; i++ {
			_ = owner.Gain(kingdom, "copper", 1)
		}
		// Same nil-owner choose + Gain preservation as Advance (see there):
		// no BuyPriority phase, highest-cost non-Victory costing up to $5.
		// (Opponent is unused: with a nil owner the priority phase that
		// would consult it is skipped entirely.)
		if gain := ChooseGainUpToCost(nil, nil, kingdom, 5, GainOptions{Accept: func(c *Card) bool { return !c.HasType(CardTypeVictory) }}); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Conquest, Event $6: Gain 2 Silvers. +1VP per Silver you've gained
	// this turn (counted after the two Silvers are gained, so they are
	// included, per the printed order).
	RegisterCard(&Card{ID: "conquest", Name: "Conquest", Cost: 6, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for i := 0; i < 2; i++ {
			_ = owner.Gain(kingdom, "silver", 1)
		}
		for _, id := range owner.GainedThisTurn {
			if id == "silver" {
				owner.VPTokens++
			}
		}
	}})

	// Delve, Event $2: +1 Buy. Gain a Silver.
	RegisterCard(&Card{ID: "delve", Name: "Delve", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		owner.Buys++
		_ = owner.Gain(kingdom, "silver", 1)
	}})

	// Dominate, Event $14: Gain a Province. If you do, +9VP.
	RegisterCard(&Card{ID: "dominate", Name: "Dominate", Cost: 14, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil && owner.Gain(kingdom, "province", 1) {
			owner.VPTokens += 9
		}
	}})

	// Donate, Event 8 Debt (0 Coin): At the start of your next turn,
	// first, put your deck and discard pile into your hand, trash any
	// number of cards from it, then shuffle the rest into your deck
	// and draw 5 cards. Deferred via DurationMat: EventEffect appends
	// "donate" (the Debt is added now — see Annex), and the card's
	// DurationEffect resolves it at the start of the owner's next
	// Turn and removes the entry. Trash choice heuristic (bot):
	// trash every Curse, Victory and Copper copy, keep the rest.
	RegisterCard(&Card{ID: "donate", Name: "Donate", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		owner.Debt += 8
		owner.DurationMat = append(owner.DurationMat, "donate")
	}, DurationEffect: func(owner, _ *Player, kingdom *Kingdom) {
		empiresDonateResolve(owner, kingdom)
	}})

	// Ritual, Event $4: Gain a Curse. If you do, trash a card from your
	// hand. +1VP per $1 it cost (Coin cost of the trashed card).
	RegisterCard(&Card{ID: "ritual", Name: "Ritual", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil || !owner.Gain(kingdom, "curse", 1) {
			return
		}
		if trash := empiresTrashChosenCard(owner, opponent, kingdom); trash != "" {
			owner.VPTokens += MustCard(trash).Cost
		}
	}})

	// Salt the Earth, Event $4: +1VP. Trash a Victory card from the
	// Supply. Heuristic pile choice: the most expensive Victory pile
	// with copies left (ties by ID); the copy goes to the trash, so
	// emptying the Province pile ends the game via supply rules.
	RegisterCard(&Card{ID: "salt_the_earth", Name: "Salt the Earth", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		owner.VPTokens++
		if kingdom == nil {
			return
		}
		best, bestCost := "", -1
		for _, id := range kingdom.candidateSupplyIDs() {
			if !kingdom.PileAvailable(id) || !IsCard(id) {
				continue
			}
			if card := MustCard(id); card.HasType(CardTypeVictory) && (card.Cost > bestCost || (card.Cost == bestCost && id < best)) {
				best, bestCost = id, card.Cost
			}
		}
		if best != "" && kingdom.RemoveFromSupply(best, 1) {
			kingdom.AddTrash(best, 1)
		}
	}})

	// Tax, Event $2 (wiki verified): Add 2 Debt to a Supply pile.
	// Setup: add 1 Debt to each Supply pile; when a player gains a
	// card in their Buy phase, they take the Debt from its pile.
	// Wired best-effort via SupplyPile.Counter + WatchGainEffect
	// (shared landscape: fires once per gain with owner == other ==
	// actor, so the actor takes the Debt): EventEffect seeds the
	// setup Debt lazily (see empiresTaxSeed), adds 2 to a chosen pile
	// (heuristic: the most expensive non-empty pile, ties by ID), and
	// WatchGainEffect makes the gainer take that pile's whole counter
	// as Debt (counter reset to 0). Deviations, precisely: (1) the
	// printed trigger is a gain in the gainer's Buy phase, but
	// WatchGain carries no phase/turn-owner information, so gains in
	// the Action phase, on the opponent's turn, and other non-Buy
	// gains also take the Debt (setup gains are excluded only by the
	// TurnNumber==0 guard in the watcher — Initialize's starting
	// Copper gains happen before any Turn); (2) there is no setup
	// hook, so the 1-per-pile seeding is lazy (first Tax-relevant
	// gain or Tax purchase) with a heuristic once-guard — see
	// empiresTaxSeed; (3) the single Counter field per pile cannot
	// represent both Tax Debt tokens and a Gathering card's pile VP
	// on the same pile, so Tax ignores the Farmers' Market/Temple/
	// Wild Hunt piles entirely (no seed, no take, never chosen) and
	// those piles' VP mechanics stay exact; gains made inside a hook
	// (hookDepth) also bypass the watcher, as do direct addToDiscard
	// gains.
	RegisterCard(&Card{ID: "tax", Name: "Tax", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		empiresTaxSeed(kingdom)
		if pileID := empiresTaxChosenPile(kingdom); pileID != "" {
			kingdom.AddPileCounter(pileID, 2)
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		actor := other
		if actor == nil {
			actor = owner
		}
		if actor == nil || kingdom == nil {
			return
		}
		empiresTaxSeed(kingdom)
		if actor.TurnNumber <= 0 {
			return // setup gains (Initialize) seed but never take
		}
		if empiresTaxIgnoresPile(gainedID) {
			return
		}
		if debt := kingdom.PileCounter(gainedID); debt > 0 {
			actor.Debt += debt
			kingdom.AddPileCounter(gainedID, -debt)
		}
	}})

	// Triumph, Event 5 Debt (0 Coin): Gain an Estate. If you did, +1VP
	// per card you've gained this turn (counted after the Estate gain,
	// so it counts itself). Debt added in EventEffect (see Annex).
	RegisterCard(&Card{ID: "triumph", Name: "Triumph", Cost: 0, DebtCost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		owner.Debt += 5
		if owner.Gain(kingdom, "estate", 1) {
			owner.VPTokens += len(owner.GainedThisTurn)
		}
	}})

	// Wedding, Event $4 Coin / 3 Debt: +1VP. Gain a Gold. The 3 Debt is
	// added in EventEffect (the landscape buy path charges only the
	// $4 Coin cost).
	RegisterCard(&Card{ID: "wedding", Name: "Wedding", Cost: 4, DebtCost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		owner.VPTokens++
		owner.Debt += 3
		if kingdom != nil {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Windfall, Event $5: If your deck and discard pile are empty, gain
	// 3 Golds. (Cards in hand/in play do not count.)
	RegisterCard(&Card{ID: "windfall", Name: "Windfall", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil || len(owner.Deck) > 0 || len(owner.Discard) > 0 {
			return
		}
		for i := 0; i < 3; i++ {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// ---- Landmarks (21) ----
	// End-state scoring landmarks are computed from (owner, opponent,
	// kingdom) only. Tomb is wired mid-game via WatchTrashEffect
	// (+1VP token per card trashed; its LandmarkScore stays 0 so the
	// VP is not double-counted at scoring).
	//
	// Wave 6 wired the gain-triggered pool Landmarks (Aqueduct,
	// Basilica, Battlefield, Colonnade, Defiled Shrine, Labyrinth)
	// via WatchGainEffect (shared landscapes fire with
	// owner == other == actor, so the watcher resolves the gainer as
	// the actor) + LandmarkTokens: each awards taken VP into the
	// gainer's own "<landmark>" token count, and LandmarkScore reads
	// LandmarkTokenCount(owner, "<landmark>"). Aqueduct and Defiled
	// Shrine additionally keep a per-player "<landmark>_pool" count
	// for the VP moved onto the landmark, which the take trigger
	// sweeps into the scored count (empiresLandmarkTakePool).
	// Shared deviations of all six, precisely:
	//   - Communal pool caps and setup seeding are NOT modelled: the
	//     printed pools (6VP per player here, 8VP on each of the
	//     Silver/Gold piles, 2VP on each non-Gathering Action pile)
	//     are shared game state, but LandmarkTokens is per-player
	//     taken VP and there is no Kingdom pool field / setup hook
	//     in this file's reach (a landmark has no supply pile for
	//     AddPileCounter, and borrowing another pile's Counter would
	//     collide with Tax Debt / Gathering VP there). Taken tokens
	//     are therefore uncapped and a player can only take from
	//     "their own" moved pool on Aqueduct/Defiled Shrine, where
	//     printed play takes the whole communal pool.
	//   - Buy-phase-only triggers (Basilica, Colonnade, Defiled
	//     Shrine's Curse take) fire on ANY gain: WatchGainEffect
	//     carries no phase or turn-owner information (same accepted
	//     deviation as Tax above). Basilica's check reads Coins at
	//     watch time (post-buy leftover, before OverpayEffect), so
	//     an overpay gain can award where the printed timing (pay
	//     overpay first) would not.
	//   - Watchers fire once per Gain* call, not per copy, so a
	//     multi-copy gain (Gain(id, 2)) triggers once where the
	//     printed text triggers per card (same deviation as Tomb);
	//     gains made inside another hook are likewise suppressed by
	//     the shared hookDepth guard, as are direct addToDiscard
	//     gains that bypass the central paths.
	//   - Setup gains are excluded by the TurnNumber<=0 guard in
	//     empiresLandmarkGainActor (Initialize gains the starting
	//     Coppers/Heirloom through Gain with landscapes already
	//     selected); the same guard also skips a not-yet-took-a-turn
	//     opponent's gains on the very first turn (Tax precedent).
	// Arena, Baths, Mountain Pass and Obelisk still score 0 — each
	// comment below states its precise missing hook/state.

	// Aqueduct, Landmark (module verified — NOT a flat rate per
	// Victory gain): When you gain a Treasure, move 1VP from its pile
	// to this. When you gain a Victory card, take the VP from here
	// (all of it). Setup: put 8VP on the Silver and Gold piles.
	// Wired via WatchGainEffect + LandmarkTokens: gaining a Silver or
	// Gold adds 1 to the gainer's "aqueduct_pool" count (the piles
	// setup seeds with 8VP are the only Treasure piles that normally
	// bear tokens); gaining a Victory card sweeps the gainer's pool
	// into their scored "aqueduct" count — LandmarkScore returns
	// that count, so tokens still sitting in the pool at game end
	// do not score. For a card that is both Treasure and Victory the
	// printed order is the gainer's choice; here the take resolves
	// before the move. Deviations beyond the shared pool-Landmark
	// ones (see the Landmarks header): other Treasures bearing VP
	// tokens only via other effects (a Capitalism Farmers' Market,
	// a rotated split-pile Treasure routed here instead of Defiled
	// Shrine, etc.) never move a token, and pool tokens an opponent
	// moved cannot be taken by this player (per-player pools).
	RegisterCard(&Card{ID: "aqueduct", Name: "Aqueduct", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "aqueduct")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeVictory) {
			empiresLandmarkTakePool(actor, "aqueduct_pool", "aqueduct")
		}
		if gainedID == "silver" || gainedID == "gold" {
			AddLandmarkToken(actor, "aqueduct_pool", 1)
		}
	}})

	// Arena, Landmark: At the start of your Buy phase, you may discard
	// an Action card. If you do, take 2VP from here. Setup: put 6VP
	// here per player. Scores 0: LandmarkTokens could hold the taken
	// VP, but there is no buy-phase-start landscape hook to fire the
	// discard-and-take trigger from this file (TurnStartEffect fires
	// only for owned Projects and activated prophecies at turn start,
	// EndOfBuyEffect only at buy-phase end, and PurchasePhase exposes
	// no pre-buy landscape step). WatchGain/WatchBuy cannot stand in:
	// the trigger is a voluntary discard before any buy/gain.
	RegisterCard(&Card{ID: "arena", Name: "Arena", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int { return 0 }})

	// Bandit Fort, Landmark: When scoring, -2VP for each Silver and
	// each Gold you have.
	RegisterCard(&Card{ID: "bandit_fort", Name: "Bandit Fort", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		return -2 * (owner.Cards["silver"] + owner.Cards["gold"])
	}})

	// Basilica, Landmark (module verified): When you gain a card in
	// your Buy phase, if you have $2 or more, take 2VP from here.
	// Setup: put 6VP here per player. Wired via WatchGainEffect: a
	// gain watcher that sees the gainer holding >= $2 at watch time
	// (in PurchasePhase the buy's cost is already deducted, and
	// OnGain coin bonuses have already landed) adds 2 taken tokens.
	// Not a trash trigger. Deviations: see the Landmarks header
	// (any-phase gains count, communal pool uncapped, per-call and
	// hookDepth suppression, overpay timing).
	RegisterCard(&Card{ID: "basilica", Name: "Basilica", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "basilica")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, _ string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil {
			return
		}
		if actor.Coins >= 2 {
			AddLandmarkToken(actor, "basilica", 2)
		}
	}})

	// Baths, Landmark: When you end your turn without having gained a
	// card, take 2VP from here. Setup: put 6VP here per player.
	// Scores 0: LandmarkTokens could hold the taken VP, but there is
	// no end-of-turn landscape hook to fire it from this file
	// (CleanupEffect fires only for cards in play, and a Landmark is
	// never in play; TurnStartEffect/EndOfBuyEffect are the wrong
	// windows), and LandmarkScore at game end cannot reconstruct
	// which past turns had no gain (GainedThisTurn resets every
	// Cleanup). The text is end-of-turn-triggered, not gain-based,
	// so no watcher can express it.
	RegisterCard(&Card{ID: "baths", Name: "Baths", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int { return 0 }})

	// Battlefield, Landmark (module verified): When you gain a
	// Victory card, take 2VP from here (bought or gained any way).
	// Setup: put 6VP here per player. Wired via WatchGainEffect:
	// +2 taken tokens on any Victory gain. Not opponent-relative —
	// the amount is flat, whoever gained the card. Deviations: see
	// the Landmarks header (communal pool uncapped, per-call and
	// hookDepth suppression).
	RegisterCard(&Card{ID: "battlefield", Name: "Battlefield", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "battlefield")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeVictory) {
			AddLandmarkToken(actor, "battlefield", 2)
		}
	}})

	// Colonnade, Landmark (module verified — NOT a distinct-card-
	// gained bonus): When you gain an Action card in your Buy phase,
	// if you have a copy of it in play, take 2VP from here (2VP per
	// copy gained, not per copy in play). Setup: put 6VP here per
	// player. Wired via WatchGainEffect: +2 taken tokens when the
	// gained card is an Action and countInPlay(actor, gainedID) > 0
	// at watch time (the just-gained copy is in discard, never in
	// play, so it cannot satisfy its own condition; a copy played
	// this turn counts even though a Buy-phase gain happens after
	// the Action phase). Deviations: see the Landmarks header
	// (any-phase gains count, communal pool uncapped, per-call and
	// hookDepth suppression).
	RegisterCard(&Card{ID: "colonnade", Name: "Colonnade", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "colonnade")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil || !IsCard(gainedID) {
			return
		}
		if MustCard(gainedID).HasType(CardTypeAction) && countInPlay(actor, gainedID) > 0 {
			AddLandmarkToken(actor, "colonnade", 2)
		}
	}})

	// Defiled Shrine, Landmark (module verified — a move/take pool
	// like Aqueduct, not a bidding landmark): When you gain an
	// Action, move 1VP from its pile to this. When you gain a Curse
	// in your Buy phase, take the VP from this (all of it). Setup:
	// put 2VP on each non-Gathering Action Supply pile. Wired via
	// WatchGainEffect + LandmarkTokens: gaining a non-Gathering
	// Action adds 1 to the gainer's "defiled_shrine_pool" count;
	// gaining a Curse sweeps that pool into their scored
	// "defiled_shrine" count (LandmarkScore returns it; pool tokens
	// left at game end do not score). Gathering piles (Farmers'
	// Market, Temple, Wild Hunt — empiresTaxIgnoresPile) never move
	// a token here: their PileCounter already holds Gathering VP in
	// this engine, and setup seeds no Defiled tokens on them.
	// Deviations beyond the shared pool-Landmark ones (see the
	// Landmarks header): the Curse take fires on any-phase Curse
	// gains, and pool tokens an opponent moved cannot be taken by
	// this player (per-player pools).
	RegisterCard(&Card{ID: "defiled_shrine", Name: "Defiled Shrine", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "defiled_shrine")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil || !IsCard(gainedID) {
			return
		}
		if gainedID == "curse" {
			empiresLandmarkTakePool(actor, "defiled_shrine_pool", "defiled_shrine")
			return
		}
		if MustCard(gainedID).HasType(CardTypeAction) && !empiresTaxIgnoresPile(gainedID) {
			AddLandmarkToken(actor, "defiled_shrine_pool", 1)
		}
	}})

	// Fountain, Landmark: When scoring, 15VP if you have at least 10
	// Coppers.
	RegisterCard(&Card{ID: "fountain", Name: "Fountain", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner != nil && owner.Cards["copper"] >= 10 {
			return 15
		}
		return 0
	}})

	// Keep, Landmark: When scoring, 5VP per differently named Treasure
	// you have that you have more copies of than each other player, or
	// tied for most. (2-player engine: owner count >= opponent count,
	// per distinct Treasure name owned.)
	RegisterCard(&Card{ID: "keep", Name: "Keep", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		score := 0
		for id, n := range owner.Cards {
			if n <= 0 || !IsCard(id) || !MustCard(id).HasType(CardTypeTreasure) {
				continue
			}
			opp := 0
			if opponent != nil {
				opp = opponent.Cards[id]
			}
			if n >= opp {
				score += 5
			}
		}
		return score
	}})

	// Labyrinth, Landmark (module verified — NOT an end-state
	// Action/Treasure count): When you gain a second card in one of
	// your turns, take 2VP from here (once per turn per player).
	// Setup: put 6VP here per player. Wired via WatchGainEffect:
	// every central Gain* path appends to GainedThisTurn before
	// watchers fire, so len(GainedThisTurn) == 2 at watch time is
	// exactly the second card gained this turn — add 2 taken
	// tokens then (later gains that turn see length > 2 and pay
	// nothing; Cleanup resets the list each turn). Deviations: see
	// the Landmarks header (communal pool uncapped); additionally a
	// single Gain(id, 2) call appends both copies before firing
	// once, so it pays (the second copy is that call's second card)
	// while a first-call Gain(id, 3) skips past length 2 and pays
	// nothing that turn.
	RegisterCard(&Card{ID: "labyrinth", Name: "Labyrinth", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return LandmarkTokenCount(owner, "labyrinth")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, _ string) {
		actor := empiresLandmarkGainActor(owner, other)
		if actor == nil {
			return
		}
		if len(actor.GainedThisTurn) == 2 {
			AddLandmarkToken(actor, "labyrinth", 2)
		}
	}})

	// Mountain Pass, Landmark: When you are the first player to gain a
	// Province, each player bids once, up to 40 Debt, ending with you.
	// High bidder gets +8VP and takes the Debt they bid. Scores 0:
	// WatchGainEffect could detect the first Province gain, but the
	// bidding itself has no storage (per-player bids, bid order, and
	// a first-Province flag are setup/trigger state stored nowhere —
	// no Kingdom field for it from this file), so neither the +8VP
	// award nor the high bidder's Debt can be resolved; bids also
	// cannot be reconstructed from final state.
	RegisterCard(&Card{ID: "mountain_pass", Name: "Mountain Pass", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int { return 0 }})

	// Museum, Landmark: When scoring, 2VP per differently named card
	// you have.
	RegisterCard(&Card{ID: "museum", Name: "Museum", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		return 2 * empiresDistinctOwned(owner, nil)
	}})

	// Obelisk, Landmark: When scoring, 2VP per card you have from the
	// chosen pile. Setup: choose a random Action Supply pile. Scores 0:
	// the chosen pile is setup state stored nowhere (Kingdom has no
	// landmark-choice field and this file may not edit
	// supply.go/setup state), so it cannot be computed from
	// (owner, opponent, kingdom) alone. Marking a pile via its
	// Counter would collide with Tax Debt on that pile, and a lazy
	// deterministic pick at scoring time would not be the setup-random
	// pile players could have seen all game.
	RegisterCard(&Card{ID: "obelisk", Name: "Obelisk", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int { return 0 }})

	// Orchard, Landmark: When scoring, 4VP per differently named Action
	// card you have 3 or more copies of.
	RegisterCard(&Card{ID: "orchard", Name: "Orchard", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		score := 0
		for id, n := range owner.Cards {
			if n >= 3 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				score += 4
			}
		}
		return score
	}})

	// Palace, Landmark: When scoring, 3VP per set of Copper-Silver-Gold
	// you have (one of each).
	RegisterCard(&Card{ID: "palace", Name: "Palace", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		sets := owner.Cards["copper"]
		if n := owner.Cards["silver"]; n < sets {
			sets = n
		}
		if n := owner.Cards["gold"]; n < sets {
			sets = n
		}
		if sets < 0 {
			return 0
		}
		return 3 * sets
	}})

	// Tomb, Landmark: When you trash a card, +1VP (wiki verified; no
	// pool — the VP is taken per trash, including on another player's
	// turn and for trashing cards you do not own, e.g. Salt the
	// Earth). Wired via WatchTrashEffect: shared landscapes fire
	// with owner == other == actor, so the trashing player gains
	// +1VP token per trash event (paid into VPTokens immediately;
	// LandmarkScore stays 0 to avoid double-counting). Deviations:
	// only the central trashCardFromHand path fires watchers (direct
	// kingdom.AddTrash calls bypass, per the Wave-3 contract), and
	// a multi-copy trash in a single TrashCardFromHand call counts
	// once (one watcher firing per call, whereas the printed text
	// pays per card).
	RegisterCard(&Card{ID: "tomb", Name: "Tomb", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int { return 0 }, WatchTrashEffect: func(owner, other *Player, kingdom *Kingdom, trashedID string) {
		actor := other
		if actor == nil {
			actor = owner
		}
		if actor != nil {
			actor.VPTokens++
		}
	}})

	// Tower, Landmark: When scoring, 1VP per non-Victory card you have
	// from an empty Supply pile.
	RegisterCard(&Card{ID: "tower", Name: "Tower", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, kingdom *Kingdom) int {
		if owner == nil || kingdom == nil {
			return 0
		}
		score := 0
		for id, n := range owner.Cards {
			if n <= 0 || !IsCard(id) || MustCard(id).HasType(CardTypeVictory) {
				continue
			}
			if kingdom.pileIsEmpty(id) {
				score += n
			}
		}
		return score
	}})

	// Triumphal Arch, Landmark: When scoring, 3VP per copy you have of
	// the second most common Action card among your cards (if it's a
	// tie, count either). Implemented by distinct-copy-count levels:
	// the second-highest copy count among your Action card names,
	// times 3 (tied names at that level share the same count, so
	// "either" gives the same value); 0 if fewer than two distinct
	// Action names/count levels exist.
	RegisterCard(&Card{ID: "triumphal_arch", Name: "Triumphal Arch", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		levels := map[int]bool{}
		for id, n := range owner.Cards {
			if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				levels[n] = true
			}
		}
		if len(levels) < 2 {
			return 0
		}
		sorted := make([]int, 0, len(levels))
		for level := range levels {
			sorted = append(sorted, level)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(sorted)))
		return 3 * sorted[1]
	}})

	// Wall, Landmark: When scoring, -1VP per card you have after the
	// first 15.
	RegisterCard(&Card{ID: "wall", Name: "Wall", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if total := empiresOwnedTotal(owner); total > 15 {
			return -(total - 15)
		}
		return 0
	}})

	// Wolf Den, Landmark: When scoring, -3VP per card you have exactly
	// one copy of (per differently named card owned singly).
	RegisterCard(&Card{ID: "wolf_den", Name: "Wolf Den", Cost: 0, Types: cardTypes(CardTypeLandmark), LandmarkScore: func(owner, _ *Player, _ *Kingdom) int {
		if owner == nil {
			return 0
		}
		score := 0
		for _, n := range owner.Cards {
			if n == 1 {
				score -= 3
			}
		}
		return score
	}})
}

// empiresLandmarkGainActor resolves the gainer for a shared-landmark
// WatchGainEffect in this file: shared landscapes fire with
// owner == other == actor (see observers.go), so the actor is `other`
// (falling back to `owner` when `other` is nil, mirroring Tax/Tomb).
// It returns nil — no tokens — for a nil player and for setup gains:
// RunGame selects landscapes before Initialize, whose starting-deck
// Gain calls (Coppers, a Heirloom, Shelters) would otherwise fire
// these watchers; TurnNumber is still 0 then (same guard as Tax,
// with the same accepted first-turn-opponent deviation — see the
// Landmarks header in registerEmpiresLandscapes).
func empiresLandmarkGainActor(owner, other *Player) *Player {
	actor := other
	if actor == nil {
		actor = owner
	}
	if actor == nil || actor.TurnNumber <= 0 {
		return nil
	}
	return actor
}

// empiresLandmarkTakePool sweeps every token in actor's poolID count
// into their scoreID count (Aqueduct/Defiled Shrine take triggers):
// the pool is emptied, so a later take with an empty pool pays 0.
func empiresLandmarkTakePool(actor *Player, poolID, scoreID string) {
	if pool := LandmarkTokenCount(actor, poolID); pool > 0 {
		AddLandmarkToken(actor, scoreID, pool)
		AddLandmarkToken(actor, poolID, -pool)
	}
}

// empiresTaxIgnoresPile reports whether Tax's Debt tokens must avoid
// pile id: the Gathering piles (Farmers' Market, Temple, Wild Hunt),
// whose single SupplyPile.Counter already holds their pile VP — one
// counter per pile cannot represent both token kinds, so Tax leaves
// those piles entirely to the Gathering mechanics (documented
// deviation at the Tax registration).
func empiresTaxIgnoresPile(id string) bool {
	switch id {
	case "farmers_market", "temple", "wild_hunt":
		return true
	}
	return false
}

// empiresTaxSeed lazily applies Tax's setup instruction (add 1 Debt
// to each Supply pile) on the first Tax-relevant event (a gain while
// Tax is a landscape, or a Tax purchase), since the shared engine
// has no landscape setup hook and this file may not add one. The
// once-guard is heuristic: seeding is skipped if any non-Gathering
// pile counter is already non-zero (in practice, with the engine's
// full auto-supply, untouched piles keep their seeded 1 effectively
// forever). Known deviation: if every non-Gathering pile's Debt has
// been taken (all counters back to 0), a later Tax event can
// re-seed; and Debt tokens put on a pile by other counter users
// (e.g. the Farmers' Market/Temple/Wild Hunt piles are excluded,
// but a landmark pool sharing a pile would collide) can suppress
// the seeding. Gathering piles are never seeded.
func empiresTaxSeed(kingdom *Kingdom) {
	if kingdom == nil {
		return
	}
	for id, pile := range kingdom.Supply {
		if pile != nil && pile.Counter != 0 && !empiresTaxIgnoresPile(id) {
			return // already seeded (heuristic once-guard)
		}
	}
	for id, pile := range kingdom.Supply {
		if pile == nil || empiresTaxIgnoresPile(id) {
			continue
		}
		kingdom.AddPileCounter(id, 1)
	}
}

// empiresTaxChosenPile picks the supply pile Tax's EventEffect puts
// its 2 Debt on: the most expensive non-empty, non-Gathering pile
// (ties by ID), or "" when no such pile exists. Heuristic bot
// choice: taxing the pile players most want next (and pay most for).
func empiresTaxChosenPile(kingdom *Kingdom) string {
	if kingdom == nil {
		return ""
	}
	best, bestCost := "", -1
	for id, pile := range kingdom.Supply {
		if pile == nil || pile.Count <= 0 || empiresTaxIgnoresPile(id) || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.Cost > bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// empiresActionToTrash picks the Action card for Advance to trash from
// hand: trash-priority order first (when priorities are set), else the
// lowest-cost Action (ties by ID).
func empiresActionToTrash(owner, opponent *Player, kingdom *Kingdom) string {
	best, bestCost := "", -1
	consider := func(id string) {
		if owner.Hand[id] <= 0 || !IsCard(id) {
			return
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) {
			return
		}
		if best == "" || card.Cost < bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	if owner.Priorities != nil {
		for _, ordered := range [][]CardCondition{owner.Priorities.BeneficialTrashPriority, owner.Priorities.TrashPriority} {
			for _, priority := range ordered {
				if priority.Condition == nil || priority.Condition(owner, opponent, kingdom) {
					consider(priority.CardID)
					if best != "" {
						return best
					}
				}
			}
		}
	}
	for id := range owner.Hand {
		consider(id)
	}
	return best
}

// empiresDonateResolve resolves Donate at the start of the owner's next
// turn (see its registration): remove the DurationMat entry, put deck
// and discard into hand, trash every Curse/Victory/Copper copy (heuristic
// choice), shuffle the rest into the deck, and draw 5.
func empiresDonateResolve(owner *Player, kingdom *Kingdom) {
	RemoveDurationEntry(owner, "donate")
	for _, id := range owner.Deck {
		owner.Hand[id]++
	}
	owner.Deck = nil
	for _, id := range owner.Discard {
		owner.Hand[id]++
	}
	owner.Discard = nil
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !(id == "curse" || id == "copper" || (IsCard(id) && MustCard(id).HasType(CardTypeVictory))) {
			continue
		}
		for owner.Hand[id] > 0 {
			if kingdom != nil && owner.TrashCardFromHand(kingdom, id, 1) {
				continue
			}
			owner.Hand[id]--
			if owner.Cards[id] > 0 {
				owner.Cards[id]--
			}
			if kingdom != nil {
				kingdom.AddTrash(id, 1)
			}
		}
	}
	rest := make([]string, 0)
	for id, n := range owner.Hand {
		for i := 0; i < n; i++ {
			rest = append(rest, id)
		}
	}
	owner.Hand = map[string]int{}
	owner.Deck = append(owner.Deck, rest...)
	if owner.Rng != nil {
		owner.Rng.Shuffle(len(owner.Deck), func(i, j int) { owner.Deck[i], owner.Deck[j] = owner.Deck[j], owner.Deck[i] })
	}
	owner.Draw(5)
}

// empiresOwnedTotal returns the total copies in p.Cards (all zones).
func empiresOwnedTotal(p *Player) int {
	if p == nil {
		return 0
	}
	total := 0
	for _, n := range p.Cards {
		if n > 0 {
			total += n
		}
	}
	return total
}

// empiresDistinctOwned counts differently named cards p owns with at
// least one copy, optionally filtered.
func empiresDistinctOwned(p *Player, accept func(*Card) bool) int {
	if p == nil {
		return 0
	}
	total := 0
	for id, n := range p.Cards {
		if n <= 0 || !IsCard(id) {
			continue
		}
		if accept != nil && !accept(MustCard(id)) {
			continue
		}
		total++
	}
	return total
}
