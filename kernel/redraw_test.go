package kernel

import (
	"testing"
	"time"
)

func TestExplicitFrameCancelsAndRearmsQuietTimer(t *testing.T) {
	k := &Kernel{opts: Options{QuietRedraw: time.Hour, Invalidate: func() {}}}
	t.Cleanup(func() {
		if k.lagTimer != nil {
			k.lagTimer.Stop()
		}
	})
	k.redrawSoon()
	first := k.lagTimer
	k.invalidate()
	if first == nil || first.Stop() || k.lagging.Load() {
		t.Fatal("quiet timer still pending")
	}
	k.redrawSoon()
	if k.lagTimer == nil || !k.lagging.Load() {
		t.Fatal("quiet fallback not rearmed")
	}
}
