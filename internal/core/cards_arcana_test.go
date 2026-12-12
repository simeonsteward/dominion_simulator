package core

import "testing"

// Arcana had no wiki/rulebook-verified cards as of 2026-12-11 (see
// cards_arcana.go), so nothing Arcana may be registered yet. The IDs
// below are a sample of the unverified, fan-proposed German names from
// the 2026-06-06 forum leak summary; they must remain absent until a
// verified English card list exists.
func TestArcanaNoUnverifiedCardsRegistered(t *testing.T) {
	if !IsCard("copper") {
		t.Fatal("expected base supply cards to be registered")
	}
	for _, id := range []string{"laborratten", "siedlung", "juwelier", "vermessung", "burgdorf", "konservatorium", "gedankenkunst"} {
		if IsCard(id) {
			t.Fatalf("unverified Arcana card %q must not be registered", id)
		}
	}
}
