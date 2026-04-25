package core

type ActionEffect func(owner, opponent *Player, kingdom *Kingdom)
type TreasureEffect func(owner *Player, quantity int)
type PointsEffect func(owner *Player) int

type Card struct {
	ID           string
	Name         string
	Cost         int
	Type         CardType
	Types        []CardType
	Coin         int
	PlayAction   ActionEffect
	PlayTreasure TreasureEffect
	Points       PointsEffect
}

func (c *Card) HasType(t CardType) bool {
	if len(c.Types) > 0 {
		for _, ct := range c.Types {
			if ct == t {
				return true
			}
		}
		return false
	}
	return c.Type == t
}
