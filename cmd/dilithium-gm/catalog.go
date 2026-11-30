package main

// DLT base units: 1 DLT = 100_000_000 base units

const DLTUnit = int64(100_000_000)

// Hull defines a ship class.
type Hull struct {
	ID   string
	Name string
	ATK  int
	DEF  int
	SPD  int
	SCAN int
	Cost int64 // DLT base units
}

// Module is a ship equipment piece.
type Module struct {
	ID   string
	Name string
	Slot string // "weapon" | "shield" | "engine" | "sensor"
	ATK  int
	DEF  int
	SPD  int
	SCAN int
	Cost int64
}

// CrewCard is a hireable crew member type.
type CrewCard struct {
	ID   string
	Name string
	Role string // "tactical" | "engineer" | "pilot" | "science"
	ATK  int
	DEF  int
	SPD  int
	SCAN int
	Cost int64
}

var Hulls = map[string]Hull{
	"SCOUT": {
		ID: "SCOUT", Name: "Scout",
		ATK: 40, DEF: 30, SPD: 90, SCAN: 80,
		Cost: 50 * DLTUnit,
	},
	"FRIGATE": {
		ID: "FRIGATE", Name: "Frigate",
		ATK: 60, DEF: 60, SPD: 70, SCAN: 60,
		Cost: 150 * DLTUnit,
	},
	"CRUISER": {
		ID: "CRUISER", Name: "Cruiser",
		ATK: 80, DEF: 90, SPD: 50, SCAN: 70,
		Cost: 300 * DLTUnit,
	},
	"BATTLESHIP": {
		ID: "BATTLESHIP", Name: "Battleship",
		ATK: 120, DEF: 130, SPD: 30, SCAN: 50,
		Cost: 600 * DLTUnit,
	},
}

var Modules = map[string]Module{
	// Weapons
	"PHASER_I":   {ID: "PHASER_I", Name: "Phaser Bank I", Slot: "weapon", ATK: 10, Cost: 50 * DLTUnit},
	"PHASER_II":  {ID: "PHASER_II", Name: "Phaser Bank II", Slot: "weapon", ATK: 25, Cost: 120 * DLTUnit},
	"TORPEDO":    {ID: "TORPEDO", Name: "Photon Torpedoes", Slot: "weapon", ATK: 40, Cost: 200 * DLTUnit},
	// Shields
	"DEFLECTOR_I":    {ID: "DEFLECTOR_I", Name: "Deflector Shield I", Slot: "shield", DEF: 15, Cost: 50 * DLTUnit},
	"METAPHASIC_I":   {ID: "METAPHASIC_I", Name: "Metaphasic Shield", Slot: "shield", DEF: 30, Cost: 120 * DLTUnit},
	"REGENERATIVE":   {ID: "REGENERATIVE", Name: "Regenerative Shield", Slot: "shield", DEF: 50, Cost: 200 * DLTUnit},
	// Engines
	"IMPULSE":    {ID: "IMPULSE", Name: "Impulse Drive", Slot: "engine", SPD: 10, Cost: 50 * DLTUnit},
	"WARP_II":    {ID: "WARP_II", Name: "Warp Core Mk2", Slot: "engine", SPD: 25, Cost: 120 * DLTUnit},
	"SLIPSTREAM": {ID: "SLIPSTREAM", Name: "Quantum Slipstream", Slot: "engine", SPD: 40, Cost: 200 * DLTUnit},
	// Sensors
	"SHORT_RANGE": {ID: "SHORT_RANGE", Name: "Short Range Array", Slot: "sensor", SCAN: 10, Cost: 50 * DLTUnit},
	"LONG_RANGE":  {ID: "LONG_RANGE", Name: "Long Range Array", Slot: "sensor", SCAN: 25, Cost: 120 * DLTUnit},
	"ASTROMETRIC": {ID: "ASTROMETRIC", Name: "Astrometric Suite", Slot: "sensor", SCAN: 40, Cost: 200 * DLTUnit},
}

var CrewCards = map[string]CrewCard{
	"TACTICAL": {ID: "TACTICAL", Name: "Tactical Officer", Role: "tactical", ATK: 15, Cost: 80 * DLTUnit},
	"ENGINEER": {ID: "ENGINEER", Name: "Chief Engineer", Role: "engineer", DEF: 15, Cost: 80 * DLTUnit},
	"PILOT":    {ID: "PILOT", Name: "Helmsman", Role: "pilot", SPD: 15, Cost: 80 * DLTUnit},
	"SCIENCE":  {ID: "SCIENCE", Name: "Science Officer", Role: "science", SCAN: 15, Cost: 80 * DLTUnit},
}

const (
	ClaimCost         = int64(50 * DLTUnit)  // stake to claim a sector
	BuildCostPerLevel = int64(100 * DLTUnit) // per outpost level
	AttackWager       = int64(10 * DLTUnit)  // cost to initiate attack
	AllianceCost      = int64(25 * DLTUnit)  // cost to create an alliance
	MaxCrew           = 3
	MaxOutpostLevel   = 5
	GalaxySize        = 30
	RewardFee         = int64(10000) // tx fee for GM reward sends
)
