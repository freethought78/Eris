package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The live connection (DESIGN.md 3.4): one WebSocket per app per server, for
// presence, who's streaming, and passing connection setup between the
// streaming helpers of two members.
//
// The app's first message is {"type":"auth","token":...,"version":"0.12.0"}
// (a bot's: "bot":true instead of the version). Then, from the app:
//
//	{"type":"live","on":true,"title":"..."}          start or stop streaming
//	{"type":"share","on":true,"kind":"screen","room_id":ID} sharing in a call (the picture goes peer to peer)
//	{"type":"signal","to":ID,"data":...}             to another member's app
//	{"type":"message","room_id":ID,"text":"...","files":["id",...]}
//	{"type":"edit","id":ID,"text":"..."}  {"type":"delete","id":ID}
//	{"type":"voice","room_id":ID}  joined that room's voice (0: left voice)
//	{"type":"ping"}                are you still there? (answered with pong)
//	{"type":"idle","on":true}      nobody has used this device for a while (false: back)
//	{"type":"room-unlock","id":ID,"password":"..."}
//	{"type":"room-create","room":{name,private,password,allowed}}  (owner and admins)
//	{"type":"room-update","id":ID,"room":{...}}  {"type":"room-delete","id":ID}
//
// and to the app:
//
//	{"type":"hello","you":{...},"members":[...],"live":[...],"server":{...}}
//	{"type":"presence","member":{...},"online":true,"idle":false}
//	{"type":"live","member_id":ID,"on":true,"title":"..."}
//	{"type":"share","member_id":ID,"on":true,"kind":"window","room_id":ID}
//	{"type":"signal","from":ID,"data":...}
//	{"type":"message","message":{...}}  {"type":"message-edit","message":{...}}
//	{"type":"message-delete","id":ID,"room_id":ID}
//	{"type":"voice","member_id":ID,"room_id":ID,"quiet":false}  (0: left), to those who can see the room; quiet: they may not speak there
//	{"type":"voice-quiet","member_id":ID,"quiet":true}  that changed during the call
//	{"type":"voice-out","room_id":ID,"why":"..."}  you can't be in that call (any more)
//	{"type":"server","server":{"name":"...","icon":"hash"}}  (the icon changed)
//	{"type":"rooms","rooms":[...]}  (each member's own view: which they can go in)
//	{"type":"error","error":"..."}
//
// The hello also carries "rooms" (see chat.go).

type client struct {
	mu   sync.Mutex
	mem  Member // who this is, as of their last change (see who)
	send chan []byte
	kick chan string // closes the connection with a reason (removed, banned)
	tok  string      // the token it signed in with, hashed (keys.go: replacing a key keeps the asking device's)
	idle bool        // nobody is using this device (it says so; under the hub's lock, never stored: see idle)
}

// who is the connection's member now (their role and status can change
// while they're connected).
func (c *client) who() Member {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mem
}

func (c *client) set(m Member) {
	c.mu.Lock()
	c.mem = m
	c.mu.Unlock()
}

// shareInfo is someone sharing their screen, a window or their game in a
// call's room (DESIGN.md 15.6): only who and what. The picture goes
// straight from their PC to each watcher; the server never carries it.
type shareInfo struct {
	MemberID int64  `json:"member_id"`
	Kind     string `json:"kind"` // "screen", "window", "game" (the helper's) or "app" (the browser client's own)
	RoomID   int64  `json:"room_id"`
	Title    string `json:"title,omitempty"`
}

type liveInfo struct {
	MemberID int64  `json:"member_id"`
	Title    string `json:"title"`
	Since    int64  `json:"since"`
}

// Hub tracks who's connected and passes messages between them.
type Hub struct {
	store *Store

	mu      sync.Mutex
	clients map[int64]map[*client]bool
	live    map[int64]liveInfo
	shares  map[int64]shareInfo
	// cameras: member id -> the room whose call has their camera on
	// (DESIGN.md 16.1). Only who: the picture goes peer to peer.
	cameras map[int64]int64

	done     chan struct{} // closed when the server stops
	doneOnce sync.Once

	address  string // the server's own address for links (-public with its port), or "" (DESIGN.md 16.13)
	via      string // the introducer this server registers with (link.go), or ""
	joinLink string // the desktop join link, told to members (a web client passes it on: keys.go)
	webName  string // its name for browsers (-web, with -web-addr's port unless 443), told to members

	voice map[int64]int64 // member id -> the room whose voice they're in
	muted map[int64]bool  // members muted in their call (said by their app)
	quiet map[int64]bool  // members in a call who may not speak there
	tb    tables          // the rooms' tables (table.go)
	mq    micQueues       // the rooms' mic queues (queue.go)
}

func newHub(s *Store) *Hub {
	return &Hub{store: s, clients: map[int64]map[*client]bool{}, live: map[int64]liveInfo{}, shares: map[int64]shareInfo{}, cameras: map[int64]int64{}, done: make(chan struct{}),
		voice: map[int64]int64{}, muted: map[int64]bool{}, quiet: map[int64]bool{}}
}

// liveCount is how many members are streaming.
func (h *Hub) liveCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.live) + len(h.shares)
}

// closeAll tells every connected app the server is stopping (they reconnect
// by themselves when it's back).
func (h *Hub) closeAll() {
	h.doneOnce.Do(func() { close(h.done) })
}

