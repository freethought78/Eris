package avenc

import (
	"testing"
	"time"
)

func TestKeys(t *testing.T) {
	defer byClock.Store(false)
	t0 := time.Now()
	k := &keys{roomy: true}
	k.after(true, t0)
	k.want.Store(true)
	if k.ask(t0.Add(100 * time.Millisecond)) {
		t.Fatal("two big keyframes 100 ms apart")
	}
	if !k.ask(t0.Add(301*time.Millisecond)) || k.ask(t0.Add(302*time.Millisecond)) {
		t.Fatal("the one held back should come once")
	}
	k.after(false, t0)
	k.after(true, t0)
	if k.waiting != 0 || k.failed {
		t.Fatal("it came")
	}
	p := &keys{} // with a player: at once
	p.after(true, t0)
	p.want.Store(true)
	if !p.ask(t0.Add(time.Millisecond)) {
		t.Fatal("a player waits for a keyframe")
	}
	for range keyWait {
		p.after(false, t0)
	}
	if !p.failed || !byClock.Load() {
		t.Fatal("an encoder that makes none when asked wasn't noticed")
	}
}
