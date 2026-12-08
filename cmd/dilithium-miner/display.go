package main

import (
	"fmt"
	"sync/atomic"
	"time"
)

// PrintStats displays final mining statistics
func (m *Miner) PrintStats() {
	elapsed := time.Since(m.startTime)
	blocks := atomic.LoadInt64(&m.blocksMined)
	hashes := atomic.LoadInt64(&m.totalHashes)
	earnings := atomic.LoadInt64(&m.earnings)

	fmt.Println()
	fmt.Println("========== MINING STATS ==========")
	fmt.Printf("Duration:      %s\n", elapsed.Round(time.Second))
	fmt.Printf("Blocks Mined:  %d\n", blocks)
	fmt.Printf("Total Hashes:  %d\n", hashes)
	if elapsed.Seconds() > 0 {
		fmt.Printf("Avg Hashrate:  %.0f H/s\n", float64(hashes)/elapsed.Seconds())
	}
	fmt.Printf("Earnings:      %s DLT\n", FormatDLT(earnings))
	fmt.Println("==================================")
}

// reportLoop prints the hashrate once a minute, with the average time this
// miner alone would need to find a block at the current difficulty, so a
// slow machine on a hard block doesn't look stuck.
func (m *Miner) reportLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	last := atomic.LoadInt64(&m.totalHashes)
	lastT := time.Now()
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			cur := atomic.LoadInt64(&m.totalHashes)
			rate := float64(cur-last) / now.Sub(lastT).Seconds()
			last, lastT = cur, now
			if rate <= 0 {
				continue
			}
			line := fmt.Sprintf("Hashrate: %s", formatHashrate(rate))
			if bits := atomic.LoadInt64(&m.curBits); bits > 0 {
				expected := time.Duration(float64(uint64(1)<<uint(bits)) / rate * float64(time.Second))
				line += fmt.Sprintf(" | difficulty %d bits | this miner alone: ~%s per block on average", bits, formatWait(expected))
			}
			fmt.Println(line)
		}
	}
}

func formatHashrate(h float64) string {
	switch {
	case h >= 1e9:
		return fmt.Sprintf("%.2f GH/s", h/1e9)
	case h >= 1e6:
		return fmt.Sprintf("%.2f MH/s", h/1e6)
	case h >= 1e3:
		return fmt.Sprintf("%.2f kH/s", h/1e3)
	}
	return fmt.Sprintf("%.0f H/s", h)
}

func formatWait(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%.1f days", d.Hours()/24)
	case d >= time.Hour:
		return fmt.Sprintf("%.1f hours", d.Hours())
	case d >= time.Minute:
		return fmt.Sprintf("%.0f minutes", d.Minutes())
	}
	return fmt.Sprintf("%.0f seconds", d.Seconds())
}