func encode(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// toMember sends to every connection of one member; false if none.
func (h *Hub) toMember(id int64, msg []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	cs := h.clients[id]
	for c := range cs {
		select {
		case c.send <- msg:
		default: // a stuck connection: drop rather than block everyone
		}
	}
	return len(cs) > 0
}

// broadcast sends to everyone connected.
func (h *Hub) broadcast(msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, cs := range h.clients {
		for c := range cs {
			select {
			case c.send <- msg:
			default:
			}
		}
	}
}

type memberView struct {
	Member
	Online bool `json:"online"`
	Idle   bool `json:"idle"` // shown as Away (Hub.idle)
}

// idle: a member who's Online is shown as Away while every Eris they have
// open is idle. It's worked out from the connections there are now and never
// stored, so nothing is left behind when one restarts, drops or reconnects
// (DESIGN.md 16.48). Never for another status: an invisible member's would
// give them away. Called with h.mu held.
func (h *Hub) idle(m Member) bool {
	if m.Status != "online" || len(h.clients[m.ID]) == 0 {
		return false
	}
	for c := range h.clients[m.ID] {
		if !c.idle {
			return false
		}
	}
	return true
}

// setIdle: a device says whether anyone is using it. Everyone hears only
// when it changes how the member is shown.
func (h *Hub) setIdle(c *client, on bool) {
	m := c.who()
	h.mu.Lock()
	was := h.idle(m)
	c.idle = on
	changed := h.idle(m) != was
	h.mu.Unlock()
	if changed {
		h.memberChanged(m.ID)
	}
}

func (h *Hub) hello(you Member) ([]byte, error) {
	all, err := h.store.Members()
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	view := make([]memberView, 0, len(all))
	for _, m := range all {
		view = append(view, memberView{m, len(h.clients[m.ID]) > 0 && (m.Status != "invisible" || m.ID == you.ID), h.idle(m)})
	}
	live := make([]liveInfo, 0, len(h.live))
	for _, l := range h.live {
		live = append(live, l)
	}
	shares := make([]shareInfo, 0, len(h.shares))
	for _, sh := range h.shares {
		if h.store.CanAccess(you, sh.RoomID) {
			shares = append(shares, sh)
		}
	}
	cameras := []map[string]int64{}
	for mid, rid := range h.cameras {
		if h.store.CanAccess(you, rid) {
			cameras = append(cameras, map[string]int64{"member_id": mid, "room_id": rid})
		}
	}
	st := h.store.Settings()
	rooms, err := h.store.Rooms(you)
	if err != nil {
		return nil, err
	}
	voice := []map[string]any{}
	for mid, rid := range h.voice {
		if h.store.CanAccess(you, rid) {
			voice = append(voice, map[string]any{"member_id": mid, "room_id": rid, "muted": h.muted[mid], "quiet": h.quiet[mid]})
		}
	}
	// Voice: always straight between the members' PCs (DESIGN.md 16.25, 16.34).
	voiceOn, voiceMode := true, "direct"
	emoji, _ := h.store.Emojis()
	roles, _ := h.store.Roles()
	return encode(map[string]any{"type": "hello", "you": you, "members": view, "live": live, "shares": shares, "cameras": cameras, "rooms": rooms, "voice": voice, "emoji": emoji,
		"roles": roles, "perm_list": permViews(), "my_perms": h.store.perms(you), "queues": h.queues(you), "room_perm_list": roomPermList(),
		"server":   map[string]any{"name": st.Name, "version": version, "max_file_mb": st.maxFile() >> 20, "voice": voiceOn, "icon": st.IconHash, "address": h.address, "via": h.via, "voice_mode": voiceMode, "link": h.joinLink, "web": h.webName, "modules": h.store.modules(), "locked": h.store.locked(), "invite_only": st.InviteOnly},
		"your_key": h.store.keyOf(you.ID)}), nil
}

func (h *Hub) add(c *client) {
	h.mu.Lock()
	first := len(h.clients[c.who().ID]) == 0
	wasIdle := h.idle(c.who())
	if h.clients[c.who().ID] == nil {
		h.clients[c.who().ID] = map[*client]bool{}
	}
	h.clients[c.who().ID][c] = true
	h.mu.Unlock()
	if first || wasIdle { // (a device just opened isn't idle)
		h.memberChanged(c.who().ID)
	}
}

// memberChanged tells everyone about a member as they are now: online (not
// to others while invisible), status, role, picture. Their own connections
// get their current role and status too.
func (h *Hub) memberChanged(id int64) {
	m, ok := h.store.ByID(id)
	if !ok {
		return
	}
	h.mu.Lock()
	connected := len(h.clients[id]) > 0
	idle := h.idle(m)
	for c := range h.clients[id] {
		c.set(m)
	}
	all := make([]*client, 0, len(h.clients))
	for _, cs := range h.clients {
		for c := range cs {
			all = append(all, c)
		}
	}
	h.mu.Unlock()
	shown := encode(map[string]any{"type": "presence", "member": m, "online": connected && m.Status != "invisible", "idle": idle})
	mine := encode(map[string]any{"type": "presence", "member": m, "online": connected, "idle": idle})
	for _, c := range all {
		msg := shown
		if c.who().ID == id {
			msg = mine
		}
		select {
		case c.send <- msg:
		default:
		}
	}
}

// kickOthers closes a member's connections but those signed in with the
// token in auth ("Bearer ..."), saying why (keys.go: a replaced key).
func (h *Hub) kickOthers(id int64, auth, why string) {
	keep := hashToken(strings.TrimPrefix(auth, "Bearer "))
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients[id] {
		if c.tok == keep {
			continue
		}
		select {
		case c.kick <- why:
		default:
		}
	}
}

// kick closes a member's connections, saying why.
func (h *Hub) kick(id int64, why string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients[id] {
		select {
		case c.kick <- why:
		default:
		}
	}
}

func (h *Hub) remove(c *client) {
	h.leaveTables(c)
	h.mu.Lock()
	wasIdle := h.idle(c.who())
	delete(h.clients[c.who().ID], c)
	last := len(h.clients[c.who().ID]) == 0
	nowIdle := !wasIdle && h.idle(c.who()) // the one in use closed; those left are idle
	_, wasLive := h.live[c.who().ID]
	share, wasSharing := h.shares[c.who().ID]
	camRoom, hadCam := h.cameras[c.who().ID]
	voiceRoom := int64(0)
	if last {
		delete(h.clients, c.who().ID)
		delete(h.live, c.who().ID)
		delete(h.shares, c.who().ID)
		delete(h.cameras, c.who().ID)
		voiceRoom = h.voice[c.who().ID]
		delete(h.voice, c.who().ID)
		delete(h.muted, c.who().ID)
		delete(h.quiet, c.who().ID)
	}
	h.mu.Unlock()
	if voiceRoom != 0 {
		h.queueDrop(voiceRoom, c.who().ID)
		h.toRoom(voiceRoom, encode(map[string]any{"type": "voice", "member_id": c.who().ID, "room_id": 0}))
	}
	if last {
		if wasLive {
			h.broadcast(encode(map[string]any{"type": "live", "member_id": c.who().ID, "on": false}))
		}
		if wasSharing {
			h.toRoom(share.RoomID, encode(map[string]any{"type": "share", "member_id": c.who().ID, "on": false, "room_id": share.RoomID}))
		}
		if hadCam {
			h.toRoom(camRoom, encode(map[string]any{"type": "camera", "member_id": c.who().ID, "on": false, "room_id": camRoom}))
		}
		if m, ok := h.store.ByID(c.who().ID); ok {
			h.broadcast(encode(map[string]any{"type": "presence", "member": m, "online": false, "idle": false}))
		}
	} else if nowIdle {
		h.memberChanged(c.who().ID)
	}
}

type inMsg struct {
	Type    string          `json:"type"`
	Token   string          `json:"token"`
	On      bool            `json:"on"`
	Title   string          `json:"title"`
	Kind    string          `json:"kind"` // share
	To      int64           `json:"to"`
	Data    json.RawMessage `json:"data"`
	Version string          `json:"version"` // auth: the app's version
	Bot     bool            `json:"bot"`     // auth: a bot, not the app

	ID       int64        `json:"id"`
	RoomID   int64        `json:"room_id"`
	Text     string       `json:"text"`
	Name     string       `json:"name"`
	Files    []string     `json:"files"`
	Kept     int          `json:"kept"` // room-delete: how many files kept in it go too, as whoever deletes it was shown
	Password string       `json:"password"`
	Room     RoomSettings `json:"room"`
	ReplyTo  int64        `json:"reply_to"`
	Emoji    string       `json:"emoji"`
	RoleData Role         `json:"role_data"` // role-save
	RoleIDs  []int64      `json:"roles"`     // member-roles
	IDs      []int64      `json:"ids"`       // member-clear
	Poll     *PollSpec    `json:"poll"`      // a message that's a poll
	Option   int          `json:"option"`    // poll-vote
	Profile  *Profile     `json:"profile"`   // profile
}

// noCall is why m can't be in a room's call ("" when they can).
func (h *Hub) noCall(m Member, roomID int64) string {
	switch {
	case !h.store.roomExists(roomID):
		return "That room is gone."
	case !h.store.CanAccess(m, roomID):
		return "You can't go in that room."
	case !h.store.canIn(m, roomID, PermConnect):
		return "You can't join calls in that room: your roles here don't allow it."
	}
	return ""
}

// setVoice notes that m is in a room's voice (roomID 0: in none), and tells
// those who can see that room; or gives why they can't be.
func (h *Hub) setVoice(m Member, roomID int64) (why string) {
	quiet := false
	if roomID != 0 {
		if why := h.noCall(m, roomID); why != "" {
			return why
		}
		quiet = !h.store.canIn(m, roomID, PermSpeak)
	}
	h.mu.Lock()
	old := h.voice[m.ID]
	if roomID != old {
		delete(h.muted, m.ID)
	}
	delete(h.quiet, m.ID)
	if roomID == 0 {
		delete(h.voice, m.ID)
	} else {
		h.voice[m.ID] = roomID
		if quiet {
			h.quiet[m.ID] = true
		}
	}
	sh, sharing := h.shares[m.ID]
	if sharing && sh.RoomID != roomID {
		delete(h.shares, m.ID) // a share ends with leaving its call
	}
	camRoom, hadCam := h.cameras[m.ID]
	if hadCam && camRoom != roomID {
		delete(h.cameras, m.ID) // so does a camera
	}
	h.mu.Unlock()
	if sharing && sh.RoomID != roomID {
		h.toRoom(sh.RoomID, encode(map[string]any{"type": "share", "member_id": m.ID, "on": false, "room_id": sh.RoomID}))
	}
	if hadCam && camRoom != roomID {
		h.toRoom(camRoom, encode(map[string]any{"type": "camera", "member_id": m.ID, "on": false, "room_id": camRoom}))
	}
	if old != 0 && old != roomID {
		h.queueDrop(old, m.ID)
		h.toRoom(old, encode(map[string]any{"type": "voice", "member_id": m.ID, "room_id": 0}))
	}
	if roomID != 0 && old != roomID {
		h.toRoom(roomID, encode(map[string]any{"type": "voice", "member_id": m.ID, "room_id": roomID, "quiet": quiet}))
	}
	return ""
}

// callIn tells an app who is in a room's call now, and what they share: asked
// when its member may go in one they couldn't before. (All under the lock, so
// that it can't come after newer news.)
func (h *Hub) callIn(c *client, room int64) {
	if !h.store.CanAccess(c.who(), room) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	tell := func(m map[string]any) {
		select {
		case c.send <- encode(m):
		default:
		}
	}
	for id, r := range h.voice {
		if r != room {
			continue
		}
		tell(map[string]any{"type": "voice", "member_id": id, "room_id": r, "quiet": h.quiet[id]})
		if h.muted[id] {
			tell(map[string]any{"type": "voice-mute", "member_id": id, "muted": true})
		}
		if sh, ok := h.shares[id]; ok && sh.RoomID == r {
			tell(map[string]any{"type": "share", "member_id": id, "on": true, "kind": sh.Kind, "room_id": r, "title": sh.Title})
		}
		if h.cameras[id] == r {
			tell(map[string]any{"type": "camera", "member_id": id, "on": true, "room_id": r})
		}
	}
	tell(map[string]any{"type": "queue", "room_id": room, "queue": h.queueOf(room)})
}

// moveVoice asks a member's app to move to another room's call: for those
// with Move members in both rooms, never someone who outranks them, and only into a room
// the member may go in.
func (h *Hub) moveVoice(by Member, id, roomID int64) error {
	m, ok := h.store.ByID(id)
	if !ok {
		return errNotFound
	}
	if id != by.ID && (m.Role == "owner" || (h.store.isAdmin(m) && by.Role != "owner")) {
		return errors.New("only the owner moves administrators")
	}
	h.mu.Lock()
	from := h.voice[id]
	conns := make([]*client, 0, len(h.clients[id]))
	for c := range h.clients[id] {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	if from == 0 {
		return errors.New(m.Name + " isn't in a call")
	}
	if !h.store.canIn(by, from, PermMove) || !h.store.canIn(by, roomID, PermMove) {
		return errors.New("you can't move people between those calls")
	}
	if from == roomID {
		return nil
	}
	if !h.store.roomExists(roomID) || !h.store.CanAccess(by, roomID) {
		return errors.New("you can't go in that room yourself")
	}
	if !h.store.CanAccess(m, roomID) || !h.store.canIn(m, roomID, PermConnect) {
		return errors.New(m.Name + " can't go in that room")
	}
	for _, c := range conns {
		select {
		case c.send <- encode(map[string]any{"type": "voice-moved", "room_id": roomID, "by": by.Name}):
		default:
		}
	}
	log.Printf("%s moved %s to room %d's call", by.Name, m.Name, roomID)
	return nil
}

// toRoom sends msg to every connected member who can go in the room.
func (h *Hub) toRoom(roomID int64, msg []byte) {
	h.mu.Lock()
	ids := make([]int64, 0, len(h.clients))
	for id := range h.clients {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if m, ok := h.store.ByID(id); ok && h.store.CanAccess(m, roomID) {
			h.toMember(id, msg)
		}
	}
}

// toRoomEach sends each member who can see a room their own version of a
// message (a hidden poll's results, say).
func (h *Hub) toRoomEach(roomID int64, msg func(viewer int64) []byte) {
	h.mu.Lock()
	ids := make([]int64, 0, len(h.clients))
	for id := range h.clients {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if m, ok := h.store.ByID(id); ok && h.store.CanAccess(m, roomID) {
			h.toMember(id, msg(id))
		}
	}
}

// sendRooms gives every connected member their own view of the rooms.
func (h *Hub) sendRooms() {
	h.mu.Lock()
	ids := make([]int64, 0, len(h.clients))
	for id := range h.clients {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		h.sendRoomsTo(id)
	}
}

func (h *Hub) sendRoomsTo(id int64) {
	m, ok := h.store.ByID(id)
	if !ok {
		return
	}
	if rooms, err := h.store.Rooms(m); err == nil {
		h.toMember(id, encode(map[string]any{"type": "rooms", "rooms": rooms}))
	}
}

// chat handles the chat messages from an app.
func (h *Hub) chat(c *client, in inMsg) {
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	switch in.Type {
	case "message":
		if len(in.Files) > 10 {
			fail(errors.New("up to 10 files per message"))
			return
		}
		switch me := c.who(); {
		case h.store.locked() && !isLocked(in.Text):
			fail(errNotLocked)
			return
		case !h.store.canIn(me, in.RoomID, PermSend):
			fail(errors.New("you can't send messages here"))
			return
		case len(in.Files) > 0 && !h.store.canIn(me, in.RoomID, PermAttach):
			fail(errors.New("you can't attach files here"))
			return
		case strings.Contains(strings.ToLower(in.Text), "@everyone") && !h.store.canIn(me, in.RoomID, PermMentionEveryone):
			fail(errors.New("you can't mention @everyone here"))
			return
		}
		if in.Poll != nil {
			if err := in.Poll.clean(); err != nil {
				fail(err)
				return
			}
			if !isLocked(in.Text) { // (locked, the poll's words are in the message: here only how many answers)
				in.Text = in.Poll.Question // what search finds, and what older apps show
			}
		}
		m, err := h.store.AddMessage(c.who(), in.RoomID, in.Text, in.Files, in.ReplyTo)
		if err != nil {
			fail(err)
			return
		}
		h.store.use.messages.Add(1)
		if in.Poll != nil {
			if err := h.store.AddPoll(m.ID, *in.Poll); err != nil {
				h.store.DeleteMessage(c.who(), m.ID)
				fail(err)
				return
			}
			m.Poll, _ = h.store.poll(m.ID)
		}
		h.toRoomEach(m.RoomID, func(viewer int64) []byte {
			mm := m
			mm.Poll = m.Poll.seenBy(viewer)
			return encode(map[string]any{"type": "message", "message": mm})
		})
		for _, id := range h.store.reopenDM(m.RoomID) { // a closed conversation comes back
			h.sendRoomsTo(id)
		}
	case "ping": // are you still there? (asked when their network changed: DESIGN.md 16.52)
		c.send <- encode(map[string]any{"type": "pong"})
	case "typing": // someone's typing in a room (Dev Notes #87): only to those who can read it
		if h.store.CanAccess(c.who(), in.RoomID) {
			h.toRoom(in.RoomID, encode(map[string]any{"type": "typing", "room_id": in.RoomID, "member_id": c.who().ID}))
		}
	case "dm-close":
		if err := h.store.CloseDM(c.who(), in.RoomID); err != nil {
			fail(err)
			return
		}
		h.sendRoomsTo(c.who().ID)
	case "edit":
		if h.store.locked() && !isLocked(in.Text) {
			fail(errNotLocked)
			return
		}
		m, err := h.store.EditMessage(c.who(), in.ID, in.Text)
		if err != nil {
			fail(err)
			return
		}
		h.toRoomEach(m.RoomID, func(viewer int64) []byte {
			mm := m
			mm.Poll = m.Poll.seenBy(viewer)
			return encode(map[string]any{"type": "message-edit", "message": mm})
		})
	case "delete":
		m, err := h.store.DeleteMessage(c.who(), in.ID)
		if err != nil {
			fail(err)
			return
		}
		h.toRoom(m.RoomID, encode(map[string]any{"type": "message-delete", "id": m.ID, "room_id": m.RoomID}))
	case "poll-vote", "poll-end":
		var room int64
		var p *Poll
		var err error
		if in.Type == "poll-vote" {
			room, p, err = h.store.Vote(c.who(), in.ID, in.Option, in.On)
		} else {
			room, p, err = h.store.EndPoll(c.who(), in.ID)
		}
		if err != nil {
			fail(err)
			return
		}
		h.toRoomEach(room, func(viewer int64) []byte {
			return encode(map[string]any{"type": "poll", "id": in.ID, "room_id": room, "poll": p.seenBy(viewer)})
		})
	case "pin":
		m, err := h.store.Pin(c.who(), in.ID, in.On)
		if err != nil {
			fail(err)
			return
		}
		h.toRoom(m.RoomID, encode(map[string]any{"type": "pin", "id": m.ID, "room_id": m.RoomID, "pinned": m.Pinned, "by": c.who().Name}))
	case "react":
		if h.store.locked() && in.On && !lockedEmoji.MatchString(in.Emoji) {
			fail(errNotLocked)
			return
		}
		room, rs, err := h.store.React(c.who(), in.ID, in.Emoji, in.On)
		if err != nil {
			fail(err)
			return
		}
		h.toRoom(room, encode(map[string]any{"type": "reactions", "id": in.ID, "room_id": room, "reactions": rs}))
	case "dm-open":
		id, err := h.store.OpenDM(c.who(), in.To)
		if err != nil {
			fail(err)
			return
		}
		h.sendRoomsTo(c.who().ID)
		h.sendRoomsTo(in.To)
		c.send <- encode(map[string]any{"type": "dm-opened", "room_id": id, "with": in.To})
	case "room-knock": // with a password room's password, which stays with the app (vault.go)
		if err := h.store.Knock(c.who(), in.ID, in.Title, in.Text); err != nil {
			time.Sleep(time.Second)
			fail(err)
			return
		}
		h.sendRoomsTo(c.who().ID)
	case "room-claim":
		if err := h.store.ClaimRoom(c.who(), in.ID); err != nil {
			return // (somebody else was first, or its maker isn't gone)
		}
		h.sendRooms()
	case "room-calls":
		h.callIn(c, in.ID)
	case "room-unlock":
		if err := h.store.Unlock(c.who(), in.ID, in.Password); err != nil {
			time.Sleep(time.Second) // slows down guessing
			fail(err)
			return
		}
		h.sendRoomsTo(c.who().ID)
	case "room-create", "room-update", "room-delete":
		if in.Type != "room-create" && !h.store.canChangeRoom(c.who(), in.ID) {
			fail(errors.New("only the room's owner, the server's owner and admins change a room"))
			return
		}
		if in.Type == "room-update" && !h.store.CanAccess(c.who(), in.ID) {
			fail(errors.New("only someone who's in a private room changes it; you can delete it"))
			return
		}
		if in.Type == "room-create" && !h.store.can(c.who(), PermCreateRooms) && !h.store.can(c.who(), PermManageRooms) {
			fail(errors.New("you can't create rooms here"))
			return
		}
		if !h.store.can(c.who(), PermManageRooms) {
			// Others' rooms vanish when empty; one that somebody who manages
			// rooms has made last stays as it is, whatever else is changed.
			in.Room.Temporary = in.Type == "room-create" || slices.Contains(h.store.temporaryRooms(), in.ID)
		}
		if in.Type == "room-update" && !h.store.keepsRoom(c.who(), in.ID) {
			in.Room = h.store.asItIs(in.ID, in.Room)
		}
		if in.Room.Perms != nil && in.Type != "room-delete" { // (before anything is changed)
			if err := h.store.checkRoomPerms(c.who(), in.ID, *in.Room.Perms); err != nil {
				fail(err)
				return
			}
		}
		var err error
		id := in.ID
		switch in.Type {
		case "room-create":
			id, err = h.store.CreateRoom(c.who(), in.Room)
			if err == nil {
				c.send <- encode(map[string]any{"type": "room-created", "id": id})
			}
		case "room-update":
			err = h.store.UpdateRoom(in.ID, in.Room)
			if err == nil && !in.Room.MicQueue {
				h.queueClear(in.ID)
			}
		default:
			err = h.store.DeleteRoom(in.ID, in.Kept)
			if err == nil {
				h.dropTable(in.ID)
				h.queueClear(in.ID)
			}
		}
		if err == nil && in.Room.Perms != nil && in.Type != "room-delete" {
			err = h.store.SetRoomPerms(c.who(), id, *in.Room.Perms)
		}
		if err != nil {
			fail(err)
			return
		}
		h.sendRooms()
		h.refreshCalls()
	}
}

func (h *Hub) handle(c *client, in inMsg) {
	switch in.Type {
	case "live":
		if in.On && !h.mayShare(c.who()) {
			c.send <- encode(map[string]any{"type": "error", "error": errNoShare.Error()})
			return
		}
		h.mu.Lock()
		if in.On {
			h.live[c.who().ID] = liveInfo{MemberID: c.who().ID, Title: in.Title, Since: time.Now().Unix()}
		} else {
			delete(h.live, c.who().ID)
		}
		h.mu.Unlock()
		h.broadcast(encode(map[string]any{"type": "live", "member_id": c.who().ID, "on": in.On, "title": in.Title}))
	case "share": // sharing in a call's room, or not (the picture goes peer to peer)
		h.share(c, in)
	case "camera": // our camera on in a call's room, or off (peer to peer too)
		h.camera(c.who(), in.On, in.RoomID)
	case "signal":
		if !h.toMember(in.To, encode(map[string]any{"type": "signal", "from": c.who().ID, "data": in.Data})) {
			c.send <- encode(map[string]any{"type": "error", "error": "that member isn't connected"})
		}
	case "ping":
		c.send <- encode(map[string]any{"type": "pong"})
	case "voice":
		if why := h.setVoice(c.who(), in.RoomID); why != "" {
			c.send <- encode(map[string]any{"type": "voice-out", "room_id": in.RoomID, "why": why})
		}
	case "voice-mute": // muted or not in our call: shown to the others in it (direct voice)
		h.mu.Lock()
		room := h.voice[c.who().ID]
		if room != 0 {
			h.muted[c.who().ID] = in.On
		}
		h.mu.Unlock()
		if room != 0 {
			h.toRoom(room, encode(map[string]any{"type": "voice-mute", "member_id": c.who().ID, "muted": in.On}))
		}
	case "wallet-get", "wallet-reset", "wallet-ask", "wallet-refill", "wallet-rules": // chips (chips.go)
		h.walletMsg(c, in)
	case "queue-raise", "queue-lower", "queue-next", "queue-remove": // the mic queue (queue.go)
		if err := h.queueMsg(c, in); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
		}
	case "voice-move": // move someone to another room's call (Dev Notes #102)
		if err := h.moveVoice(c.who(), in.ID, in.RoomID); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
		}
	case "idle":
		h.setIdle(c, in.On)
	case "status":
		if err := h.store.SetStatus(c.who().ID, in.Text); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		h.memberChanged(c.who().ID)
	case "profile":
		if in.Profile == nil {
			in.Profile = &Profile{}
		}
		if err := h.store.SetProfile(c.who().ID, *in.Profile); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		h.memberChanged(c.who().ID)
	case "status-text": // a status message (Dev Notes #152)
		if err := h.store.SetNote(c.who().ID, in.Text); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		h.memberChanged(c.who().ID)
	case "call", "call-decline", "whisper":
		h.calls(c, in)
	case "emoji-delete":
		if err := h.store.RemoveEmoji(c.who(), in.Text); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		h.sendEmoji()
	case "member-clear": // members long gone, taken out of the record by this administrator's app (leave.go)
		h.clearOut(c, in.IDs)
	case "member-role", "member-remove", "bans", "unban", "role-save", "role-delete", "member-roles":
		h.moderate(c, in)
	case "room-files": // a room's files tab, on or off
		if err := h.store.setRoomFiles(c.who(), in.RoomID, in.On); err != nil {
			c.send <- encode(map[string]any{"type": "error", "error": err.Error()})
			return
		}
		h.sendRooms()
	case "table-add", "table-remove":
		h.tableAddRemove(c, in)
	case "table-open", "table-close", "table-op", "table-pointer":
		h.tableMsg(c, in)
	case "message", "edit", "delete", "react", "pin", "poll-vote", "poll-end", "dm-open", "dm-close", "typing", "room-unlock", "room-knock", "room-claim", "room-calls", "room-create", "room-update", "room-delete":
		h.chat(c, in)
	}
}

