package vigem

// The driver's requests and their layouts (ViGEmBus Common.h). Kept apart
// from the Windows code so the layout test runs on any system: these sizes
// are the same on every 64-bit PC.

func ctl(function uint32) uint32 {
	const busExtender, writeData, buffered = 0x2A, 2, 0
	return busExtender<<16 | writeData<<14 | function<<2 | buffered
}

var (
	ioctlPlugin       = ctl(0x801)
	ioctlUnplug       = ctl(0x802)
	ioctlCheckVersion = ctl(0x803)
	ioctlWaitReady    = ctl(0x804)
	ioctlSubmitReport = ctl(0x801 + 0x201)
)

const commonVersion = 0x0001

type pluginTarget struct {
	Size, Serial, Type uint32
	Vendor, Product    uint16
}

type serialOnly struct{ Size, Serial uint32 }

type xusbReport struct {
	Buttons        uint16
	LT, RT         uint8
	LX, LY, RX, RY int16
}

type submitReport struct {
	Size, Serial uint32
	Report       xusbReport
}
