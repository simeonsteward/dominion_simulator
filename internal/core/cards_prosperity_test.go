package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestColonyScoresTen(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["colony"] = 1
	require.Equal(t, p.VP(), 10)
}

func TestMonumentAddsVPTokens(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("monument").PlayAction(p, o, k)
	require.Equal(t, p.VPTokens, 1)
	require.Equal(t, p.Coins, 2)
	require.Equal(t, p.VP(), 1)
}

func TestWorkersVillageBonuses(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("workers_village").PlayAction(p, o, k)
	require.Equal(t, p.Actions, 2)
	require.Equal(t, p.Buys, 1)
}