// share notes what a member shares in their call's room, and tells those
// who can see that room. Only in the room whose voice they're in, and only
// with the Share permission there.
func (h *Hub) share(c *client, in inMsg) {
	id := c.who().ID
	if in.On && !h.store.canIn(c.who(), in.RoomID, PermShare) {
		c.send <- encode(map[string]any{"type": "error", "error": errNoShare.Error()})
		in.On = false
	}
	h.mu.Lock()
	old, had := h.shares[id]
	on := in.On && (in.Kind == "screen" || in.Kind == "window" || in.Kind == "game" || in.Kind == "app") && in.RoomID != 0 && h.voice[id] == in.RoomID
	sh := shareInfo{MemberID: id, Kind: in.Kind, RoomID: in.RoomID, Title: in.Title}
	if on {
		h.shares[id] = sh
	} else {
		delete(h.shares, id)
	}
	h.mu.Unlock()
	if had && (!on || old.RoomID != sh.RoomID) {
		h.toRoom(old.RoomID, encode(map[string]any{"type": "share", "member_id": id, "on": false, "room_id": old.RoomID}))
	}
	if on {
		h.toRoom(sh.RoomID, encode(map[string]any{"type": "share", "member_id": id, "on": true, "kind": sh.Kind, "room_id": sh.RoomID, "title": sh.Title}))
	}
}

