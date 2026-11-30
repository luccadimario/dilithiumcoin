package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Transaction mirrors the node's explorer response for a single tx.
type Transaction struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Data      string `json:"data"`
	Signature string `json:"signature"`
	Amount    int64  `json:"amount"`
}

// ProcessTransaction parses and executes a FRONTIER: command.
func ProcessTransaction(tx Transaction, db *Database, gm *GMWallet) {
	if !strings.HasPrefix(tx.Data, "FRONTIER:") {
		return
	}
	if db.TxProcessed(tx.Signature) {
		return
	}

	parts := strings.Split(tx.Data, ":")
	if len(parts) < 2 {
		return
	}
	cmd := parts[1]

	fmt.Printf("[GAME] %s → %s (%s)\n", tx.From[:min(8, len(tx.From))], cmd, tx.Data)

	var eventType, eventTarget, eventData string
	var err error

	switch cmd {
	case "REGISTER":
		eventType, eventTarget, eventData, err = cmdRegister(tx, parts, db)
	case "BUY":
		eventType, eventTarget, eventData, err = cmdBuy(tx, parts, db)
	case "HIRE":
		eventType, eventTarget, eventData, err = cmdHire(tx, parts, db)
	case "CLAIM":
		eventType, eventTarget, eventData, err = cmdClaim(tx, parts, db)
	case "BUILD":
		eventType, eventTarget, eventData, err = cmdBuild(tx, parts, db)
	case "ATTACK":
		eventType, eventTarget, eventData, err = cmdAttack(tx, parts, db, gm)
	case "ALLIANCE_CREATE":
		eventType, eventTarget, eventData, err = cmdAllianceCreate(tx, parts, db)
	case "ALLIANCE_JOIN":
		eventType, eventTarget, eventData, err = cmdAllianceJoin(tx, parts, db)
	case "ALLIANCE_DEPOSIT":
		eventType, eventTarget, eventData, err = cmdAllianceDeposit(tx, db)
	default:
		fmt.Printf("[GAME] Unknown command: %s\n", cmd)
		return
	}

	if err != nil {
		fmt.Printf("[GAME] Command %s failed: %v\n", cmd, err)
		// Still mark as processed to prevent replay.
		db.InsertEvent("ERROR", tx.From, eventTarget, err.Error(), tx.Signature)
		return
	}

	// Accumulate GM treasury (everything sent to GM address stays unless paid out).
	addToTreasury(tx.Amount, db)

	db.InsertEvent(eventType, tx.From, eventTarget, eventData, tx.Signature)
	fmt.Printf("[GAME] OK: %s → %s %s\n", eventType, eventTarget, eventData)
}

func addToTreasury(amount int64, db *Database) {
	val, _ := db.GetMeta("gm_treasury")
	current, _ := strconv.ParseInt(val, 10, 64)
	db.SetMeta("gm_treasury", strconv.FormatInt(current+amount, 10))
}

// --- Command handlers ---

func cmdRegister(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing hull class")
	}
	hullID := strings.ToUpper(parts[2])
	hull, ok := Hulls[hullID]
	if !ok {
		return "", "", "", fmt.Errorf("unknown hull: %s", hullID)
	}
	if tx.Amount < hull.Cost {
		return "", "", "", fmt.Errorf("insufficient payment: need %d got %d", hull.Cost, tx.Amount)
	}
	// Idempotent — if already registered just update hull.
	existing, _ := db.GetPlayer(tx.From)
	shipName := "USS Dilithium"
	if existing != nil {
		shipName = existing.ShipName
	}
	if err := db.RegisterPlayer(tx.From, hullID, shipName); err != nil {
		return "", "", "", err
	}
	return "REGISTER", tx.From, hullID, nil
}

func cmdBuy(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	// FRONTIER:BUY:{slot}:{module_id}
	if len(parts) < 4 {
		return "", "", "", fmt.Errorf("missing slot or module")
	}
	slot := strings.ToLower(parts[2])
	moduleID := strings.ToUpper(parts[3])

	validSlots := map[string]bool{"weapon": true, "shield": true, "engine": true, "sensor": true}
	if !validSlots[slot] {
		return "", "", "", fmt.Errorf("invalid slot: %s", slot)
	}
	mod, ok := Modules[moduleID]
	if !ok {
		return "", "", "", fmt.Errorf("unknown module: %s", moduleID)
	}
	if mod.Slot != slot {
		return "", "", "", fmt.Errorf("module %s goes in %s slot, not %s", moduleID, mod.Slot, slot)
	}
	if tx.Amount < mod.Cost {
		return "", "", "", fmt.Errorf("insufficient payment")
	}
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	if err := db.UpdatePlayerSlot(tx.From, slot, moduleID); err != nil {
		return "", "", "", err
	}
	return "BUY_MODULE", fmt.Sprintf("%s:%s", slot, moduleID), mod.Name, nil
}

func cmdHire(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing crew ID")
	}
	crewID := strings.ToUpper(parts[2])
	crew, ok := CrewCards[crewID]
	if !ok {
		return "", "", "", fmt.Errorf("unknown crew: %s", crewID)
	}
	if tx.Amount < crew.Cost {
		return "", "", "", fmt.Errorf("insufficient payment")
	}
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	if err := db.AddCrew(tx.From, crewID); err != nil {
		return "", "", "", err
	}
	return "HIRE_CREW", crewID, crew.Name, nil
}

