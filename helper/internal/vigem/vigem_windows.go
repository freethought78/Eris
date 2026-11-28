// Package vigem plugs a virtual Xbox 360 controller into Windows through
// the ViGEmBus driver (nefarius/ViGEmBus, installed once with admin
// rights), talking to the driver directly as its own client library does:
// no extra DLL to ship. Games see a wired Xbox 360 controller. It's
// unplugged when Close is called or this program ends.
//
// Base level: written from the driver's documented interface and checked to
// build; not yet tried against the real driver (no Windows PC here).
package vigem

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/freethought78/eris/helper/internal/pad"
	"golang.org/x/sys/windows"
)

// The driver's device interface.
var busGUID = windows.GUID{Data1: 0x96E42B22, Data2: 0xF5E9, Data3: 0x42F8, Data4: [8]byte{0xB0, 0x43, 0xED, 0x0F, 0x93, 0x2F, 0x01, 0x4F}}

// ErrNoDriver means ViGEmBus isn't installed.
var ErrNoDriver = errors.New("controller support isn't installed on this PC: install ViGEmBus once (https://github.com/nefarius/ViGEmBus/releases), then go live again")

// Pad is one virtual controller.
type Pad struct {
	mu     sync.Mutex
	h      windows.Handle
	serial uint32
	last   xusbReport
	sent   bool
}

func call(h windows.Handle, code uint32, in unsafe.Pointer, size uint32) error {
	var n uint32
	return windows.DeviceIoControl(h, code, (*byte)(in), size, nil, 0, &n, nil)
}

// Create plugs in a new virtual Xbox 360 controller.
func Create(string) (*Pad, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &busGUID, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil || len(paths) == 0 || paths[0] == "" {
		return nil, ErrNoDriver
	}
	name, err := windows.UTF16PtrFromString(paths[0])
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("opening the controller driver: %w", err)
	}
	v := serialOnly{Size: uint32(unsafe.Sizeof(serialOnly{})), Serial: commonVersion}
	if err := call(h, ioctlCheckVersion, unsafe.Pointer(&v), v.Size); err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("the controller driver is a version Eris doesn't know: %w", err)
	}
	// The first free slot (1, 2, ...), as the driver's own client does.
	for serial := uint32(1); serial <= 16; serial++ {
		t := pluginTarget{Size: uint32(unsafe.Sizeof(pluginTarget{})), Serial: serial, Type: 0, Vendor: 0x045E, Product: 0x028E}
		if call(h, ioctlPlugin, unsafe.Pointer(&t), t.Size) != nil {
			continue
		}
		w := serialOnly{Size: uint32(unsafe.Sizeof(serialOnly{})), Serial: serial}
		_ = call(h, ioctlWaitReady, unsafe.Pointer(&w), w.Size) // older drivers don't have it
		return &Pad{h: h, serial: serial}, nil
	}
	windows.CloseHandle(h)
	return nil, errors.New("no free controller slot in the controller driver")
}

// xinput button bits, in the order of pad's bits (A..Right).
var buttonBits = []uint16{
	0x1000, 0x2000, 0x4000, 0x8000, // A B X Y
	0x0100, 0x0200, // LB RB
	0x0020, 0x0010, 0x0400, // Back Start Guide
	0x0040, 0x0080, // LS RS
	0x0001, 0x0002, 0x0004, 0x0008, // Up Down Left Right
}

// Apply sends the controller's state (when it changed).
func (p *Pad) Apply(s pad.State) error {
	r := xusbReport{LT: s.LT, RT: s.RT, LX: s.LX, LY: s.LY, RX: s.RX, RY: s.RY}
	for i, bit := range buttonBits {
		if s.Buttons&(1<<i) != 0 {
			r.Buttons |= bit
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return errors.New("controller unplugged")
	}
	if p.sent && r == p.last {
		return nil
	}
	sr := submitReport{Size: uint32(unsafe.Sizeof(submitReport{})), Serial: p.serial, Report: r}
	if err := call(p.h, ioctlSubmitReport, unsafe.Pointer(&sr), sr.Size); err != nil {
		return err
	}
	p.last, p.sent = r, true
	return nil
}

// Close unplugs the controller.
func (p *Pad) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return nil
	}
	u := serialOnly{Size: uint32(unsafe.Sizeof(serialOnly{})), Serial: p.serial}
	_ = call(p.h, ioctlUnplug, unsafe.Pointer(&u), u.Size)
	err := windows.CloseHandle(p.h)
	p.h = 0
	return err
}
