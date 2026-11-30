package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type Server struct {
	db        *Database
	gmAddress string
	port      int
	testMode  bool
}

func NewServer(db *Database, gmAddress string, port int, testMode bool) *Server {
	return &Server{db: db, gmAddress: gmAddress, port: port, testMode: testMode}
}

func (s *Server) Start() {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/gm-address", s.handleGMAddress)
	mux.HandleFunc("/api/galaxy", s.handleGalaxy)
	mux.HandleFunc("/api/player/", s.handlePlayer)
	mux.HandleFunc("/api/sector/", s.handleSector)
	mux.HandleFunc("/api/alliances", s.handleAlliances)
	mux.HandleFunc("/api/leaderboard", s.handleLeaderboard)
	mux.HandleFunc("/api/events", s.handleEvents)
	mux.HandleFunc("/api/catalog", s.handleCatalog)
	mux.HandleFunc("/api/epoch", s.handleEpoch)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/config", s.handleConfig)
	if s.testMode {
		mux.HandleFunc("/api/test/command", s.handleTestCommand)
		fmt.Println("[SERVER] ⚠  TEST MODE enabled — /api/test/command is open (no DLT required)")
	}

	handler := corsMiddleware(mux)
	addr := fmt.Sprintf(":%d", s.port)
	fmt.Printf("[SERVER] Listening on %s\n", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		fmt.Printf("[SERVER] Fatal: %v\n", err)
	}
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func jsonOK(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": data})
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{"status": "ok"})
}

func (s *Server) handleGMAddress(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{"address": s.gmAddress})
}

func (s *Server) handleGalaxy(w http.ResponseWriter, r *http.Request) {
	sectors, err := s.db.GetAllSectors()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if sectors == nil {
		sectors = []Sector{}
	}
	jsonOK(w, sectors)
}

func (s *Server) handlePlayer(w http.ResponseWriter, r *http.Request) {
	addr := strings.TrimPrefix(r.URL.Path, "/api/player/")
	if addr == "" {
		jsonErr(w, 400, "missing address")
		return
	}
	p, err := s.db.GetPlayer(addr)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if p == nil {
		jsonErr(w, 404, "player not found")
		return
	}
	atk, def, spd, scan := p.ComputeStats()
	sectorCount := s.db.PlayerSectorCount(addr)

	jsonOK(w, map[string]interface{}{
		"player":       p,
		"stats":        map[string]int{"atk": atk, "def": def, "spd": spd, "scan": scan},
		"sector_count": sectorCount,
	})
}

func (s *Server) handleSector(w http.ResponseWriter, r *http.Request) {
	// /api/sector/x/y
	path := strings.TrimPrefix(r.URL.Path, "/api/sector/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		jsonErr(w, 400, "use /api/sector/{x}/{y}")
		return
	}
	x, err1 := strconv.Atoi(parts[0])
	y, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		jsonErr(w, 400, "invalid coordinates")
		return
	}
	sector, err := s.db.GetSector(x, y)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	events, _ := s.db.GetSectorEvents(x, y, 10)
	if events == nil {
		events = []GameEvent{}
	}

	var owner *Player
	if sector.OwnerAddress != "" {
		owner, _ = s.db.GetPlayer(sector.OwnerAddress)
	}

	jsonOK(w, map[string]interface{}{
		"sector": sector,
		"owner":  owner,
		"events": events,
	})
}