func cmdClaim(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing coordinates")
	}
	x, y, err := parseCoords(parts[2])
	if err != nil {
		return "", "", "", err
	}
	if tx.Amount < ClaimCost {
		return "", "", "", fmt.Errorf("insufficient stake: need %d", ClaimCost)
	}
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	existing, _ := db.GetSector(x, y)
	if existing != nil && existing.OwnerAddress != "" {
		return "", "", "", fmt.Errorf("sector %d,%d already claimed by %s", x, y, existing.OwnerAddress[:8])
	}
	if err := db.ClaimSector(x, y, tx.From, ClaimCost); err != nil {
		return "", "", "", err
	}
	return "CLAIM", fmt.Sprintf("%d,%d", x, y), tx.From, nil
}

func cmdBuild(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing coordinates")
	}
	x, y, err := parseCoords(parts[2])
	if err != nil {
		return "", "", "", err
	}
	sector, _ := db.GetSector(x, y)
	if sector == nil || sector.OwnerAddress != tx.From {
		return "", "", "", fmt.Errorf("you don't own sector %d,%d", x, y)
	}
	buildCost := BuildCostPerLevel * int64(sector.OutpostLevel+1)
	if tx.Amount < buildCost {
		return "", "", "", fmt.Errorf("insufficient payment: need %d", buildCost)
	}
	newLevel, err := db.UpgradeOutpost(x, y)
	if err != nil {
		return "", "", "", err
	}
	return "BUILD", fmt.Sprintf("%d,%d", x, y), fmt.Sprintf("level %d", newLevel), nil
}

func cmdAttack(tx Transaction, parts []string, db *Database, gm *GMWallet) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing coordinates")
	}
	x, y, err := parseCoords(parts[2])
	if err != nil {
		return "", "", "", err
	}
	if tx.Amount < AttackWager {
		return "", "", "", fmt.Errorf("insufficient wager: need %d", AttackWager)
	}
	attacker, _ := db.GetPlayer(tx.From)
	if attacker == nil {
		return "", "", "", fmt.Errorf("attacker not registered")
	}
	sector, _ := db.GetSector(x, y)
	if sector == nil || sector.OwnerAddress == "" {
		return "", "", "", fmt.Errorf("sector %d,%d is unclaimed", x, y)
	}
	if sector.OwnerAddress == tx.From {
		return "", "", "", fmt.Errorf("can't attack your own sector")
	}
	defender, _ := db.GetPlayer(sector.OwnerAddress)
	if defender == nil {
		return "", "", "", fmt.Errorf("defender not found")
	}

	result := ResolveCombat(attacker, defender, sector)
	db.TouchSectorAttack(x, y)

	logStr := result.Log
	if result.AttackerWins {
		// Transfer sector to attacker, new stake = remaining staked_dlt - reward
		newStake := sector.StakedDLT - result.RewardDLT
		if newStake < 0 {
			newStake = 0
		}
		db.TransferSector(x, y, tx.From, newStake)
		if result.RewardDLT > 0 && gm != nil {
			if err := gm.SendDLT(tx.From, result.RewardDLT); err != nil {
				fmt.Printf("[COMBAT] Failed to send reward: %v\n", err)
			}
		}
		logStr = "WIN:" + logStr
	} else {
		logStr = "LOSE:" + logStr
	}

	return "ATTACK", fmt.Sprintf("%d,%d", x, y), logStr, nil
}

func cmdAllianceCreate(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing alliance name")
	}
	if tx.Amount < AllianceCost {
		return "", "", "", fmt.Errorf("insufficient payment: need %d", AllianceCost)
	}
	name := strings.TrimSpace(parts[2])
	if len(name) < 2 || len(name) > 30 {
		return "", "", "", fmt.Errorf("alliance name must be 2-30 chars")
	}
	if db.AllianceExists(name) {
		return "", "", "", fmt.Errorf("alliance '%s' already exists", name)
	}
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	if err := db.CreateAlliance(name, tx.From); err != nil {
		return "", "", "", err
	}
	return "ALLIANCE_CREATE", name, tx.From, nil
}

func cmdAllianceJoin(tx Transaction, parts []string, db *Database) (string, string, string, error) {
	if len(parts) < 3 {
		return "", "", "", fmt.Errorf("missing alliance name")
	}
	name := strings.TrimSpace(parts[2])
	if !db.AllianceExists(name) {
		return "", "", "", fmt.Errorf("alliance '%s' not found", name)
	}
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	if err := db.JoinAlliance(name, tx.From); err != nil {
		return "", "", "", err
	}
	return "ALLIANCE_JOIN", name, tx.From, nil
}

func cmdAllianceDeposit(tx Transaction, db *Database) (string, string, string, error) {
	p, _ := db.GetPlayer(tx.From)
	if p == nil {
		return "", "", "", fmt.Errorf("not registered")
	}
	if p.AllianceName == "" {
		return "", "", "", fmt.Errorf("not in an alliance")
	}
	// Move from GM treasury to alliance treasury.
	if err := db.AddToTreasury(p.AllianceName, tx.Amount); err != nil {
		return "", "", "", err
	}
	return "ALLIANCE_DEPOSIT", p.AllianceName, strconv.FormatInt(tx.Amount, 10), nil
}

// --- Helpers ---

func parseCoords(s string) (int, int, error) {
	s = strings.TrimSpace(s)
	idx := strings.Index(s, ",")
	if idx < 0 {
		return 0, 0, fmt.Errorf("invalid coordinates: %s", s)
	}
	x, err := strconv.Atoi(s[:idx])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid x: %s", s[:idx])
	}
	y, err := strconv.Atoi(s[idx+1:])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid y: %s", s[idx+1:])
	}
	if x < 0 || x >= GalaxySize || y < 0 || y >= GalaxySize {
		return 0, 0, fmt.Errorf("coordinates out of bounds: %d,%d (max %d)", x, y, GalaxySize-1)
	}
	return x, y, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
