//go:build linux

package avenc

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

// TestCapture captures and encodes as a share does, for tools/tear-test. Only run when told what:
// ERIS_CAP="DISPLAY W H OUTW OUTH FPS SECONDS WINDOW ENCODER FILE" (the H.264 goes to FILE).
func TestCapture(t *testing.T) {
	var d, encoder, file string
	var w, h, ow, oh, fps int
	var secs float64
	if n, _ := fmt.Sscan(os.Getenv("ERIS_CAP"), &d, &w, &h, &ow, &oh, &fps, &secs, &Window, &encoder, &file); n != 10 {
		t.Skip("ERIS_CAP isn't set")
	}
	enc, err := New(d, w, h, 0, 0, ow, oh, fps, 20000, encoder)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	var took []float64
	start := time.Now()
	for time.Since(start).Seconds() < secs {
		if err := enc.Grab(); err != nil {
			t.Fatalf("after %d pictures: %v", len(took), err)
		}
		t0 := time.Now()
		au, _, err := enc.Encode()
		if err != nil {
			t.Fatal(err)
		}
		took = append(took, float64(time.Since(t0).Microseconds())/1000)
		out.Write(au)
	}
	sort.Float64s(took)
	t.Logf("snapshot %v, %s: %d pictures in %.1f s, %.1f ms to encode one", enc.e.snap != nil, enc.Name, len(took), time.Since(start).Seconds(), took[len(took)/2])
}
