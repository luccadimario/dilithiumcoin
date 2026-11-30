package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Database struct {
	db *sql.DB
}

func NewDatabase(path string) (*Database, error) {
	db, err := sql.Open("sqlite", path+"?_journal=WAL&_timeout=5000")
	if err != nil {
		return nil, err
	}
	d := &Database{db: db}
	return d, d.migrate()
}

func (d *Database) migrate() error {
	_, err := d.db.Exec(`
	CREATE TABLE IF NOT EXISTS players (
		dlt_address   TEXT PRIMARY KEY,
		hull_class    TEXT NOT NULL DEFAULT 'SCOUT',
		weapon_slot   TEXT NOT NULL DEFAULT '',
		shield_slot   TEXT NOT NULL DEFAULT '',
		engine_slot   TEXT NOT NULL DEFAULT '',
		sensor_slot   TEXT NOT NULL DEFAULT '',
		crew_json     TEXT NOT NULL DEFAULT '[]',
		alliance_name TEXT NOT NULL DEFAULT '',
		ship_name     TEXT NOT NULL DEFAULT 'USS Dilithium',
		registered_at INTEGER NOT NULL,
		last_action_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS sectors (
		x              INTEGER NOT NULL,
		y              INTEGER NOT NULL,
		owner_address  TEXT NOT NULL DEFAULT '',
		outpost_level  INTEGER NOT NULL DEFAULT 0,
		staked_dlt     INTEGER NOT NULL DEFAULT 0,
		claimed_at     INTEGER NOT NULL DEFAULT 0,
		last_attacked_at INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(x, y)
	);

	CREATE TABLE IF NOT EXISTS alliances (
		name            TEXT PRIMARY KEY,
		founder_address TEXT NOT NULL,
		treasury_dlt    INTEGER NOT NULL DEFAULT 0,
		created_at      INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS alliance_members (
		alliance_name TEXT NOT NULL,
		dlt_address   TEXT NOT NULL,
		joined_at     INTEGER NOT NULL,
		PRIMARY KEY(alliance_name, dlt_address)
	);

	CREATE TABLE IF NOT EXISTS game_events (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		type         TEXT NOT NULL,
		actor_address TEXT NOT NULL,
		target       TEXT NOT NULL DEFAULT '',
		data         TEXT NOT NULL DEFAULT '',
		tx_signature TEXT NOT NULL UNIQUE,
		resolved_at  INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS epochs (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		week_num         INTEGER NOT NULL UNIQUE,
		started_at       INTEGER NOT NULL,
		ended_at         INTEGER NOT NULL DEFAULT 0,
		winner_address   TEXT NOT NULL DEFAULT '',
		winner_alliance  TEXT NOT NULL DEFAULT '',
		pot_dlt          INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS gm_meta (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	`)
	return err
}

// --- Players ---

type Player struct {
	Address      string   `json:"dlt_address"`
	HullClass    string   `json:"hull_class"`
	WeaponSlot   string   `json:"weapon_slot"`
	ShieldSlot   string   `json:"shield_slot"`
	EngineSlot   string   `json:"engine_slot"`
	SensorSlot   string   `json:"sensor_slot"`
	Crew         []string `json:"crew"`
	AllianceName string   `json:"alliance_name"`
	ShipName     string   `json:"ship_name"`
	RegisteredAt int64    `json:"registered_at"`
	LastActionAt int64    `json:"last_action_at"`
}

func (p *Player) ComputeStats() (atk, def, spd, scan int) {
	hull := Hulls[p.HullClass]
	atk, def, spd, scan = hull.ATK, hull.DEF, hull.SPD, hull.SCAN
	if m, ok := Modules[p.WeaponSlot]; ok {
		atk += m.ATK
	}
	if m, ok := Modules[p.ShieldSlot]; ok {
		def += m.DEF
	}
	if m, ok := Modules[p.EngineSlot]; ok {
		spd += m.SPD
	}
	if m, ok := Modules[p.SensorSlot]; ok {
		scan += m.SCAN
	}
	for _, c := range p.Crew {
		if crew, ok := CrewCards[c]; ok {
			atk += crew.ATK
			def += crew.DEF
			spd += crew.SPD
			scan += crew.SCAN
		}
	}
	return
}

func (d *Database) RegisterPlayer(addr, hullClass, shipName string) error {
	crew, _ := json.Marshal([]string{})
	now := time.Now().Unix()
	_, err := d.db.Exec(`
		INSERT INTO players (dlt_address, hull_class, ship_name, crew_json, registered_at, last_action_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(dlt_address) DO NOTHING`,
		addr, hullClass, shipName, string(crew), now, now)
	return err
}

