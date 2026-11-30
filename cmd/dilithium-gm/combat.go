package main

import (
	"fmt"
	"math/rand"
)

type CombatResult struct {
	AttackerPower int
	DefenderPower int
	AttackerWins  bool
	RewardDLT     int64  // paid to winner
	Log           string
}

func ResolveCombat(attacker, defender *Player, sector *Sector) CombatResult {
	aATK, _, _, _ := attacker.ComputeStats()
	_, dDEF, _, _ := defender.ComputeStats()

	outpostBonus := sector.OutpostLevel * 20

	attackerPower := aATK + rand.Intn(21)
	defenderPower := dDEF + outpostBonus + rand.Intn(21)

	attackerWins := attackerPower > defenderPower
	reward := int64(0)
	if attackerWins {
		// Attacker gets 40% of the staked DLT
		reward = sector.StakedDLT * 40 / 100
	}

	log := fmt.Sprintf("ATK=%d vs DEF=%d+outpost(%d)=%d → ",
		attackerPower, dDEF, outpostBonus, defenderPower)
	if attackerWins {
		log += fmt.Sprintf("%s wins! Reward: %d DLT base units", attacker.Address[:8], reward)
	} else {
		log += fmt.Sprintf("%s repels the attack!", defender.Address[:8])
	}

	return CombatResult{
		AttackerPower: attackerPower,
		DefenderPower: defenderPower,
		AttackerWins:  attackerWins,
		RewardDLT:     reward,
		Log:           log,
	}
}
