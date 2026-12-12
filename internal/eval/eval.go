// Package eval provides a heuristic, zero-sum evaluation of a Dominion
// game state from one player's perspective: how much better is p's
// position than o's?
//
// It is a read-only layer over internal/core. Extract and Evaluate never
// mutate the players or the kingdom; the only core callbacks invoked are
// the card Points and LandmarkScore hooks (via VPWithKingdom), which core
// treats as pure readers. Extract is a pure function of the owned-card
// totals (Player.Cards), a handful of public numeric Player fields
// (Coins, Coffers, Villagers, Favors, Potions, Debt, TurnNumber) and the
// kingdom supply shape. In particular it does NOT read Deck or Hand
// order/content, so permuting a draw pile cannot change the score (see
// docs/state-evaluator.md for the fairness contract).
//
// Evaluate is a fixed linear combination of the difference features in
// Features. Every term is a player-minus-opponent difference (the two
// density terms are multiplied by the symmetric average deck size), so
// Evaluate is exactly antisymmetric:
//
//	Evaluate(o, p, k) == -Evaluate(p, o, k)
//
// The one global (non-difference) field, EmptyPiles, is context for
// callers and calibration and is deliberately excluded from Evaluate.
//
// The weights were originally uncalibrated starting heuristics and have
// since been fitted by logistic-regression calibration on logged
// self-play states and outcomes (calibrate.go; results in
// docs/state-evaluator.md), keeping Features stable. Evaluate's value
// is now the fitted logit directly (WinProbScale=1.0).
package eval

