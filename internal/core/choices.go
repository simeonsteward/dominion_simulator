package core

// Wave-5 choice policy: mechanics enumerate the legal choices, the
// strategy (PlayerPriorities) decides among them, and the engine
// provides a reasonable default where no strategy entry exists. Card
// effects call MayDo / ChooseMode / ChooseAmount with a default instead
// of hardcoding a heuristic; the defaults below preserve the behaviour
// cards had before Wave 5 when the new priority lists are nil.

// ModeChoice is a strategy override for a card's mode choice: when its
// Condition holds, Mode is the chosen mode string for CardID.
type ModeChoice struct {
	CardCondition
	Mode string
}

// AmountChoice is a strategy override for a card's amount choice: when
// its Condition holds, Amount is the chosen count for CardID (callers
// clamp it to their legal range).
type AmountChoice struct {
	CardCondition
	Amount int
}

// choiceCondition evaluates one priority entry's Condition. A nil
// Condition counts as true (the same convention as the landscape buy
// path in PurchasePhase), so an entry listed without a condition is an
// unconditional override.
func choiceCondition(cond CompiledCondition, p, opponent *Player, kingdom *Kingdom) bool {
	if cond == nil {
		return true
	}
	return cond(p, opponent, kingdom)
}

func clampAmount(amount, max int) int {
	if max < 0 {
		max = 0
	}
	if amount < 0 {
		return 0
	}
	if amount > max {
		return max
	}
	return amount
}

// MayDo reports whether cardID's optional ("may") effect should be taken.
// The FIRST MayPriority entry naming cardID decides: its Condition
// result is returned whatever it is, so a deny rule is an entry whose
// condition is false in the states where you refuse (an allow rule is
// an entry whose condition is true in the states where you accept).
// With no entry for cardID — including a nil Priorities — defaultAllow
// is returned.
func (p *Player) MayDo(cardID string, opponent *Player, kingdom *Kingdom, defaultAllow bool) bool {
	if p == nil || p.Priorities == nil {
		return defaultAllow
	}
	for _, entry := range p.Priorities.MayPriority {
		if entry.CardID == cardID {
			return choiceCondition(entry.Condition, p, opponent, kingdom)
		}
	}
	return defaultAllow
}

// ChooseMode returns the strategy-chosen mode for cardID: the Mode of
// the first ModePriority entry naming cardID whose Condition is true.
// With no matching entry, defaultMode is returned.
func (p *Player) ChooseMode(cardID string, opponent *Player, kingdom *Kingdom, defaultMode string) string {
	if p == nil || p.Priorities == nil {
		return defaultMode
	}
	for _, entry := range p.Priorities.ModePriority {
		if entry.CardID == cardID && choiceCondition(entry.Condition, p, opponent, kingdom) {
			return entry.Mode
		}
	}
	return defaultMode
}

// ChooseAmount returns the strategy-chosen amount for cardID: the
// Amount of the first AmountPriority entry naming cardID whose
// Condition is true, clamped to [0, max]. With no matching entry,
// defaultAmount clamped to [0, max] is returned.
func (p *Player) ChooseAmount(cardID string, opponent *Player, kingdom *Kingdom, max int, defaultAmount int) int {
	if p == nil || p.Priorities == nil {
		return clampAmount(defaultAmount, max)
	}
	for _, entry := range p.Priorities.AmountPriority {
		if entry.CardID == cardID && choiceCondition(entry.Condition, p, opponent, kingdom) {
			return clampAmount(entry.Amount, max)
		}
	}
	return clampAmount(defaultAmount, max)
}

// TrashPickIsExplicit reports whether cardID is the trash pick the
// strategy explicitly ranks first, as opposed to a fallback pick.
// It replicates chooseTrashFromHand's resolution order for
// beneficial=true (BeneficialTrashPriority, falling back to
// TrashPriority when the beneficial list is empty): the first entry
// with a copy in hand and a true Condition decides, and the result is
// whether that entry names cardID. It returns false when no entry
// matches (the fallback weakest-card pick), when a different card's
// entry matches first, and for nil Priorities.
func (p *Player) TrashPickIsExplicit(cardID string, opponent *Player, kingdom *Kingdom) bool {
	if p == nil || p.Priorities == nil {
		return false
	}
	ordered := p.Priorities.BeneficialTrashPriority
	if len(ordered) == 0 {
		ordered = p.Priorities.TrashPriority
	}
	for _, entry := range ordered {
		if p.Hand[entry.CardID] > 0 && choiceCondition(entry.Condition, p, opponent, kingdom) {
			return entry.CardID == cardID
		}
	}
	return false
}