var errNoShare = errors.New("you can't share your screen here: your roles don't allow it")

// mayShare: whether a member may share: anywhere here, or in the call they're in.
func (h *Hub) mayShare(m Member) bool {
	h.mu.Lock()
	room := h.voice[m.ID]
	h.mu.Unlock()
	return h.store.can(m, PermShare) || (room != 0 && h.store.canIn(m, room, PermShare))
}

// camera notes that a member's camera is on in their call's room, or off,
// and tells those who can see that room (DESIGN.md 16.1). Only in the room
// whose voice they're in, and only with the Camera permission there. The
// picture goes straight from their PC to each person in the call.
func (h *Hub) camera(m Member, on bool, roomID int64) {
	on = on && roomID != 0 && h.store.canIn(m, roomID, PermVideo)
	h.mu.Lock()
	old, had := h.cameras[m.ID]
	if on && h.voice[m.ID] != roomID {
		on = false
	}
	if on {
		h.cameras[m.ID] = roomID
	} else {
		delete(h.cameras, m.ID)
	}
	h.mu.Unlock()
	if had && (!on || old != roomID) {
		h.toRoom(old, encode(map[string]any{"type": "camera", "member_id": m.ID, "on": false, "room_id": old}))
	}
	if on && (!had || old != roomID) {
		h.toRoom(roomID, encode(map[string]any{"type": "camera", "member_id": m.ID, "on": true, "room_id": roomID}))
	}
}

