package main

import (
	"fmt"
	"strconv"
	"time"
)

// weekNum returns the ISO week number for the given time.
func weekNum(t time.Time) int {
	_, w := t.ISOWeek()
	return w
}

// CheckAndRunEpoch closes the current epoch and starts a new one if a week boundary has passed.
func CheckAndRunEpoch(db *Database, gm *GMWallet) {
	now := time.Now().UTC()
	current, err := db.GetCurrentEpoch()
	if err != nil {
		fmt.Printf("[EPOCH] Error fetching current epoch: %v\n", err)
		return
	}

	thisWeek := weekNum(now)

	// No epoch yet — start one.
	if current == nil {
		fmt.Printf("[EPOCH] Initializing epoch week %d\n", thisWeek)
		db.CreateEpoch(thisWeek, now.Unix(), 0)
		return
	}

	// Still in the same week — nothing to do.
	if current.WeekNum == thisWeek {
		return
	}

	// Week has rolled over — close the old epoch and pay out.
	fmt.Printf("[EPOCH] Week %d ended → resolving...\n", current.WeekNum)
	resolveEpoch(db, gm, current.WeekNum)

	// Start new epoch.
	db.CreateEpoch(thisWeek, now.Unix(), 0)
	fmt.Printf("[EPOCH] New epoch week %d started.\n", thisWeek)
}

func resolveEpoch(db *Database, gm *GMWallet, weekNum int) {
	// Find top alliance by sector count.
	counts, err := db.AllianceSectorCounts()
	if err != nil || len(counts) == 0 {
		fmt.Println("[EPOCH] No alliances with sectors — no payout.")
		db.CloseEpoch(weekNum, "", "")
		return
	}

	// Find winner.
	winnerAlliance := ""
	topCount := 0
	for name, cnt := range counts {
		if cnt > topCount {
			topCount = cnt
			winnerAlliance = name
		}
	}

	// Get GM treasury balance from meta.
	balStr, _ := db.GetMeta("gm_treasury")
	treasury, _ := strconv.ParseInt(balStr, 10, 64)
	pot := treasury / 2 // 50% payout

	fmt.Printf("[EPOCH] Winner: %s with %d sectors. Pot: %d base units\n", winnerAlliance, topCount, pot)

	// Pay each member proportional to their sector contribution.
	members, err := db.GetAllianceMembers(winnerAlliance)
	if err != nil || len(members) == 0 {
		fmt.Println("[EPOCH] No members found.")
		db.CloseEpoch(weekNum, "", winnerAlliance)
		return
	}

	totalSectors := 0
	memberSectors := map[string]int{}
	for _, m := range members {
		cnt := db.PlayerSectorCount(m)
		memberSectors[m] = cnt
		totalSectors += cnt
	}

	winnerAddr := ""
	bestSectors := 0
	for _, m := range members {
		if memberSectors[m] > bestSectors {
			bestSectors = memberSectors[m]
			winnerAddr = m
		}
	}

	if pot > 0 && totalSectors > 0 && gm != nil {
		for _, m := range members {
			share := pot * int64(memberSectors[m]) / int64(totalSectors)
			if share <= 0 {
				continue
			}
			if err := gm.SendDLT(m, share); err != nil {
				fmt.Printf("[EPOCH] Failed to send %d to %s: %v\n", share, m, err)
			} else {
				fmt.Printf("[EPOCH] Sent %d to %s\n", share, m)
			}
		}
		remaining := treasury - pot
		if remaining < 0 {
			remaining = 0
		}
		db.SetMeta("gm_treasury", strconv.FormatInt(remaining, 10))
	}

	db.CloseEpoch(weekNum, winnerAddr, winnerAlliance)
	fmt.Printf("[EPOCH] Epoch %d resolved. Winner alliance: %s\n", weekNum, winnerAlliance)
}
