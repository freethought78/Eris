package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

// Settings are the host's choices, in eris-data/settings.json (DESIGN.md 3.3).
// Only what this build uses so far.
type Settings struct {
	Name           string `json:"name"`
	ServerPassword string `json:"server_password"`
	// OwnerCode is printed on first run; the first person to join with it
	// becomes the owner, and it's cleared.
	OwnerCode string `json:"owner_code,omitempty"`

	// Retention and limits (DESIGN.md 3.3); missing means the default.
	MessageRetentionDays *int `json:"message_retention_days,omitempty"` // 0: don't store messages
	FileRetentionDays    *int `json:"file_retention_days,omitempty"`
	MaxFileMB            int  `json:"max_file_mb,omitempty"`
	MaxStorageGB         int  `json:"max_storage_gb,omitempty"`

	// The server's icon (icon.go): its picture type and a short hash.
	IconType string `json:"icon_type,omitempty"`
	IconHash string `json:"icon_hash,omitempty"`

	// How the server-wide chip wallets refill (chips.go); missing: the defaults.
	Wallet *WalletRules `json:"wallet,omitempty"`

	// The daily self-check (health.go, DESIGN.md 16.12): the room its
	// reports go to (0: only the log), the member it posts as (made on
	// first use), and when the owner last confirmed the server's name at
	// its dynamic-DNS provider (a free No-IP name lapses after 30 days).
	ReportRoom    int64  `json:"report_room,omitempty"`
	ReportMember  int64  `json:"report_member,omitempty"`
	NameConfirmed string `json:"name_confirmed,omitempty"` // YYYY-MM-DD

	// New members only with an invite (invites.go).
	InviteOnly bool `json:"invite_only,omitempty"`

	// Members not here for so many days are cleared out (leave.go; 0: never),
	// and the day that was chosen (days since 1970).
	InactiveDays  int   `json:"inactive_days,omitempty"`
	InactiveSince int64 `json:"inactive_since,omitempty"`

	// Which modules it has (modules.go).
	Modules *[]string `json:"modules,omitempty"`
	// The files module has been on: everyone was given "Add to Files" then.
	FilesBegun bool `json:"files_begun,omitempty"`
}

func orDefault(p *int, d int) int {
	if p == nil || *p < 0 {
		return d
	}
	return *p
}

func (s Settings) messageRetention() int { return orDefault(s.MessageRetentionDays, 30) }
func (s Settings) fileRetention() int    { return orDefault(s.FileRetentionDays, 30) }

// Limits are hard ceilings for this server's settings, set by whoever runs
// the machine (-limits FILE, DESIGN.md 16.5): the owner's settings in the
// app can't go above them, so the machine's costs stay predictable (the
// owner's rule: a ~5 euro VPS must never cost more). 0 means no ceiling.
type Limits struct {
	MaxStorageGB int `json:"max_storage_gb"`
	MaxFileMB    int `json:"max_file_mb"`
}

var limits Limits // set at start from -limits

func clampTo(v, ceiling int) int {
	if ceiling > 0 && (v <= 0 || v > ceiling) {
		return ceiling
	}
	return v
}

func (s Settings) maxFile() int64 {
	mb := s.MaxFileMB
	if mb <= 0 {
		mb = 100
	}
	return int64(clampTo(mb, limits.MaxFileMB)) << 20
}

func (s Settings) maxStorage() int64 {
	gb := s.MaxStorageGB
	if gb <= 0 {
		gb = 10
	}
	return int64(clampTo(gb, limits.MaxStorageGB)) << 30
}

// withDefaults writes the defaults in, so the host sees what they can change.
func (s Settings) withDefaults() Settings {
	m, f := s.messageRetention(), s.fileRetention()
	s.MessageRetentionDays, s.FileRetentionDays = &m, &f
	if s.MaxFileMB <= 0 {
		s.MaxFileMB = 100
	}
	if s.MaxStorageGB <= 0 {
		s.MaxStorageGB = 10
	}
	return s
}

// Member is someone who has joined.
type Member struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"` // owner, admin, member
	Joined  int64    `json:"joined"`
	Status  string   `json:"status"`                // online, away, busy, dnd (do not disturb), invisible (as they set it)
	Note    string   `json:"status_text,omitempty"` // their status message (Dev Notes #152)
	Avatar  string   `json:"avatar,omitempty"`      // their picture's name, if any (GET /api/avatar/ID)
	Roles   []int64  `json:"roles"`                 // their roles (perms.go), besides everyone's
	Profile *Profile `json:"profile,omitempty"`     // About me and colours (profile.go)
	Banner  string   `json:"banner,omitempty"`      // their banner picture's name, if any (GET /api/banner/ID)
	Key     string   `json:"key,omitempty"`         // their account's public key (keys.go)
}

