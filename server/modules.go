package main

// Modules (DESIGN.md 16.53): what a server can have besides chat, voice and
// video. Its owner says which; a room is then given the ones it wants, each
// a tab in it. One that's off leaves no trace: the server doesn't offer it,
// its rooms show nothing of it and its permissions aren't listed. What rooms
// had in it is kept, for when it's put on again.

import (
	"errors"
	"log"
	"slices"
)

type moduleInfo struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Help  string   `json:"help"`
	perms []string // the permissions that are only about it (perms.go)
}

var moduleList = []moduleInfo{
	{"table", "The table", "Board games, cards, dice and chips to play with together, in the rooms that want one.", []string{"tables", "packs"}},
	{"files", "Files", "Folders of files in the rooms that want them. They stay until someone takes them out, and count against the server's storage below.", []string{"addfiles", "managefiles"}},
}

// moduleOf: the module a permission is about ("" for Eris's own).
func moduleOf(perm string) string {
	for _, m := range moduleList {
		if slices.Contains(m.perms, perm) {
			return m.Key
		}
	}
	return ""
}

func (s *Store) hasModule(key string) bool {
	m := s.Settings().Modules
	return m != nil && slices.Contains(*m, key)
}

func (s *Store) modules() []string {
	if m := s.Settings().Modules; m != nil {
		return *m
	}
	return []string{}
}

// initModules: a new server begins with none, plain chat and voice (the
// owner's words: most want just that); one from before there was a choice
// keeps the table it had.
func (s *Store) initModules(isNew bool) error {
	if s.Settings().Modules != nil {
		return nil
	}
	on := []string{}
	if !isNew {
		on = []string{"table"}
	}
	return s.UpdateSettings(func(st *Settings) error { st.Modules = &on; return nil })
}

// setModules checks what the owner chose.
func setModules(st *Settings, want []string) error {
	on := []string{}
	for _, m := range moduleList { // (in our order, each once)
		if slices.Contains(want, m.Key) {
			on = append(on, m.Key)
		}
	}
	for _, k := range want {
		if !slices.Contains(on, k) {
			return errors.New("there's no module called " + k)
		}
	}
	st.Modules = &on
	return nil
}

// moduleFirst does what a module needs the first time it's put on: everyone
// may add files, until the owner says otherwise (Roles).
func (s *Store) moduleFirst() (changed bool, err error) {
	if !s.hasModule("files") || s.Settings().FilesBegun {
		return false, nil
	}
	if _, err := s.db.Exec(`UPDATE roles SET perms = perms | ? WHERE everyone = 1`, int64(PermAddShelf)); err != nil {
		return false, err
	}
	return true, s.UpdateSettings(func(st *Settings) error { st.FilesBegun = true; return nil })
}

// modulesView: all there are, and which are on, for the owner.
func modulesView(s *Store) []map[string]any {
	out := []map[string]any{}
	for _, m := range moduleList {
		out = append(out, map[string]any{"key": m.Key, "name": m.Name, "help": m.Help, "on": s.hasModule(m.Key)})
	}
	return out
}

// modulesChanged: everyone's rooms as they are now, and whoever had one open
// that's off is told it's gone.
func (h *Hub) modulesChanged() {
	if roles, err := h.store.moduleFirst(); err != nil {
		log.Printf("modules: %v", err)
	} else if roles {
		h.rolesChanged(nil)
	}
	if !h.store.hasModule("table") {
		h.saveTables()
		h.tb.mu.Lock()
		for room, cs := range h.tb.at {
			for c := range cs {
				c.send <- encode(map[string]any{"type": "table-removed", "room_id": room})
			}
			delete(h.tb.at, room)
		}
		h.tb.mu.Unlock()
	}
	h.sendRooms()
}