// checkCameras turns off the cameras of those whose roles no longer allow
// a camera in their call.
func (h *Hub) checkCameras() {
	h.mu.Lock()
	cams := make(map[int64]int64, len(h.cameras))
	for id, r := range h.cameras {
		cams[id] = r
	}
	h.mu.Unlock()
	for id, r := range cams {
		if m, ok := h.store.ByID(id); !ok || !h.store.canIn(m, r, PermVideo) {
			h.camera(Member{ID: id}, false, r)
		}
	}
}

// moderate handles the owner's and admins' tools.
func (h *Hub) moderate(c *client, in inMsg) {
	fail := func(err error) { c.send <- encode(map[string]any{"type": "error", "error": err.Error()}) }
	switch in.Type {
	case "member-role":
		m, err := h.store.SetRole(c.who(), in.ID, in.Text)
		if err != nil {
			fail(err)
			return
		}
		log.Printf("%s made %s %s", c.who().Name, m.Name, in.Text)
		h.rolesChanged([]int64{m.ID}) // what they may do now, and their rooms (admins see every room)
	case "member-remove":
		m, err := h.store.Remove(c.who(), in.ID, in.On)
		if err != nil {
			fail(err)
			return
		}
		why := "removed from this server by " + c.who().Name
		if in.On {
			why = "banned from this server by " + c.who().Name
		}
		log.Printf("%s %s", m.Name, why)
		h.kick(m.ID, why)
		h.broadcast(encode(map[string]any{"type": "member-removed", "id": m.ID}))
	case "bans":
		if !h.store.can(c.who(), PermBan) {
			fail(errors.New("only those who can ban see bans"))
			return
		}
		bans, err := h.store.Bans()
		if err != nil {
			fail(err)
			return
		}
		c.send <- encode(map[string]any{"type": "bans", "bans": bans})
	case "role-save", "role-delete", "member-roles":
		var err error
		var changed []int64
		switch in.Type {
		case "role-save":
			_, err = h.store.SaveRole(c.who(), in.RoleData)
		case "role-delete":
			err = h.store.DeleteRole(c.who(), in.ID)
		default:
			var m Member
			m, err = h.store.SetMemberRoles(c.who(), in.ID, in.RoleIDs)
			if err == nil {
				changed = append(changed, m.ID)
				log.Printf("%s gave %s roles %v", c.who().Name, m.Name, m.Roles)
			}
		}
		if err != nil {
			fail(err)
			return
		}
		h.rolesChanged(changed)
	case "unban":
		if !h.store.can(c.who(), PermBan) {
			fail(errors.New("only those who can ban lift bans"))
			return
		}
		if err := h.store.Unban(in.Text); err != nil {
			fail(err)
			return
		}
		bans, _ := h.store.Bans()
		c.send <- encode(map[string]any{"type": "bans", "bans": bans})
	}
}