func (s *Server) handleAlliances(w http.ResponseWriter, r *http.Request) {
	alliances, err := s.db.GetAllAlliances()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if alliances == nil {
		alliances = []Alliance{}
	}

	counts, _ := s.db.AllianceSectorCounts()

	// Enrich with member list and sector count.
	enriched := make([]map[string]interface{}, len(alliances))
	for i, a := range alliances {
		members, _ := s.db.GetAllianceMembers(a.Name)
		if members == nil {
			members = []string{}
		}
		enriched[i] = map[string]interface{}{
			"name":            a.Name,
			"founder_address": a.FounderAddress,
			"treasury_dlt":    a.TreasuryDLT,
			"created_at":      a.CreatedAt,
			"members":         members,
			"sector_count":    counts[a.Name],
		}
	}
	jsonOK(w, enriched)
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	players, err := s.db.GetLeaderboard(20)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if players == nil {
		players = []PlayerRank{}
	}
	counts, _ := s.db.AllianceSectorCounts()
	alliances, _ := s.db.GetAllAlliances()
	allianceRanks := make([]map[string]interface{}, 0, len(alliances))
	for _, a := range alliances {
		allianceRanks = append(allianceRanks, map[string]interface{}{
			"name":         a.Name,
			"treasury_dlt": a.TreasuryDLT,
			"sector_count": counts[a.Name],
		})
	}
	// Sort top 5 alliances by sector count.
	for i := 0; i < len(allianceRanks) && i < 5; i++ {
		for j := i + 1; j < len(allianceRanks); j++ {
			if allianceRanks[j]["sector_count"].(int) > allianceRanks[i]["sector_count"].(int) {
				allianceRanks[i], allianceRanks[j] = allianceRanks[j], allianceRanks[i]
			}
		}
	}
	if len(allianceRanks) > 5 {
		allianceRanks = allianceRanks[:5]
	}
	jsonOK(w, map[string]interface{}{
		"players":   players,
		"alliances": allianceRanks,
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 50
	if limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	events, err := s.db.GetRecentEvents(limit)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if events == nil {
		events = []GameEvent{}
	}
	jsonOK(w, events)
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	hulls := make([]Hull, 0, len(Hulls))
	for _, h := range Hulls {
		hulls = append(hulls, h)
	}
	modules := make([]Module, 0, len(Modules))
	for _, m := range Modules {
		modules = append(modules, m)
	}
	crew := make([]CrewCard, 0, len(CrewCards))
	for _, c := range CrewCards {
		crew = append(crew, c)
	}
	jsonOK(w, map[string]interface{}{
		"hulls":   hulls,
		"modules": modules,
		"crew":    crew,
		"costs": map[string]int64{
			"claim_stake":         ClaimCost,
			"build_per_level":     BuildCostPerLevel,
			"attack_wager":        AttackWager,
			"alliance_create":     AllianceCost,
			"max_outpost_level":   int64(MaxOutpostLevel),
			"max_crew":            int64(MaxCrew),
		},
	})
}

func (s *Server) handleEpoch(w http.ResponseWriter, r *http.Request) {
	epoch, err := s.db.GetCurrentEpoch()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	counts, _ := s.db.AllianceSectorCounts()
	treasury, _ := s.db.GetMeta("gm_treasury")

	jsonOK(w, map[string]interface{}{
		"current_epoch":   epoch,
		"alliance_scores": counts,
		"gm_treasury":     treasury,
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]interface{}{
		"test_mode":  s.testMode,
		"gm_address": s.gmAddress,
	})
}

// handleTestCommand is only active in --test-mode.
// POST /api/test/command  body: {"address":"dlt1...","command":"FRONTIER:CLAIM:5,5"}
func (s *Server) handleTestCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	var req struct {
		Address string `json:"address"`
		Command string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid JSON")
		return
	}
	if req.Address == "" || req.Command == "" {
		jsonErr(w, 400, "address and command required")
		return
	}

	// Build a fake transaction with a very generous amount so cost checks pass.
	fakeTx := Transaction{
		From:      req.Address,
		To:        s.gmAddress,
		Data:      req.Command,
		Signature: "test-" + req.Address + "-" + req.Command,
		Amount:    9999 * DLTUnit, // enough for anything
	}

	ProcessTransaction(fakeTx, s.db, nil) // nil wallet = no actual DLT rewards sent
	jsonOK(w, map[string]string{"status": "processed", "command": req.Command})
}