// TestResult is one side's report from a stream test.
type TestResult struct {
	ID       int64           `json:"id"`
	TestID   string          `json:"test_id"`
	MemberID int64           `json:"member_id"`
	Member   string          `json:"member"`
	Side     string          `json:"side"` // host or player
	At       int64           `json:"at"`
	Summary  json.RawMessage `json:"summary"`
}

// Store is the server's data: SQLite for members and test results, a JSON
// file for settings, and each test result also as a file in tests/ so it can
// be read without the app.
type Store struct {
	dir     string
	db      *sql.DB
	vaultOn atomic.Bool  // the community has its record: only locked messages are taken (vault.go)
	use     usageCounter // what this server uses, counted until written down (usage.go)
	r2      *r2Store     // files kept in outside storage, encrypted (r2.go; nil: on this disk)

	mu       sync.Mutex
	settings Settings
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Open opens (or creates) the data folder.
func Open(dir string) (*Store, bool, error) {
	if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o700); err != nil {
		return nil, false, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "eris.db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, false, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS members (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL, joined INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS test_results (
			id INTEGER PRIMARY KEY, test_id TEXT NOT NULL, member_id INTEGER NOT NULL,
			side TEXT NOT NULL, at INTEGER NOT NULL, summary TEXT NOT NULL);
	`); err != nil {
		return nil, false, err
	}
	s := &Store{dir: dir, db: db}
	first := false
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		first = true
		s.settings = Settings{Name: "Eris server", OwnerCode: randomToken(6)}
		if err := s.saveSettings(); err != nil {
			return nil, false, err
		}
	case err != nil:
		return nil, false, err
	default:
		if err := json.Unmarshal(b, &s.settings); err != nil {
			return nil, false, fmt.Errorf("settings.json: %w", err)
		}
	}
	if d := s.settings.withDefaults(); d.MessageRetentionDays != nil && (s.settings.MessageRetentionDays == nil ||
		s.settings.FileRetentionDays == nil || s.settings.MaxFileMB <= 0 || s.settings.MaxStorageGB <= 0) {
		s.settings = d
		if err := s.saveSettings(); err != nil {
			return nil, false, err
		}
	}
	if err := s.initChat(); err != nil {
		return nil, false, err
	}
	if err := s.initMembers(); err != nil {
		return nil, false, err
	}
	if err := s.initModules(first); err != nil {
		return nil, false, err
	}
	if err := s.initVault(); err != nil {
		return nil, false, err
	}
	return s, first, nil
}

func (s *Store) saveSettings() error {
	b, _ := json.MarshalIndent(s.settings, "", "  ")
	return os.WriteFile(filepath.Join(s.dir, "settings.json"), append(b, '\n'), 0o600)
}

// UpdateSettings changes the settings and saves them.
func (s *Store) UpdateSettings(f func(*Settings) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.settings
	if err := f(&next); err != nil {
		return err
	}
	old := s.settings
	s.settings = next
	if err := s.saveSettings(); err != nil {
		s.settings = old
		return err
	}
	return nil
}

// filesSize: the stored files' bytes, all together.
func (s *Store) filesSize() int64 {
	var total int64
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(size), 0) FROM files`).Scan(&total)
	return total
}

// Settings returns a copy of the settings.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

var (
	errPassword = errors.New("wrong server password")
	errName     = errors.New("a display name is needed (1 to 32 characters)")
	// One account everywhere (DESIGN.md 16.36): a member's other device signs
	// in with their account link, it doesn't join again as a second them.
	errNameTaken = errors.New("someone here already goes by that name. If it's you, sign in with your account link from your other device (Settings, Your account, Make a link); otherwise pick another name")
)

// Join adds a member and returns their token (shown once; only its hash is
// kept). The owner code, while unused, makes them the owner.
func (s *Store) Join(name, password, ownerCode string) (Member, string, error) {
	return s.JoinWith(name, password, ownerCode, "")
}