// rolesChanged tells everyone the roles, and each member what they may do
// now (and their rooms: Administrator sees every room); members whose
// roles changed are sent anew.
func (h *Hub) rolesChanged(members []int64) {
	roles, _ := h.store.Roles()
	for _, id := range members {
		h.memberChanged(id)
	}
	h.mu.Lock()
	all := make([]*client, 0, len(h.clients))
	for _, cs := range h.clients {
		for c := range cs {
			all = append(all, c)
		}
	}
	h.mu.Unlock()
	for _, c := range all {
		select {
		case c.send <- encode(map[string]any{"type": "roles", "roles": roles, "my_perms": h.store.perms(c.who())}):
		default:
		}
	}
	h.sendRooms()
	h.refreshCalls()
}

// refreshCalls: after permissions, a room or who may go in it change, those in a
// call are held to them at once: out of it, no voice, no share, no camera.
// (The server has no voice to hold back: it says who may not speak, and every
// app in the call goes by it.)
func (h *Hub) refreshCalls() {
	h.mu.Lock()
	in := maps.Clone(h.voice)
	h.mu.Unlock()
	for id, r := range in {
		m, ok := h.store.ByID(id)
		if !ok {
			continue // (being removed: their connections end)
		}
		if h.noCall(m, r) != "" {
			why := "You're out of the call: your roles here don't let you be in it any more."
			switch {
			case !h.store.roomExists(r):
				why = "The call is over: its room was deleted."
			case h.store.canIn(m, r, PermView|PermConnect):
				why = "You're out of the call: you're not in that private room any more."
			}
			h.setVoice(m, 0)
			h.toMember(id, encode(map[string]any{"type": "voice-out", "room_id": r, "why": why}))
			continue
		}
		quiet, share := !h.store.canIn(m, r, PermSpeak), h.store.canIn(m, r, PermShare)
		h.mu.Lock()
		was := h.quiet[id]
		if h.voice[id] != r { // (left meanwhile)
			was = quiet
		} else if quiet {
			h.quiet[id] = true
		} else {
			delete(h.quiet, id)
		}
		_, sharing := h.shares[id]
		if sharing && !share {
			delete(h.shares, id)
		}
		h.mu.Unlock()
		if quiet {
			h.queueDrop(r, id) // (they'd hold up the line)
		}
		if was != quiet {
			h.toRoom(r, encode(map[string]any{"type": "voice-quiet", "member_id": id, "quiet": quiet}))
		}
		if sharing && !share {
			h.toRoom(r, encode(map[string]any{"type": "share", "member_id": id, "on": false, "room_id": r}))
		}
	}
	h.checkCameras()
}

