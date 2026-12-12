package core

// Trigger-hook dispatch helpers (Phase-2 mechanics foundation).
//
// Re-entrancy policy: Kingdom.hookDepth is incremented while an
// OnGainEffect, OnTrashEffect, or OnBuyEffect hook is firing for that
// kingdom. While hookDepth > 0, nested invocations of those three hooks are
// skipped (the underlying gain/trash/buy still happens; only the hook is
// suppressed), so a hook that gains/trashes/buys cannot recurse. Other
// hooks (OnDiscardEffect, CleanupEffect, DurationEffect, ReserveEffect)
// do not set the guard. See docs/mechanics-hooks.md.
//
// Wave 3: the observer Watch* hooks (observers.go) share the same
// guard — they increment hookDepth while firing and skip nested
// On*/Watch* firings the same way.

// fireOnGain invokes cardID's OnGainEffect once per copy (n), guarded by
// k.hookDepth. Unknown/unregistered IDs are skipped without panicking.
func fireOnGain(k *Kingdom, owner, opponent *Player, cardID string, n int) {
	if k == nil || k.hookDepth > 0 || n <= 0 {
		return
	}
	if !IsCard(cardID) {
		return
	}
	fn := MustCard(cardID).OnGainEffect
	if fn == nil {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	for i := 0; i < n; i++ {
		fn(owner, opponent, k)
	}
}

// fireOnTrash invokes cardID's OnTrashEffect once per copy (n), guarded by
// k.hookDepth. Unknown/unregistered IDs are skipped without panicking.
func fireOnTrash(k *Kingdom, owner, opponent *Player, cardID string, n int) {
	if k == nil || k.hookDepth > 0 || n <= 0 {
		return
	}
	if !IsCard(cardID) {
		return
	}
	fn := MustCard(cardID).OnTrashEffect
	if fn == nil {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	for i := 0; i < n; i++ {
		fn(owner, opponent, k)
	}
}

// fireOnBuy invokes cardID's OnBuyEffect once, guarded by k.hookDepth.
// boughtID is the ID that was bought (the card's own ID today).
func fireOnBuy(k *Kingdom, owner, opponent *Player, cardID, boughtID string) {
	if k == nil || k.hookDepth > 0 {
		return
	}
	if !IsCard(cardID) {
		return
	}
	fn := MustCard(cardID).OnBuyEffect
	if fn == nil {
		return
	}
	k.hookDepth++
	defer func() { k.hookDepth-- }()
	fn(owner, opponent, k, boughtID)
}

// fireOnDiscard invokes cardID's OnDiscardEffect once per copy (n). It is
// not guarded by hookDepth: discard helpers often have no kingdom at all
// (k may be nil, and is passed through to the hook as-is). Unknown IDs are
// skipped without panicking.
func fireOnDiscard(k *Kingdom, owner, opponent *Player, cardID string, n int) {
	if n <= 0 {
		return
	}
	if !IsCard(cardID) {
		return
	}
	fn := MustCard(cardID).OnDiscardEffect
	if fn == nil {
		return
	}
	for i := 0; i < n; i++ {
		fn(owner, opponent, k)
	}
}