import (
	"math"
	"strings"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

// WinProbScale is the eval-points-per-logit scale of WinProb: a one-unit
// change in WinProb's logit costs WinProbScale eval points. Calibrated
// weights (below) make Evaluate's value itself the fitted logit, so the
// scale is 1.0: +1 eval point maps to about a 73% win probability.
const WinProbScale = 1.0

// Linear weights for Evaluate, fitted by logistic regression on
// self-play logs (see calibrate.go and docs/state-evaluator.md
// "Calibration results"). They are raw logit coefficients: Evaluate's
// value is the fitted logit directly (hence WinProbScale=1.0). The
// original hand weights (ScoreDiff anchored at 1.0) are recorded in
// docs/state-evaluator.md.
const (
	weightScore         = 0.1454064432750321  // per VP of score lead
	weightDeckCoin      = 0.10508911034781826 // per coin of treasure value owned
	weightDeckSize      = -0.04395356765765324
	weightActionCard    = 0.5781912931904837  // per action-card-equivalent (density diff x avg size)
	weightTerminalCard  = -0.5187964703708506 // per terminal-card-equivalent
	weightAvgCardCost   = 1.1521742553377838  // per $1 of average printed card cost
	weightCoinsNow      = -5.137455721599944  // per coin currently held (see calibration caveats: near-constant at turn_start)
	weightResources     = 0.14856980737703365 // per weighted resource token (see ResourcesDiff)
	weightProvince      = 0.19463158090761143 // per province owned, on top of its VP in ScoreDiff
	weightTurn          = -0.16687019740907683
	weightDistinctNames = -0.15131502788614598 // per distinct owned card name
)

// Features is a snapshot of relative-strength features comparing player
// p against player o in kingdom k. Every field except EmptyPiles is a
// p-minus-o difference, so negating the player order negates the field
// (EmptyPiles is global context and is unchanged by swapping).
//
// Deck composition (size, coin, cost, densities, province and distinct
// counts) is computed from Player.Cards, core's owned-totals map: a
// card counts wherever it physically is (draw pile, hand, discard,
// in play, Duration/Tavern mats, Exile, SetAside), because ownership
// does not change when a card moves between those zones. This is the
// same basis Player.TotalCoinInDeck and Player.VP already use; note in
// particular that DeckSizeDiff is a difference in owned card counts,
// NOT in len(Player.Deck) draw-pile sizes.
//
// Entries in Cards with count <= 0 are ignored for composition. Unknown
// (unregistered) card IDs still count toward DeckSizeDiff and
// DistinctNamesDiff (an owned card is owned even if this binary has no
// card definition for it), but contribute 0 to coin, cost, action and
// terminal counts and 0 VP; see playerScore for the exact rules. That
// guard matters because core test fixtures (zz_* cards) are registered
// only inside package core's tests and are unknown here.
type Features struct {
	// ScoreDiff is p's VPWithKingdom minus o's: printed card VP over
	// owned totals (including VP tokens and the Miserable penalties,
	// via Player.VP) plus landmark VP for kingdom k.
	ScoreDiff float64
	// DeckCoinDiff is the difference in TotalCoinInDeck: the sum of
	// Coin values over owned Treasure cards. It mirrors core exactly,
	// including counting dynamic treasures at their static Coin value
	// (some treasures effectively pay more; that gap is a known
	// limitation, not hidden by a second definition here).
	DeckCoinDiff float64
	// DeckSizeDiff is p's owned card count minus o's (sum of positive
	// Cards counts). Larger is usually worse, all else equal: the same
	// good cards are diluted across more draws.
	DeckSizeDiff float64
	// ActionDensityDiff is (Action cards / owned cards) for p minus
	// the same density for o. Only cards with the Action type count;
	// Night and Command cards never consume the Action resource in
	// this engine, so they are not actions for this purpose. A
	// density is 0 for an empty deck.
	ActionDensityDiff float64
	// TerminalDensityDiff is (terminal-proxy Action cards / owned
	// cards) for p minus o's. "Terminal" means an Action card whose
	// play does not replenish the Action economy. Core cards carry no
	// +Actions metadata, so this is a proxy: an Action card counts as
	// terminal unless its ID is in nonTerminalActions (audited against
	// the current core PlayAction implementations, not against the
	// physical cards — several real-world cantrips are unconditional
	// non-actions in this simulator, and conditional action grants
	// count as terminal). See docs/state-evaluator.md.
	TerminalDensityDiff float64
	// AvgCardCostDiff is (total printed coin cost of owned cards /
	// owned count) for p minus o's. Printed Cost only: trait cost
	// modifiers, CostReduction, and Potion/Debt costs are excluded.
	// Unknown cards contribute cost 0 but still count in the divisor.
	// An empty deck averages 0.
	AvgCardCostDiff float64
	// CoinsNowDiff is p.Coins minus o.Coins. Coins is a mid-turn
	// quantity: it is spent in the buy phase and reset to 0 by
	// cleanup, so this feature is only comparable at a consistent
	// phase of the turn (see Evaluate).
	CoinsNowDiff float64
	// ResourcesDiff is the weighted held-resource difference
	// (Coffers + Villagers + Favors + Potions - Debt) for p minus o.
	// Debt subtracts because unpaid debt must be paid from future
	// coins before buying. The four token kinds are not fungible in
	// the real game (a Potion only buys potion-cost cards, Villagers
	// convert at turn start, and so on); the equal weighting is a
	// deliberate v0 simplification for calibration to revisit.
	ResourcesDiff float64
	// ProvinceDiff is owned "province" copies for p minus o. It is a
	// small tempo term in Evaluate on top of ScoreDiff: a province's
	// 6 VP is already counted there, so this only credits the extra
	// signal that the pile (and the game) is closing. Colony copies
	// are not counted here; their VP is in ScoreDiff.
	ProvinceDiff float64
	// EmptyPiles is the number of empty supply piles in kingdom k
	// (empty ordered queues count once each), mirroring core's
	// unexported emptyPileCount. It is global context — the same for
	// both players — and is NOT a difference: swapping p and o leaves
	// it unchanged, and Evaluate excludes it to stay antisymmetric.
	// A nil kingdom reports 0.
	EmptyPiles float64
	// TurnDiff is p.TurnNumber minus o.TurnNumber. At equal VP, having
	// already taken more turns is worse: the opponent still has turns
	// to catch up, and final ties go to the lower TurnNumber.
	TurnDiff float64
	// DistinctNamesDiff is p's distinct owned card names minus o's
	// (case-normalized; only names with positive count). Variety is a
	// weak positive signal (more name-based synergies are live, fewer
	// cards are dead duplicates), hence its small weight.
	DistinctNamesDiff float64
}

// nonTerminalActions is the conservative terminal-proxy exception set:
// Action cards whose current core PlayAction replenishes the action
// economy (raises owner.Actions, on the main play path) in this
// simulator. An Action card not listed here counts as terminal for
// TerminalDensityDiff, including conditional action granters, Duration
// cards that only grant actions next turn, and amplifier cards (such
// as Golem, which plays found actions without raising Actions).
//
// The set is audited against internal/core's PlayAction code, not the
// physical Dominion cards: e.g. nomad_camp, jack_of_all_trades,
// replace, transmute, sentinel, tracker and town grant no unconditional
// Actions in core today and are therefore terminal by this proxy even
// though some of them are cantrips in the printed game. When core gains
// real +Actions metadata on Card, this set should be replaced by it.
var nonTerminalActions = map[string]bool{
	"alchemist":       true,
	"apothecary":      true,
	"apprentice":      true,
	"bazaar":          true,
	"border_village":  true,
	"cellar":          true,
	"destrier":        true,
	"experiment":      true,
	"familiar":        true,
	"farming_village": true,
	"festival":        true,
	"fishing_village": true,
	"forum":           true,
	"grand_market":    true,
	"guide":           true,
	"harbinger":       true,
	"haven":           true,
	"herald":          true,
	"highway":         true,
	"hunting_party":   true,
	"inn":             true,
	"laboratory":      true,
	"lookout":         true,
	"lost_city":       true,
	"lurker":          true,
	"magpie":          true,
	"market":          true,
	"merchant":        true,
	"merchant_camp":   true,
	"mining_village":  true,
	"pearl_diver":     true,
	"plaza":           true,
	"port":            true,
	"rats":            true,
	"scrying_pool":    true,
	"sentry":          true,
	"sycophant":       true,
	"underling":       true,
	"university":      true,
	"upgrade":         true,
	"vagrant":         true,
	"village":         true,
	"villa":           true,
	"wishing_well":    true,
}

// playerStats holds the per-player aggregates Features are built from.
// The zero value is the stats of a nil (or empty) player.
type playerStats struct {
	size          int // owned cards with positive count (unknown IDs included)
	distinct      int // distinct lowercased names with positive count
	actionCount   int // owned Action cards (known IDs only)
	terminalCount int // owned Action cards counted terminal by the proxy
	totalCost     int // sum of printed Cost x count (known IDs only)
	deckCoin      int // sum of Coin x count over owned Treasures (known IDs only)
	provinces     int // owned copies of "province"
	resources     int // Coffers + Villagers + Favors + Potions - Debt
	coinsNow      int // Coins
	turn          int // TurnNumber
	// hasUnknown reports whether Cards contains ANY entry (even a
	// zero or negative count) whose ID is not a registered card.
	// playerScore needs this stricter form because Player.VP iterates
	// every Cards key through MustCard and would panic on it.
	hasUnknown bool
}

// statsFor aggregates p's owned totals. A nil player yields zero stats.
func statsFor(p *core.Player) playerStats {
	var s playerStats
	if p == nil {
		return s
	}
	s.resources = p.Coffers + p.Villagers + p.Favors + p.Potions - p.Debt
	s.coinsNow = p.Coins
	s.turn = p.TurnNumber

	seen := map[string]bool{}
	for cardID, qty := range p.Cards {
		if !core.IsCard(cardID) {
			s.hasUnknown = true
		}
		if qty <= 0 {
			continue
		}
		s.size += qty
		lower := strings.ToLower(cardID)
		if !seen[lower] {
			seen[lower] = true
			s.distinct++
		}
		if strings.EqualFold(cardID, "province") {
			s.provinces += qty
		}
		if !core.IsCard(cardID) {
			// Owned but undefined here: size/distinct/province
			// already counted it; type, cost and coin are unknown.
			continue
		}
		card := core.MustCard(cardID)
		s.totalCost += card.Cost * qty
		if card.HasType(core.CardTypeTreasure) {
			s.deckCoin += card.Coin * qty
		}
		if card.HasType(core.CardTypeAction) {
			s.actionCount += qty
			if !nonTerminalActions[lower] {
				s.terminalCount += qty
			}
		}
	}
	return s
}

// density is count/size, defined as 0 for an empty deck.
func density(count, size int) float64 {
	if size == 0 {
		return 0
	}
	return float64(count) / float64(size)
}

// playerScore returns owner's VPWithKingdom against opponent in kingdom
// k. Both players must be non-nil (callers substitute an empty player
// for a nil one, so landmark hooks never receive a nil opponent from
// here). The result is exactly core's semantics whenever every owned
// ID on both sides is registered — the normal case — because it then
// is VPWithKingdom. If either side owns an unregistered ID anywhere in
// Cards, VP() would panic inside MustCard, so a sanitized fallback is
// used instead: unknown cards contribute 0 VP and are removed before
// any card Points or LandmarkScore hook runs (some Points hooks iterate
// the whole Cards map themselves and would panic on the unknown ID).
func playerScore(owner, opponent *core.Player, k *core.Kingdom, ownerStats, opponentStats playerStats) int {
	if !ownerStats.hasUnknown && !opponentStats.hasUnknown {
		return owner.VPWithKingdom(opponent, k)
	}
	return safeScore(sanitize(owner), sanitize(opponent), k)
}

// safeScore mirrors Player.VP + Player.LandmarkVP for already-sanitized
// players (registered IDs with positive counts only).
func safeScore(owner, opponent *core.Player, k *core.Kingdom) int {
	total := owner.VPTokens
	for cardID, qty := range owner.Cards {
		card := core.MustCard(cardID)
		if card.Points != nil {
			total += card.Points(owner) * qty
		}
	}
	if owner.TwiceMiserable {
		total -= 4
	} else if owner.Miserable {
		total -= 2
	}
	return total + owner.LandmarkVP(opponent, k)
}

// sanitize returns a shallow copy of p whose Cards map holds only
// registered IDs with positive counts. Other fields (slices, maps,
// priorities) are shared with p; Points/LandmarkScore hooks are
// readers, so sharing is safe for this read-only use.
func sanitize(p *core.Player) *core.Player {
	cp := *p
	cp.Cards = map[string]int{}
	for cardID, qty := range p.Cards {
		if qty > 0 && core.IsCard(cardID) {
			cp.Cards[cardID] = qty
		}
	}
	return &cp
}

// emptyPilesOf mirrors core's unexported emptyPileCount: supply piles
// at Count <= 0 (a nil pile counts as empty rather than dereferencing
// it), plus one per completely empty ordered queue. A nil kingdom has
// no piles.
func emptyPilesOf(k *core.Kingdom) int {
	if k == nil {
		return 0
	}
	count := 0
	for _, pile := range k.Supply {
		if pile == nil || pile.Count <= 0 {
			count++
		}
	}
	for _, queue := range k.OrderedQueues {
		if len(queue) == 0 {
			count++
		}
	}
	return count
}

// Extract computes the Features of p relative to o in kingdom k.
//
// Nil handling: a nil player is a completely empty player (no cards,
// no resources, TurnNumber 0) — see playerScore for how nil opponents
// are presented to landmark scoring. A nil kingdom contributes no
// landmark VP and EmptyPiles 0; score then reduces to Player.VP
// differences. Extract never panics on nil players/kingdom or on
// unregistered card IDs in Cards.
func Extract(p, o *core.Player, k *core.Kingdom) Features {
	f, _ := extract(p, o, k)
	return f
}

// extract is Extract plus the symmetric average deck size Evaluate
// needs to scale the density features. Computing both player scores
// exactly once here also keeps LandmarkScore hooks single-called.
func extract(p, o *core.Player, k *core.Kingdom) (Features, float64) {
	sp := statsFor(p)
	so := statsFor(o)

	pForScore := p
	if pForScore == nil {
		pForScore = &core.Player{}
	}
	oForScore := o
	if oForScore == nil {
		oForScore = &core.Player{}
	}
	scoreDiff := playerScore(pForScore, oForScore, k, sp, so) -
		playerScore(oForScore, pForScore, k, so, sp)

	f := Features{
		ScoreDiff:           float64(scoreDiff),
		DeckCoinDiff:        float64(sp.deckCoin - so.deckCoin),
		DeckSizeDiff:        float64(sp.size - so.size),
		ActionDensityDiff:   density(sp.actionCount, sp.size) - density(so.actionCount, so.size),
		TerminalDensityDiff: density(sp.terminalCount, sp.size) - density(so.terminalCount, so.size),
		AvgCardCostDiff:     density(sp.totalCost, sp.size) - density(so.totalCost, so.size),
		CoinsNowDiff:        float64(sp.coinsNow - so.coinsNow),
		ResourcesDiff:       float64(sp.resources - so.resources),
		ProvinceDiff:        float64(sp.provinces - so.provinces),
		EmptyPiles:          float64(emptyPilesOf(k)),
		TurnDiff:            float64(sp.turn - so.turn),
		DistinctNamesDiff:   float64(sp.distinct - so.distinct),
	}
	avgSize := (float64(sp.size) + float64(so.size)) / 2
	return f, avgSize
}

// Evaluate returns a heuristic score for p's position relative to o in
// kingdom k: positive is better for p, negative is better for o, and
// Evaluate(o, p, k) == -Evaluate(p, o, k). It is the fixed linear
// combination
//
//	ScoreDiff*0.1454064432750321 + DeckCoinDiff*0.10508911034781826
//	+ DeckSizeDiff*(-0.04395356765765324)
//	+ ActionDensityDiff*avgSize*0.5781912931904837
//	+ TerminalDensityDiff*avgSize*(-0.5187964703708506)
//	+ AvgCardCostDiff*1.1521742553377838 + CoinsNowDiff*(-5.137455721599944)
//	+ ResourcesDiff*0.14856980737703365 + ProvinceDiff*0.19463158090761143
//	+ TurnDiff*(-0.16687019740907683) + DistinctNamesDiff*(-0.15131502788614598)
//
// (Coefficients above are rounded for display; the weight* constants
// are authoritative.) Where avgSize is the average owned-card count of
// the two decks. EmptyPiles is excluded: it is not a difference, so any
// nonzero weight on it would break antisymmetry.
//
// The rationale that follows is the original (pre-calibration) prior
// rationale, retained for feature meaning; the shipped weights are the
// fitted constants above (see docs/state-evaluator.md). Original
// rationale, in eval points relative to 1 VP = 1 point:
//
//   - DeckCoinDiff 0.35: a treasure coin produces its face value once
//     per deck cycle, but only when drawn with a buy to spend it on, so
//     a marginal deck coin is worth a fraction of a point. A Gold over
//     a Copper (+2) is worth about 0.7 points before other features.
//   - DeckSizeDiff -0.10: a small dilution penalty. It is kept
//     deliberately tiny because deck size on its own is mostly already
//     priced (the extra card's coin/VP/cost show up in other terms);
//     this only breaks ties against the bloated deck.
//   - Action/terminal densities are multiplied by avgSize to convert a
//     density advantage into an equivalent card count at the average
//     deck size, then priced per card: +1.5 per extra action card,
//     -1.0 per extra terminal card, so a terminal action nets +0.5 per
//     card (worth having, clog-prone) against +1.5 for a cantrip or
//     village. These are the feature scales at which density matters;
//     a flat density weight would make one extra action worth less in
//     a long deck than in a short one.
//   - AvgCardCostDiff 0.30: a small proxy for deck quality/upgradability
//     (expensive decks draw expensive cards and can buy the top end).
//     Kept below the per-card action values because cost largely
//     double-counts coin and score.
//   - CoinsNowDiff and ResourcesDiff 0.50: a coin or token in hand is
//     real but perishable/conditional spending power, worth less than
//     a banked VP. CoinsNow is only meaningful when both players are
//     observed at the same phase of a turn; a caller evaluating
//     mid-turn for the player to move will credit that player for
//     unspent coins, which calibration data must record consistently.
//   - ProvinceDiff 0.50 is a tempo bonus only: the province's 6 VP is
//     already in ScoreDiff, and this term additionally credits closing
//     the game, including the final-turn race position.
//   - TurnDiff -0.70: being a turn behind at equal score is close to
//     worth a point — the opponent has a full extra turn to convert
//     resources, and ties favor the lower TurnNumber. This also
//     encodes the usual first-player compensation before the second
//     player has moved.
//   - DistinctNamesDiff 0.10: a tie-breaker only.
//
// The combination is purely linear by design (see the package comment
// for why that buys exact antisymmetry); interactions — e.g. terminals
// being harmless with many villages, or score mattering more as piles
// empty — are left to calibration, which must preserve antisymmetry
// explicitly. Weights are expressed as the package-level weight*
// constants above the formula.
func Evaluate(p, o *core.Player, k *core.Kingdom) float64 {
	f, avgSize := extract(p, o, k)
	return f.ScoreDiff*weightScore +
		f.DeckCoinDiff*weightDeckCoin +
		f.DeckSizeDiff*weightDeckSize +
		f.ActionDensityDiff*avgSize*weightActionCard +
		f.TerminalDensityDiff*avgSize*weightTerminalCard +
		f.AvgCardCostDiff*weightAvgCardCost +
		f.CoinsNowDiff*weightCoinsNow +
		f.ResourcesDiff*weightResources +
		f.ProvinceDiff*weightProvince +
		f.TurnDiff*weightTurn +
		f.DistinctNamesDiff*weightDistinctNames
}

// WinProb maps an Evaluate result to a win probability for the player
// being evaluated, via the logistic squash
//
//	1 / (1 + exp(-eval/WinProbScale))
//
// It is strictly increasing, maps 0 to 0.5, and satisfies
// WinProb(-x) == 1-WinProb(x). Extremely large magnitudes saturate to
// exactly 0 or 1 rather than overflowing exp. With calibrated weights
// WinProbScale=1.0, so WinProb(eval) is the fitted win probability.
func WinProb(eval float64) float64 {
	if eval >= 0 {
		return 1 / (1 + math.Exp(-eval/WinProbScale))
	}
	e := math.Exp(eval / WinProbScale)
	return e / (1 + e)
}
