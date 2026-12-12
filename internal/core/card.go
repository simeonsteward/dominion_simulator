package core

import mapset "github.com/deckarep/golang-set/v2"

type ActionEffect func(owner, opponent *Player, kingdom *Kingdom)
type TreasureEffect func(owner *Player, quantity int)
type PointsEffect func(owner *Player) int

type Card struct {
	ID           string
	Name         string
	Cost         int
	PotionCost   int
	DebtCost     int
	Types        mapset.Set[CardType]
	Coin         int
	PlayAction   ActionEffect
	PlayTreasure TreasureEffect
	Points       PointsEffect
	// PlayTreasureFull, if set, is preferred over PlayTreasure by
	// PlayTreasureFromHand / PlayTreasures. It receives the opponent and
	// kingdom when the caller has them (PlayTreasures path); direct
	// PlayTreasureFromHand calls pass nil for both, so implementations must
	// nil-check opponent/kingdom.
	PlayTreasureFull func(owner, opponent *Player, kingdom *Kingdom, quantity int)
	// OverpayEffect is called when the card is bought via PurchasePhase with
	// coins left over after paying the base cost. Heuristic: PurchasePhase
	// spends ALL remaining coins as the overpayment (see player.go).
	OverpayEffect func(owner, opponent *Player, kingdom *Kingdom, overpaid int)
	// OnTrashEffect is called once per copy trashed via TrashCardFromHand,
	// after the trash succeeds. Direct kingdom.AddTrash calls in card files
	// do NOT fire it. Opponent is nil for standalone TrashCardFromHand
	// calls (nil-check it).
	OnTrashEffect func(owner, opponent *Player, kingdom *Kingdom)
	// OnGainEffect is called once per copy after a successful
	// Gain/GainToHand/GainToTopDeck/GainToExile. Opponent is nil where the
	// gain helper has no opponent (standalone Gain* calls pass nil; buys in
	// PurchasePhase pass the real opponent). Direct addToDiscard calls do
	// NOT fire it. Guarded by Kingdom.hookDepth (non-reentrant).
	OnGainEffect func(owner, opponent *Player, kingdom *Kingdom)
	// OnBuyEffect is called from PurchasePhase after the buy's gain and
	// OverpayEffect. boughtID is the bought card's ID. Guarded by
	// Kingdom.hookDepth (non-reentrant).
	OnBuyEffect func(owner, opponent *Player, kingdom *Kingdom, boughtID string)
	// OnDiscardEffect is called once per copy discarded via
	// DiscardCardFromHand / DiscardHand. Those helpers have no
	// opponent/kingdom parameters, so both are nil there (nil-check them);
	// discardDownTo threads the real opponent/kingdom through. Cleanup's
	// automatic hand/in-play discard does NOT fire it (CleanupEffect covers
	// in-play cards instead).
	OnDiscardEffect func(owner, opponent *Player, kingdom *Kingdom)
	// CleanupEffect is called in Cleanup, after the traveller exchange and
	// before cards in play are discarded, once per discarded copy in play
	// (copies kept by DurationMat are skipped). Direct Cleanup() calls pass
	// nil opponent/kingdom; Turn passes the real ones. Wave 3: CleanupEffects
	// run before GainedThisTurn/BoughtThisTurn are reset (so both are intact
	// inside the hook), and they may move their own copy out of CardsInPlay
	// (topdeck/exile/trash/return-to-pile): the discard built afterwards
	// comes from the LIVE CardsInPlay, so a copy removed here is not also
	// discarded (Scheme/Island/Mining Village pattern). See cleanup in
	// player.go and docs/mechanics-hooks.md.
	CleanupEffect func(owner, opponent *Player, kingdom *Kingdom)
	// WatchGainEffect is an OBSERVER hook (Wave 3): it fires when any player
	// gains a card via a central gain path, for watchers found in the
	// owner's/ou opponent's zones (CardsInPlay, DurationMat, TavernMat,
	// Hand, owned Projects, shared landscapes; see observers.go).
	// owner is the WATCHER (the player who owns the watching card/project),
	// other is the player who gained (gainedID). For self-watches
	// owner == other. Guarded by Kingdom.hookDepth (non-reentrant).
	WatchGainEffect func(owner, other *Player, kingdom *Kingdom, gainedID string)
	// WatchTrashEffect is the trash observer counterpart of WatchGainEffect
	// (central trashCardFromHand path only; direct kingdom.AddTrash calls
	// in card files do not fire it).
	WatchTrashEffect func(owner, other *Player, kingdom *Kingdom, trashedID string)
	// WatchBuyEffect is the buy observer counterpart: fires from
	// PurchasePhase after the bought card's OnBuyEffect, for watchers in
	// either player's zones (e.g. an opponent's DurationMat Swamp Hag).
	WatchBuyEffect func(owner, other *Player, kingdom *Kingdom, boughtID string)
	// TurnStartEffect is called at Turn start (after DurationEffects,
	// before the Action phase) for owned Projects carrying it and for
	// ACTIVATED prophecies (see landscapes.go). Prophecies are global:
	// an activated prophecy's TurnStartEffect runs on every player's
	// turn start with that player as owner.
	TurnStartEffect func(owner, opponent *Player, kingdom *Kingdom)
	// EndOfBuyEffect is called at the end of PurchasePhase for owned
	// Projects carrying it (Wine Merchant's Reserve counterpart is
	// CallReserve("end_of_buy"); see player.go).
	EndOfBuyEffect func(owner, opponent *Player, kingdom *Kingdom)
	// OnShuffleEffect is called in shuffle() (after the merge, shuffle,
	// and Shadow partition) for each owned Project carrying it (Star
	// Chart pattern). shuffle() has no opponent/kingdom parameters, so
	// opponent is nil and kingdom is the player's lastKingdom recorded
	// at Turn start (may be nil outside Turn-driven play).
	OnShuffleEffect func(owner, opponent *Player, kingdom *Kingdom)
	// FavorEffect is called when a favor is spent on this ally landscape
	// in PurchasePhase (PlayerPriorities.SpendFavors; one favor per ally
	// per PurchasePhase — heuristic, per-ally costs deferred).
	FavorEffect func(owner, opponent *Player, kingdom *Kingdom)
	// DurationEffect is called at the start of the owner's Turn, once per
	// DurationMat entry, after NextTurn*/Villagers are applied and before
	// the Action phase. Effects may modify DurationMat (including removing
	// their own entry); iteration uses a snapshot.
	DurationEffect func(owner, opponent *Player, kingdom *Kingdom)
	// ReserveEffect is called via CallReserve with a trigger string
	// ("turn_start" at Turn start, "after_action" after a successful action
	// play). Implementations typically remove their own copy from
	// TavernMat; CallReserve does not auto-remove.
	ReserveEffect func(owner, opponent *Player, kingdom *Kingdom, trigger string)
	// EventEffect is called once when the event is bought in
	// PurchasePhase (see player.go). Events are landscape cards (never
	// supply piles, never gained): buying one costs 1 Buy and its raw
	// Cost in coins, and does not append to BoughtThisTurn/GainedThisTurn.
	EventEffect func(owner, opponent *Player, kingdom *Kingdom)
	// ProjectEffect is called once when the project is bought in
	// PurchasePhase. Most of a project's ongoing part is not called
	// per-event; other effects/hooks check ownership via
	// Player.HasProject instead.
	ProjectEffect func(owner, opponent *Player, kingdom *Kingdom)
	// LandmarkScore is the end-game VP this landmark is worth. It is
	// summed by Player.LandmarkVP over the kingdom's landscapes and
	// included by Player.VPWithKingdom (used by RunGame); nil means 0.
	LandmarkScore func(owner, opponent *Player, kingdom *Kingdom) int
	// ProphecyEffect is called once when the prophecy is activated
	// (see Player.AdvanceSun): when a player's SunTokens first reach
	// SunCost, the prophecy is recorded in Kingdom.ActivatedProphecies
	// and this fires exactly once per kingdom.
	ProphecyEffect func(owner, opponent *Player, kingdom *Kingdom)
	// SunCost is the number of sun tokens needed to activate this
	// Prophecy (see Player.AdvanceSun). 0 for non-prophecies (and a
	// SunCost of 0 never activates via AdvanceSun).
	SunCost int
	// WayEffect is a Way's alternative play mode for an action card:
	// PlayViaWay calls it with the action card's ID. Mechanism only:
	// ActionPhase integration is deferred to the plug-in phase, and
	// PlayViaWay does not consume an Action itself (the caller manages
	// Actions; see landscapes.go).
	WayEffect func(owner, opponent *Player, kingdom *Kingdom, actionID string)
}

func (c *Card) HasType(t CardType) bool {
	if c.Types == nil {
		return false
	}
	return c.Types.Contains(t)
}

func cardTypes(types ...CardType) mapset.Set[CardType] {
	return mapset.NewThreadUnsafeSet[CardType](types...)
}
