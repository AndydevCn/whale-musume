package main

import (
	"testing"
	"time"
)

func TestMenuMoodInteractions(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		trigger    func(time.Time)
		pose       string
		hardSwitch bool
	}{
		{"feed", p.feed, "eat", true},
		{"poke", p.poke, "angry", true},
		{"praise", p.praise, "tail-swing", false}, // upstream passes animate=true → soft swap
	}
	for i, c := range cases {
		// Reset the bits mutated by the previous sub-case.
		p.moodPose, p.moodUntil, p.swap, p.action = "", time.Time{}, nil, nil
		p.settle, p.bounce, p.particles = nil, nil, nil
		p.currentPose = p.basePose

		now := time.Now().Add(time.Duration(i) * time.Hour)
		c.trigger(now)
		if p.moodPose != c.pose {
			t.Fatalf("%s: moodPose=%q want %q", c.name, p.moodPose, c.pose)
		}
		if !p.moodUntil.Equal(now.Add(3 * time.Second)) {
			t.Fatalf("%s: mood deadline=%v want +3s", c.name, p.moodUntil.Sub(now))
		}
		if len(p.particles) == 0 {
			t.Fatalf("%s: expected some particles", c.name)
		}
		if c.hardSwitch {
			if p.currentPose != c.pose {
				t.Fatalf("%s: currentPose=%q want immediate %q", c.name, p.currentPose, c.pose)
			}
		} else if p.swap == nil || p.swap.to != c.pose {
			t.Fatalf("%s: expected soft swap to %q, swap=%+v", c.name, c.pose, p.swap)
		}
	}
}

func TestMoodExpiresBackToIdle(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p.feed(now)
	p.tick(now.Add(1500 * time.Millisecond))
	if p.moodPose != "eat" || p.currentPose != "eat" {
		t.Fatalf("mid-mood: mood=%q pose=%q", p.moodPose, p.currentPose)
	}
	p.tick(now.Add(3 * time.Second))
	if p.moodPose != "" || p.swap == nil || p.swap.to != p.basePose {
		t.Fatalf("at expiry: mood=%q swap=%+v, want soft swap back to idle", p.moodPose, p.swap)
	}
	p.tick(now.Add(3*time.Second + 150*time.Millisecond))
	if p.currentPose != p.basePose {
		t.Fatalf("after soft swap: pose=%q want idle", p.currentPose)
	}
}

func TestSizeCyclePresets(t *testing.T) {
	p := &Pet{size: 200, sizeBase: 200}
	wantSizes := []int{120, 150, 200, 200, 120}
	wantNames := []string{"小", "中", "大", "自适应", "小"}
	for i := range wantSizes {
		got, name := p.nextSize()
		if got != wantSizes[i] || name != wantNames[i] {
			t.Fatalf("step %d: got (%d,%q), want (%d,%q)", i, got, name, wantSizes[i], wantNames[i])
		}
	}
	// A 330px startup size (e.g. -size 330) scales the same presets.
	q := &Pet{size: 330, sizeBase: 330}
	want := []int{198, 248, 330, 330}
	for i, w := range want {
		if got, _ := q.nextSize(); got != w {
			t.Fatalf("330 base step %d: got %d want %d", i, got, w)
		}
	}
	// Small startup sizes must not go below the supported 120px floor.
	r := &Pet{size: 130, sizeBase: 130}
	for i := 0; i < 3; i++ {
		if got, _ := r.nextSize(); got < 120 {
			t.Fatalf("size floor violated at step %d: %d", i, got)
		}
	}
}

func TestResizePoseGeometryAndResetPosition(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.setWorkArea(rect{0, 0, 1920, 1040})
	p.placeDefault()
	if p.winW != 320 || p.winH != 334 {
		t.Fatalf("initial window=%dx%d, want 320x334", p.winW, p.winH)
	}
	centerX, centerY := p.winX+p.winW/2, p.winY+p.winH/2
	if err := p.resizePose(120); err != nil {
		t.Fatal(err)
	}
	if p.size != 120 || p.unit != 0.6 || p.winW != 192 || p.winH != 200 {
		t.Fatalf("after resize: size=%d unit=%v window=%dx%d, want 120 .6 192x200", p.size, p.unit, p.winW, p.winH)
	}
	if p.winX+p.winW/2 != centerX || p.winY+p.winH/2 != centerY {
		t.Fatalf("centre drifted: (%d,%d) -> (%d,%d)", centerX, centerY, p.winX+p.winW/2, p.winY+p.winH/2)
	}
	if p.poses["eat"] == nil || p.poses["eat"].Bounds().Dx() != 120 {
		t.Fatalf("pose cache was not rebuilt at 120px")
	}
	p.resetPosition()
	if p.winX != 1920-192-24 || p.winY != 1040-200-24 {
		t.Fatalf("reset position=(%d,%d), want (%d,%d)", p.winX, p.winY, 1920-192-24, 1040-200-24)
	}
}
