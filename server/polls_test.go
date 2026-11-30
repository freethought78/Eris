package main

import "testing"

func TestPolls(t *testing.T) {
	s, owner, other := chatStore(t)
	rooms, _ := s.Rooms(owner)
	lobby := rooms[0].ID
	bad := PollSpec{Question: "Pizza?", Options: []string{"yes", "  "}}
	if bad.clean() == nil {
		t.Fatal("a poll with one answer was accepted")
	}
	spec := PollSpec{Question: "When?", Options: []string{"Friday", "Saturday", ""}}
	if err := spec.clean(); err != nil || len(spec.Options) != 2 {
		t.Fatal(err, spec.Options)
	}
	m, _ := s.AddMessage(owner, lobby, spec.Question, nil, 0)
	if err := s.AddPoll(m.ID, spec); err != nil {
		t.Fatal(err)
	}
	s.Vote(other, m.ID, 0, true)
	_, p, err := s.Vote(other, m.ID, 1, true) // one answer: Saturday replaces Friday
	if err != nil || len(p.Options[0].Votes) != 0 || len(p.Options[1].Votes) != 1 {
		t.Fatalf("%v %+v", err, p)
	}
	if _, _, err := s.EndPoll(other, m.ID); err == nil {
		t.Fatal("someone else ended the poll")
	}
	if _, p, err = s.EndPoll(owner, m.ID); err != nil || !p.Closed {
		t.Fatal(err)
	}
	if _, _, err := s.Vote(owner, m.ID, 0, true); err == nil {
		t.Fatal("a vote after the end")
	}
	h, _ := s.History(lobby, 0, 10)
	if h[len(h)-1].Poll == nil || h[len(h)-1].Poll.Question != "When?" {
		t.Fatal("history lost the poll")
	}
	if _, err := s.DeleteMessage(owner, m.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.poll(m.ID); p != nil {
		t.Fatal("the poll outlived its message")
	}
}