// JoinWith: joining with an invite (invites.go), needed when the server
// takes new members by invite only (the owner code always works).
func (s *Store) JoinWith(name, password, ownerCode, invite string) (Member, string, error) {
	if l := len([]rune(name)); l < 1 || l > 32 {
		return Member{}, "", errName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.ServerPassword != "" && password != s.settings.ServerPassword {
		return Member{}, "", errPassword
	}
	role := "member"
	if s.settings.OwnerCode != "" && ownerCode == s.settings.OwnerCode {
		role = "owner"
	}
	// (A public server counts the uses too, but needs no invite.)
	if ok := s.useInvite(invite); !ok && role != "owner" && s.settings.InviteOnly {
		return Member{}, "", errInvite
	}
	var taken int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM members WHERE removed = 0 AND lower(trim(name)) = lower(trim(?))`, name).Scan(&taken)
	if taken > 0 {
		return Member{}, "", errNameTaken
	}
	token := randomToken(24)
	m := Member{Name: name, Role: role, Joined: time.Now().Unix(), Status: "online"}
	res, err := s.db.Exec(`INSERT INTO members (name, token_hash, role, joined) VALUES (?, ?, ?, ?)`,
		m.Name, hashToken(token), m.Role, m.Joined)
	if err != nil {
		return Member{}, "", err
	}
	m.ID, _ = res.LastInsertId()
	if role == "owner" {
		s.settings.OwnerCode = ""
		if err := s.saveSettings(); err != nil {
			return Member{}, "", err
		}
	}
	return m, token, nil
}

// ByToken finds the member a token belongs to.
func (s *Store) ByToken(token string) (Member, bool) {
	var m Member
	var prof string
	err := s.db.QueryRow(`SELECT id, name, role, joined, status, avatar, status_text, profile, banner, pubkey FROM members WHERE token_hash = ? AND removed = 0`, hashToken(token)).
		Scan(&m.ID, &m.Name, &m.Role, &m.Joined, &m.Status, &m.Avatar, &m.Note, &prof, &m.Banner, &m.Key)
	if err == nil {
		m.Roles = s.rolesOf(m.ID)
		m.Profile = decodeProfile(prof)
		return m, true
	}
	// One of the member's sessions (a device signed in by key: keys.go).
	if id := s.sessionMember(token); id != 0 {
		return s.ByID(id)
	}
	return m, false
}

// ByID finds a member.
func (s *Store) ByID(id int64) (Member, bool) {
	var m Member
	var prof string
	err := s.db.QueryRow(`SELECT id, name, role, joined, status, avatar, status_text, profile, banner, pubkey FROM members WHERE id = ? AND removed = 0`, id).
		Scan(&m.ID, &m.Name, &m.Role, &m.Joined, &m.Status, &m.Avatar, &m.Note, &prof, &m.Banner, &m.Key)
	if err == nil {
		m.Roles = s.rolesOf(m.ID)
		m.Profile = decodeProfile(prof)
	}
	return m, err == nil
}

// Members lists everyone who has joined.
func (s *Store) Members() ([]Member, error) {
	rows, err := s.db.Query(`SELECT id, name, role, joined, status, avatar, status_text, profile, banner, pubkey FROM members WHERE removed = 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		var prof string
		if err := rows.Scan(&m.ID, &m.Name, &m.Role, &m.Joined, &m.Status, &m.Avatar, &m.Note, &prof, &m.Banner, &m.Key); err != nil {
			return nil, err
		}
		m.Profile = decodeProfile(prof)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	s.memberRoles(out)
	return out, nil
}

// AddTestResult stores one side's report, in the database and as a file.
func (s *Store) AddTestResult(m Member, testID, side string, summary json.RawMessage) (TestResult, error) {
	r := TestResult{TestID: testID, MemberID: m.ID, Member: m.Name, Side: side, At: time.Now().Unix(), Summary: summary}
	res, err := s.db.Exec(`INSERT INTO test_results (test_id, member_id, side, at, summary) VALUES (?, ?, ?, ?, ?)`,
		r.TestID, r.MemberID, r.Side, r.At, string(r.Summary))
	if err != nil {
		return r, err
	}
	r.ID, _ = res.LastInsertId()
	b, _ := json.MarshalIndent(r, "", "  ")
	name := fmt.Sprintf("%s-%s-%s-%d.json", time.Unix(r.At, 0).Format("20060102-150405"), safe(testID), side, m.ID)
	return r, os.WriteFile(filepath.Join(s.dir, "tests", name), append(b, '\n'), 0o600)
}

// TestResults returns the most recent results, newest first.
func (s *Store) TestResults(limit int) ([]TestResult, error) {
	rows, err := s.db.Query(`SELECT r.id, r.test_id, r.member_id, m.name, r.side, r.at, r.summary
		FROM test_results r JOIN members m ON m.id = r.member_id ORDER BY r.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TestResult
	for rows.Next() {
		var r TestResult
		var sum string
		if err := rows.Scan(&r.ID, &r.TestID, &r.MemberID, &r.Member, &r.Side, &r.At, &sum); err != nil {
			return nil, err
		}
		r.Summary = json.RawMessage(sum)
		out = append(out, r)
	}
	return out, rows.Err()
}

// safe keeps a string to letters, digits and dashes, for file names.
func safe(s string) string {
	out := []rune{}
	for _, r := range s {
		if r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return "test"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return string(out)
}