// serveWS is the /api/ws endpoint.
func (h *Hub) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // the app isn't a web page
	if err != nil {
		return
	}
	conn.SetReadLimit(1 << 20)
	ctx := r.Context()

	authCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	_, b, err := conn.Read(authCtx)
	cancel()
	var in inMsg
	if err != nil || json.Unmarshal(b, &in) != nil || in.Type != "auth" {
		conn.Close(websocket.StatusPolicyViolation, "auth first")
		return
	}
	// An address that has tried too many unknown tokens is turned away
	// before its token is even looked at, so guessing gets nowhere.
	if badAuthTries.over(hostOf(r.RemoteAddr)) {
		conn.Close(4029, "too many tries: wait a minute")
		return
	}
	m, ok := h.store.ByToken(in.Token)
	if !ok {
		badAuthTries.note(hostOf(r.RemoteAddr))
		conn.Close(4001, "unknown member token")
		return
	}
	ip := hostOf(r.RemoteAddr)
	if h.store.banned(ip) {
		conn.Close(4003, errBanned.Error())
		return
	}
	// Everyone on the newest Eris (the owner's rule, DESIGN.md 16.14): an app
	// older than this server, or one from before this rule (it doesn't say
	// its version), is turned away until it has updated. Bots say so, and
	// are let in whatever their version.
	if !in.Bot && (in.Version == "" || newer(version, in.Version)) {
		log.Printf("%s turned away: their app is %q, this server %s (they update first)", m.Name, in.Version, version)
		conn.Close(4004, "update Eris to "+version)
		return
	}
	h.store.seen(m.ID, ip)
	c := &client{mem: m, send: make(chan []byte, 256), kick: make(chan string, 1), tok: hashToken(in.Token)}
	hello, err := h.hello(m)
	if err != nil {
		conn.Close(websocket.StatusInternalError, "")
		return
	}
	c.send <- hello
	// The address the member reaches us from: a member who isn't on this
	// server's PC or network offers it to players when they go live (their
	// helper can't know its own internet address).
	c.send <- encode(map[string]any{"type": "address", "ip": ip})
	h.add(c)
	h.due(c)
	defer h.remove(c)
	log.Printf("%s connected from %s", m.Name, r.RemoteAddr)

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		select {
		case <-h.done:
			conn.Close(websocket.StatusGoingAway, "the server is stopping")
			stop()
		case why := <-c.kick:
			conn.Close(4003, why)
			stop()
		case <-ctx.Done():
		}
	}()
	go func() { // writer
		ping := time.NewTicker(20 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-c.send:
				wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, msg)
				cancel()
				if err != nil {
					stop()
					return
				}
			case <-ping.C:
				pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				cancel()
				if err != nil {
					stop()
					return
				}
			}
		}
	}()
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			var ce websocket.CloseError
			if !errors.As(err, &ce) && ctx.Err() == nil {
				log.Printf("%s: %v", m.Name, err)
			}
			log.Printf("%s disconnected", m.Name)
			return
		}
		var in inMsg
		if json.Unmarshal(b, &in) == nil {
			h.handle(c, in)
		}
	}
}
