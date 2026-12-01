package main

import "testing"

func TestUpfront(t *testing.T) {
	yes, no := true, false
	base := upInputs{CapW: 2560, CapH: 1440, CapFPS: 60, HWEnc: true, MaxKbps: 0}
	cases := []struct {
		name       string
		in         func(upInputs) upInputs
		h, fps     int
		minK, maxK int
	}{
		{"fast line, big screen: 1440p60 at 0.1 bits a pixel", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			return i
		}, 1440, 60, 22000, 22200},
		{"their 1080p screen", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 1920, H: 1080, Hz: 144, HW: &yes}
			return i
		}, 1080, 60, 12400, 12500},
		{"20 Mbps line: 10 for the picture, 1080p (1440p would be 0.045 bits a pixel)", func(i upInputs) upInputs {
			i.LineKbps, i.View = 20000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			return i
		}, 1080, 60, 10000, 10000},
		{"a second share: 11 Mbps left beside the 11 already watched", func(i upInputs) upInputs {
			// Half of what's left is 5.5; all of them within 75% of 22 is 5.5 too.
			i.LineKbps, i.View = 11000, viewerSpecs{W: 1920, H: 1080, Hz: 60, HW: &yes, Busy: 11000}
			return i
		}, 900, 60, 5500, 5500},
		{"a third share: nothing left within 75% of the line, so the least: 360p30", func(i upInputs) upInputs {
			i.LineKbps, i.View = 5500, viewerSpecs{W: 1920, H: 1080, Hz: 60, HW: &yes, Busy: 16500}
			return i
		}, 360, 30, 500, 500},
		{"8 Mbps line", func(i upInputs) upInputs {
			i.LineKbps, i.View = 8000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			return i
		}, 720, 60, 4000, 4000},
		{"2 Mbps line: frame rate kept, small picture", func(i upInputs) upInputs {
			i.LineKbps, i.View = 2000, viewerSpecs{W: 1920, H: 1080, Hz: 60}
			return i
		}, 360, 60, 1000, 1000},
		{"software decoding: 1080", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &no, Cores: 8}
			return i
		}, 1080, 60, 12400, 12500},
		{"their 30 Hz screen", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 2560, H: 1440, Hz: 30, HW: &yes}
			return i
		}, 1440, 30, 11000, 11100},
		{"500 kbps line: 30 fps", func(i upInputs) upInputs {
			i.LineKbps, i.View = 1000, viewerSpecs{W: 1920, H: 1080, Hz: 60}
			return i
		}, 360, 30, 500, 500},
		{"slow encoder: within half a frame", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			i.EncMs, i.EncH = 12, 1440 // 12 ms at 1440: 8.3 ms allowed -> ~1197 lines
			return i
		}, 1200, 60, 15300, 15400},
		{"set by hand", func(i upInputs) upInputs {
			i.LineKbps, i.View = 100000, viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			i.FixH, i.FixKbps, i.FixFPS = 1080, 8000, 30
			return i
		}, 1080, 30, 8000, 8000},
		{"no line test", func(i upInputs) upInputs {
			i.View = viewerSpecs{W: 2560, H: 1440, Hz: 60, HW: &yes}
			return i
		}, 1080, 60, 8000, 8000},
	}
	for _, c := range cases {
		got := upfront(c.in(base))
		if got.Rung.H != c.h || got.FPS != c.fps || got.Kbps < c.minK || got.Kbps > c.maxK {
			t.Errorf("%s: got %dx%d at %d fps, %d kbps; want %d lines at %d fps, %d-%d kbps\n%v", c.name, got.Rung.W, got.Rung.H, got.FPS, got.Kbps, c.h, c.fps, c.minK, c.maxK, got.Why)
		}
	}
}
