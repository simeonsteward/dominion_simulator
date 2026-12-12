package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func always() CompiledCondition {
	return func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
}

func TestRunGameDeterministic(t *testing.T) {
	action := []CardCondition{{CardID: "smithy", Condition: always()}}
	treasure := []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "silver", Condition: always()}, {CardID: "copper", Condition: always()}}
	trash := []CardCondition{{CardID: "estate", Condition: always()}, {CardID: "copper", Condition: always()}}
	p1 := &PlayerPriorities{Name: "p1", BuyPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "province", Condition: always()}}, ActionPlayPriority: action, TreasurePlayPriority: treasure, TrashPriority: trash}
	p2 := &PlayerPriorities{Name: "p2", BuyPriority: []CardCondition{{CardID: "province", Condition: always()}, {CardID: "silver", Condition: always()}}, ActionPlayPriority: action, TreasurePlayPriority: treasure, TrashPriority: trash}
	r1, err := RunGame(100, true, p1, p2)
	require.NoError(t, err)
	r2, err := RunGame(100, true, p1, p2)
	require.NoError(t, err)
	require.Equal(t, r1, r2)
}
