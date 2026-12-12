package core

type CardType string

const (
	CardTypeTreasure  CardType = "Treasure"
	CardTypeAction    CardType = "Action"
	CardTypeVictory   CardType = "Victory"
	CardTypeReaction  CardType = "Reaction"
	CardTypeAttack    CardType = "Attack"
	CardTypeDuration  CardType = "Duration"
	CardTypeNight     CardType = "Night"
	CardTypeReserve   CardType = "Reserve"
	CardTypeTraveller CardType = "Traveller"
	CardTypeLooter    CardType = "Looter"
	CardTypeKnight    CardType = "Knight"
	CardTypeRuins     CardType = "Ruins"
	CardTypeShelter   CardType = "Shelter"
	CardTypeFate      CardType = "Fate"
	CardTypeDoom      CardType = "Doom"
	CardTypeHeirloom  CardType = "Heirloom"
	CardTypeHorse     CardType = "Horse"
	CardTypeShadow    CardType = "Shadow"
	CardTypeOmen      CardType = "Omen"
	CardTypeCommand   CardType = "Command"
	CardTypeLoot      CardType = "Loot"
	CardTypeEvent     CardType = "Event"
	CardTypeProject   CardType = "Project"
	CardTypeLandmark  CardType = "Landmark"
	CardTypeWay       CardType = "Way"
	CardTypeProphecy  CardType = "Prophecy"
	CardTypeTrait     CardType = "Trait"
	CardTypeSpirit    CardType = "Spirit"
	CardTypeZombie    CardType = "Zombie"
	CardTypeCastle    CardType = "Castle"
)

type GameResult int

const (
	GameResultWin GameResult = iota
	GameResultTie
	GameResultLoss
)