func (d *Database) GetPlayer(addr string) (*Player, error) {
	row := d.db.QueryRow(`SELECT dlt_address, hull_class, weapon_slot, shield_slot, engine_slot,
		sensor_slot, crew_json, alliance_name, ship_name, registered_at, last_action_at
		FROM players WHERE dlt_address = ?`, addr)
	p := &Player{}
	var crewJSON string
	err := row.Scan(&p.Address, &p.HullClass, &p.WeaponSlot, &p.ShieldSlot, &p.EngineSlot,
		&p.SensorSlot, &crewJSON, &p.AllianceName, &p.ShipName, &p.RegisteredAt, &p.LastActionAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(crewJSON), &p.Crew)
	if p.Crew == nil {
		p.Crew = []string{}
	}
	return p, nil
}

func (d *Database) UpdatePlayerSlot(addr, slot, moduleID string) error {
	col := slot + "_slot"
	_, err := d.db.Exec(fmt.Sprintf(`UPDATE players SET %s = ?, last_action_at = ? WHERE dlt_address = ?`, col),
		moduleID, time.Now().Unix(), addr)
	return err
}

func (d *Database) AddCrew(addr, crewID string) error {
	p, err := d.GetPlayer(addr)
	if err != nil || p == nil {
		return fmt.Errorf("player not found")
	}
	if len(p.Crew) >= MaxCrew {
		return fmt.Errorf("crew full")
	}
	p.Crew = append(p.Crew, crewID)
	data, _ := json.Marshal(p.Crew)
	_, err = d.db.Exec(`UPDATE players SET crew_json = ?, last_action_at = ? WHERE dlt_address = ?`,
		string(data), time.Now().Unix(), addr)
	return err
}

func (d *Database) UpdatePlayerAlliance(addr, alliance string) error {
	_, err := d.db.Exec(`UPDATE players SET alliance_name = ?, last_action_at = ? WHERE dlt_address = ?`,
		alliance, time.Now().Unix(), addr)
	return err
}

func (d *Database) TouchPlayer(addr string) {
	d.db.Exec(`UPDATE players SET last_action_at = ? WHERE dlt_address = ?`, time.Now().Unix(), addr)
}

// --- Sectors ---

type Sector struct {
	X              int    `json:"x"`
	Y              int    `json:"y"`
	OwnerAddress   string `json:"owner_address"`
	OutpostLevel   int    `json:"outpost_level"`
	StakedDLT      int64  `json:"staked_dlt"`
	ClaimedAt      int64  `json:"claimed_at"`
	LastAttackedAt int64  `json:"last_attacked_at"`
}

