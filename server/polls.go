package main

// Polls (DESIGN.md 15): a message that asks a question with 2 to 10 answers;
// members vote (one answer, or several when the poll allows), see who chose
// what, and its maker (or those who manage messages) can end it.
// A hidden poll keeps its results to itself until it ends: until then each
// member is sent only their own choice and how many have voted, never who
// chose what (the server sends each member their own view).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// PollSpec is a new poll.
type PollSpec struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Multi    bool     `json:"multi"`
	Hidden   bool     `json:"hidden"` // results only once it ends
}

// Poll is a poll as members see it.
type Poll struct {
	Question string       `json:"question"`
	Options  []PollOption `json:"options"`
	Multi    bool         `json:"multi,omitempty"`
	Closed   bool         `json:"closed,omitempty"`
	Hidden   bool         `json:"hidden,omitempty"`
	Voters   int          `json:"voters,omitempty"` // a hidden poll's turnout, while it runs
}

// seenBy is the poll as one member may see it: all of it, or (hidden and
// still running) only their own choices and how many have voted.
func (p *Poll) seenBy(viewer int64) *Poll {
	if p == nil || !p.Hidden || p.Closed {
		return p
	}
	q := *p
	q.Options = make([]PollOption, len(p.Options))
	who := map[int64]bool{}
	for i, o := range p.Options {
		q.Options[i] = PollOption{Text: o.Text, Votes: []int64{}}
		for _, v := range o.Votes {
			who[v] = true
			if v == viewer {
				q.Options[i].Votes = append(q.Options[i].Votes, v)
			}
		}
	}
	q.Voters = len(who)
	return &q
}

// pollsSeenBy gives loaded messages' polls as viewer may see them.
func pollsSeenBy(msgs []Message, viewer int64) []Message {
	for i := range msgs {
		msgs[i].Poll = msgs[i].Poll.seenBy(viewer)
	}
	return msgs
}

type PollOption struct {
	Text  string  `json:"text"`
	Votes []int64 `json:"votes"` // who chose it
}

func (s *Store) initPolls() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS polls (
			message_id INTEGER PRIMARY KEY, question TEXT NOT NULL, options TEXT NOT NULL,
			multi INTEGER NOT NULL DEFAULT 0, closed INTEGER NOT NULL DEFAULT 0, hidden INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE IF NOT EXISTS poll_votes (
			message_id INTEGER NOT NULL, member_id INTEGER NOT NULL, option INTEGER NOT NULL,
			PRIMARY KEY (message_id, member_id, option));`)
	if err != nil {
		return err
	}
	// Servers from before hidden polls.
	if _, err := s.db.Exec(`ALTER TABLE polls ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return err
	}
	return nil
}

func (p *PollSpec) clean() error {
	p.Question = strings.TrimSpace(p.Question)
	if p.Question == "" || utf8.RuneCountInString(p.Question) > 300 {
		return errors.New("a poll's question is 1 to 300 characters")
	}
	opts := []string{}
	for _, o := range p.Options {
		o = strings.TrimSpace(strings.ReplaceAll(o, "\n", " "))
		if o == "" {
			continue
		}
		if utf8.RuneCountInString(o) > 100 {
			return errors.New("a poll's answers are up to 100 characters")
		}
		opts = append(opts, o)
	}
	if len(opts) < 2 || len(opts) > 10 {
		return errors.New("a poll has 2 to 10 answers")
	}
	p.Options = opts
	return nil
}

// AddPoll puts a poll on a (new) message.
func (s *Store) AddPoll(messageID int64, p PollSpec) error {
	opts, _ := json.Marshal(p.Options)
	_, err := s.db.Exec(`INSERT INTO polls (message_id, question, options, multi, hidden) VALUES (?, ?, ?, ?, ?)`, messageID, p.Question, string(opts), p.Multi, p.Hidden)
	return err
}

// poll is a message's poll (nil: it has none).
func (s *Store) poll(messageID int64) (*Poll, error) {
	var p Poll
	var opts string
	err := s.db.QueryRow(`SELECT question, options, multi, closed, hidden FROM polls WHERE message_id = ?`, messageID).Scan(&p.Question, &opts, &p.Multi, &p.Closed, &p.Hidden)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var texts []string
	json.Unmarshal([]byte(opts), &texts)
	for _, t := range texts {
		p.Options = append(p.Options, PollOption{Text: t, Votes: []int64{}})
	}
	rows, err := s.db.Query(`SELECT member_id, option FROM poll_votes WHERE message_id = ? ORDER BY rowid`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var who int64
		var o int
		if rows.Scan(&who, &o) == nil && o >= 0 && o < len(p.Options) {
			p.Options[o].Votes = append(p.Options[o].Votes, who)
		}
	}
	return &p, rows.Err()
}

// Vote chooses an answer, or takes the choice back. In a poll of one answer,
// choosing one takes back any other.
func (s *Store) Vote(m Member, messageID int64, option int, on bool) (int64, *Poll, error) {
	msg, err := s.message(messageID)
	if err != nil {
		return 0, nil, err
	}
	if !s.CanAccess(m, msg.RoomID) {
		return 0, nil, errLocked
	}
	p, err := s.poll(messageID)
	if err != nil || p == nil {
		return 0, nil, errors.New("that isn't a poll")
	}
	if p.Closed {
		return 0, nil, errors.New("that poll has ended")
	}
	if option < 0 || option >= len(p.Options) {
		return 0, nil, errors.New("no such answer")
	}
	if on && !p.Multi {
		if _, err := s.db.Exec(`DELETE FROM poll_votes WHERE message_id = ? AND member_id = ?`, messageID, m.ID); err != nil {
			return 0, nil, err
		}
	}
	if on {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO poll_votes (message_id, member_id, option) VALUES (?, ?, ?)`, messageID, m.ID, option)
	} else {
		_, err = s.db.Exec(`DELETE FROM poll_votes WHERE message_id = ? AND member_id = ? AND option = ?`, messageID, m.ID, option)
	}
	if err != nil {
		return 0, nil, err
	}
	p, err = s.poll(messageID)
	return msg.RoomID, p, err
}

// EndPoll stops a poll taking votes: its maker, or those who manage messages.
func (s *Store) EndPoll(m Member, messageID int64) (int64, *Poll, error) {
	msg, err := s.message(messageID)
	if err != nil {
		return 0, nil, err
	}
	if msg.MemberID != m.ID && !s.canIn(m, msg.RoomID, PermManageMessages) {
		return 0, nil, errNotYours
	}
	if _, err := s.db.Exec(`UPDATE polls SET closed = 1 WHERE message_id = ?`, messageID); err != nil {
		return 0, nil, err
	}
	p, err := s.poll(messageID)
	return msg.RoomID, p, err
}
