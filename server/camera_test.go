package main

import "testing"

// A camera is on only in the room whose call its member is in, only with
// the Camera permission there, and ends with leaving that call or losing
// the permission (DESIGN.md 16.1).
func TestCameraFollowsTheCall(t *testing.T) {
	s, owner, other := chatStore(t)
	h := newHub(s)
	room := int64(1)
	h.camera(other, true, room)
	if len(h.cameras) != 0 {
		t.Fatal("a camera without being in the call")
	}
	h.setVoice(other, room)
	h.camera(other, true, room+1)
	if len(h.cameras) != 0 {
		t.Fatal("a camera in another room's call")
	}
	h.camera(other, true, room)
	if h.cameras[other.ID] != room {
		t.Fatalf("camera not on: %v", h.cameras)
	}
	if h.liveCount() != 0 {
		t.Fatal("a camera counted as streaming")
	}
	// Cameras taken away from everyone in that room: it goes off.
	roles, _ := s.Roles()
	if err := s.SetRoomPerms(owner, room, []RoomPerm{{Role: roles[0].ID, Deny: PermVideo}}); err != nil {
		t.Fatal(err)
	}
	h.checkCameras()
	if len(h.cameras) != 0 {
		t.Fatal("the camera outlived its permission")
	}
	h.camera(other, true, room)
	if len(h.cameras) != 0 {
		t.Fatal("a camera without the permission")
	}
	if err := s.SetRoomPerms(owner, room, nil); err != nil {
		t.Fatal(err)
	}
	h.camera(other, true, room)
	h.setVoice(other, 0)
	if len(h.cameras) != 0 {
		t.Fatal("the camera outlived its call")
	}
}

// The call itself carries only voices: no camera or share source, ever.
func TestCallCarriesOnlyVoices(t *testing.T) {
	for _, p := range []Perm{PermSpeak | PermVideo | PermShare, PermVideo | PermShare, ^Perm(0)} {
		for _, src := range sourcesFor(p) {
			if src != "microphone" {
				t.Fatalf("perms %b give %q in the call", p, src)
			}
		}
	}
}