func (d *Database) GetAllSectors() ([]Sector, error) {
	rows, err := d.db.Query(`SELECT x, y, owner_address, outpost_level, staked_dlt, claimed_at, last_attacked_at FROM sectors`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sectors []Sector
	for rows.Next() {
		var s Sector
		rows.Scan(&s.X, &s.Y, &s.OwnerAddress, &s.OutpostLevel, &s.StakedDLT, &s.ClaimedAt, &s.LastAttackedAt)
		sectors = append(sectors, s)
	}
	return sectors, nil
}

func (d *Database) GetSector(x, y int) (*Sector, error) {
	row := d.db.QueryRow(`SELECT x, y, owner_address, outpost_level, staked_dlt, claimed_at, last_attacked_at
		FROM sectors WHERE x = ? AND y = ?`, x, y)
	s := &Sector{}
	err := row.Scan(&s.X, &s.Y, &s.OwnerAddress, &s.OutpostLevel, &s.StakedDLT, &s.ClaimedAt, &s.LastAttackedAt)
	if err == sql.ErrNoRows {
		return &Sector{X: x, Y: y}, nil // unclaimed
	}
	return s, err
}

func (d *Database) ClaimSector(x, y int, ownerAddr string, stakedDLT int64) error {
	now := time.Now().Unix()
	_, err := d.db.Exec(`INSERT INTO sectors (x, y, owner_address, outpost_level, staked_dlt, claimed_at, last_attacked_at)
		VALUES (?, ?, ?, 0, ?, ?, 0)
		ON CONFLICT(x, y) DO UPDATE SET owner_address = excluded.owner_address,
		outpost_level = 0, staked_dlt = excluded.staked_dlt, claimed_at = excluded.claimed_at`,
		x, y, ownerAddr, stakedDLT, now)
	return err
}

func (d *Database) TransferSector(x, y int, newOwner string, newStake int64) error {
	now := time.Now().Unix()
	_, err := d.db.Exec(`UPDATE sectors SET owner_address = ?, outpost_level = 0, staked_dlt = ?,
		claimed_at = ?, last_attacked_at = ? WHERE x = ? AND y = ?`,
		newOwner, newStake, now, now, x, y)
	return err
}

func (d *Database) UpgradeOutpost(x, y int) (int, error) {
	row := d.db.QueryRow(`SELECT outpost_level FROM sectors WHERE x = ? AND y = ?`, x, y)
	var level int
	if err := row.Scan(&level); err != nil {
		return 0, err
	}
	if level >= MaxOutpostLevel {
		return level, fmt.Errorf("max outpost level reached")
	}
	level++
	_, err := d.db.Exec(`UPDATE sectors SET outpost_level = ? WHERE x = ? AND y = ?`, level, x, y)
	return level, err
}

func (d *Database) TouchSectorAttack(x, y int) {
	d.db.Exec(`UPDATE sectors SET last_attacked_at = ? WHERE x = ? AND y = ?`, time.Now().Unix(), x, y)
}

func (d *Database) PlayerSectorCount(addr string) int {
	row := d.db.QueryRow(`SELECT COUNT(*) FROM sectors WHERE owner_address = ?`, addr)
	var n int
	row.Scan(&n)
	return n
}

func (d *Database) AllianceSectorCounts() (map[string]int, error) {
	rows, err := d.db.Query(`SELECT p.alliance_name, COUNT(s.x) as cnt
		FROM sectors s JOIN players p ON s.owner_address = p.dlt_address
		WHERE p.alliance_name != '' GROUP BY p.alliance_name ORDER BY cnt DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var name string
		var cnt int
		rows.Scan(&name, &cnt)
		counts[name] = cnt
	}
	return counts, nil
}

// --- Alliances ---

type Alliance struct {
	Name           string   `json:"name"`
	FounderAddress string   `json:"founder_address"`
	TreasuryDLT    int64    `json:"treasury_dlt"`
	CreatedAt      int64    `json:"created_at"`
	Members        []string `json:"members,omitempty"`
	SectorCount    int      `json:"sector_count,omitempty"`
}

func (d *Database) CreateAlliance(name, founderAddr string) error {
	now := time.Now().Unix()
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO alliances (name, founder_address, treasury_dlt, created_at) VALUES (?, ?, 0, ?)`,
		name, founderAddr, now)
	if err != nil {
		tx.Rollback()
		return err
	}
	_, err = tx.Exec(`INSERT INTO alliance_members (alliance_name, dlt_address, joined_at) VALUES (?, ?, ?)`,
		name, founderAddr, now)
	if err != nil {
		tx.Rollback()
		return err
	}
	_, err = tx.Exec(`UPDATE players SET alliance_name = ? WHERE dlt_address = ?`, name, founderAddr)
	if err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (d *Database) JoinAlliance(allianceName, playerAddr string) error {
	now := time.Now().Unix()
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO alliance_members (alliance_name, dlt_address, joined_at) VALUES (?, ?, ?)`,
		allianceName, playerAddr, now)
	if err != nil {
		tx.Rollback()
		return err
	}
	_, err = tx.Exec(`UPDATE players SET alliance_name = ? WHERE dlt_address = ?`, allianceName, playerAddr)
	if err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (d *Database) AddToTreasury(allianceName string, amount int64) error {
	_, err := d.db.Exec(`UPDATE alliances SET treasury_dlt = treasury_dlt + ? WHERE name = ?`, amount, allianceName)
	return err
}

func (d *Database) DeductTreasury(allianceName string, amount int64) error {
	_, err := d.db.Exec(`UPDATE alliances SET treasury_dlt = treasury_dlt - ? WHERE name = ? AND treasury_dlt >= ?`,
		amount, allianceName, amount)
	return err
}

func (d *Database) GetAllAlliances() ([]Alliance, error) {
	rows, err := d.db.Query(`SELECT name, founder_address, treasury_dlt, created_at FROM alliances ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var alliances []Alliance
	for rows.Next() {
		var a Alliance
		rows.Scan(&a.Name, &a.FounderAddress, &a.TreasuryDLT, &a.CreatedAt)
		alliances = append(alliances, a)
	}
	return alliances, nil
}

func (d *Database) GetAllianceMembers(name string) ([]string, error) {
	rows, err := d.db.Query(`SELECT dlt_address FROM alliance_members WHERE alliance_name = ? ORDER BY joined_at`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []string
	for rows.Next() {
		var addr string
		rows.Scan(&addr)
		members = append(members, addr)
	}
	return members, nil
}

func (d *Database) AllianceExists(name string) bool {
	row := d.db.QueryRow(`SELECT 1 FROM alliances WHERE name = ?`, name)
	var n int
	return row.Scan(&n) == nil
}

// --- Events ---

type GameEvent struct {
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	ActorAddr   string `json:"actor_address"`
	Target      string `json:"target"`
	Data        string `json:"data"`
	TxSignature string `json:"tx_signature"`
	ResolvedAt  int64  `json:"resolved_at"`
}

func (d *Database) InsertEvent(eventType, actor, target, data, txSig string) error {
	_, err := d.db.Exec(`INSERT OR IGNORE INTO game_events (type, actor_address, target, data, tx_signature, resolved_at)
		VALUES (?, ?, ?, ?, ?, ?)`, eventType, actor, target, data, txSig, time.Now().Unix())
	return err
}

func (d *Database) GetRecentEvents(limit int) ([]GameEvent, error) {
	rows, err := d.db.Query(`SELECT id, type, actor_address, target, data, tx_signature, resolved_at
		FROM game_events ORDER BY resolved_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []GameEvent
	for rows.Next() {
		var e GameEvent
		rows.Scan(&e.ID, &e.Type, &e.ActorAddr, &e.Target, &e.Data, &e.TxSignature, &e.ResolvedAt)
		events = append(events, e)
	}
	return events, nil
}

func (d *Database) GetSectorEvents(x, y int, limit int) ([]GameEvent, error) {
	target := fmt.Sprintf("%d,%d", x, y)
	rows, err := d.db.Query(`SELECT id, type, actor_address, target, data, tx_signature, resolved_at
		FROM game_events WHERE target = ? ORDER BY resolved_at DESC LIMIT ?`, target, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []GameEvent
	for rows.Next() {
		var e GameEvent
		rows.Scan(&e.ID, &e.Type, &e.ActorAddr, &e.Target, &e.Data, &e.TxSignature, &e.ResolvedAt)
		events = append(events, e)
	}
	return events, nil
}

func (d *Database) TxProcessed(sig string) bool {
	row := d.db.QueryRow(`SELECT 1 FROM game_events WHERE tx_signature = ?`, sig)
	var n int
	return row.Scan(&n) == nil
}

// --- Epochs ---

type Epoch struct {
	ID             int64  `json:"id"`
	WeekNum        int    `json:"week_num"`
	StartedAt      int64  `json:"started_at"`
	EndedAt        int64  `json:"ended_at"`
	WinnerAddress  string `json:"winner_address"`
	WinnerAlliance string `json:"winner_alliance"`
	PotDLT         int64  `json:"pot_dlt"`
}

func (d *Database) GetCurrentEpoch() (*Epoch, error) {
	row := d.db.QueryRow(`SELECT id, week_num, started_at, ended_at, winner_address, winner_alliance, pot_dlt
		FROM epochs ORDER BY id DESC LIMIT 1`)
	e := &Epoch{}
	err := row.Scan(&e.ID, &e.WeekNum, &e.StartedAt, &e.EndedAt, &e.WinnerAddress, &e.WinnerAlliance, &e.PotDLT)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return e, err
}

func (d *Database) CreateEpoch(weekNum int, startedAt, pot int64) error {
	_, err := d.db.Exec(`INSERT OR IGNORE INTO epochs (week_num, started_at, pot_dlt) VALUES (?, ?, ?)`,
		weekNum, startedAt, pot)
	return err
}

func (d *Database) CloseEpoch(weekNum int, winnerAddr, winnerAlliance string) error {
	_, err := d.db.Exec(`UPDATE epochs SET ended_at = ?, winner_address = ?, winner_alliance = ? WHERE week_num = ?`,
		time.Now().Unix(), winnerAddr, winnerAlliance, weekNum)
	return err
}

// --- GM Meta (treasury tracking, etc.) ---

func (d *Database) GetMeta(key string) (string, error) {
	row := d.db.QueryRow(`SELECT value FROM gm_meta WHERE key = ?`, key)
	var val string
	err := row.Scan(&val)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return val, err
}

func (d *Database) SetMeta(key, value string) error {
	_, err := d.db.Exec(`INSERT INTO gm_meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value)
	return err
}

// --- Leaderboard ---

type PlayerRank struct {
	Address     string `json:"dlt_address"`
	ShipName    string `json:"ship_name"`
	HullClass   string `json:"hull_class"`
	Alliance    string `json:"alliance_name"`
	SectorCount int    `json:"sector_count"`
}

func (d *Database) GetLeaderboard(limit int) ([]PlayerRank, error) {
	rows, err := d.db.Query(`SELECT p.dlt_address, p.ship_name, p.hull_class, p.alliance_name,
		COUNT(s.x) as cnt FROM players p LEFT JOIN sectors s ON s.owner_address = p.dlt_address
		GROUP BY p.dlt_address ORDER BY cnt DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ranks []PlayerRank
	for rows.Next() {
		var r PlayerRank
		rows.Scan(&r.Address, &r.ShipName, &r.HullClass, &r.Alliance, &r.SectorCount)
		ranks = append(ranks, r)
	}
	return ranks, nil
}
