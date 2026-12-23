package main

import (
	"math"
	"testing"
)

func TestChangeDPIPreservesApparentSize(t *testing.T) {
	p, err := newPet(350, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.dpiScale = 1.75
	p.setWorkArea(rect{0, 0, 2880, 1716})
	p.setMoveBounds(rect{0, 0, 4800, 1800})
	p.placeDefault()
	if p.winW != 560 || p.winH != 585 || p.sizeBase != 350 {
		t.Fatalf("initial geometry=%dx%d base=%d, want 560x585 base350", p.winW, p.winH, p.sizeBase)
	}
	cx, cy := p.winX+p.winW/2, p.winY+p.winH/2
	if !p.changeDPI(96) {
		t.Fatal("changeDPI(96) reported no change")
	}
	if p.size != 200 || p.unit != 1 || p.winW != 320 || p.winH != 334 || p.sizeBase != 200 || p.dpiScale != 1 {
		t.Fatalf("after 96 DPI: size=%d unit=%v win=%dx%d base=%d scale=%v", p.size, p.unit, p.winW, p.winH, p.sizeBase, p.dpiScale)
	}
	if p.winX+p.winW/2 != cx || p.winY+p.winH/2 != cy {
		t.Fatalf("centre changed on DPI change: (%d,%d) -> (%d,%d)", cx, cy, p.winX+p.winW/2, p.winY+p.winH/2)
	}
	if !p.changeDPI(168) {
		t.Fatal("changeDPI(168) reported no change")
	}
	if p.size != 350 || p.winW != 560 || p.winH != 585 || p.sizeBase != 350 {
		t.Fatalf("after returning to 175%%: size=%d win=%dx%d base=%d", p.size, p.winW, p.winH, p.sizeBase)
	}
	if p.winX+p.winW/2 != cx || p.winY+p.winH/2 != cy {
		t.Fatalf("centre changed on DPI round trip")
	}
	// The small/medium/large preset base must be rescaled too.
	if got, _ := p.nextSize(); got != 210 {
		t.Fatalf("after DPI round trip, small preset=%d want 210 (350*0.6)", got)
	}
}

func TestChangeDPIDuringDragKeepsCursorAnchor(t *testing.T) {
	p, err := newPet(350, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.dpiScale = 1.75
	p.setWorkArea(rect{0, 0, 2880, 1716})
	p.setMoveBounds(rect{0, 0, 4800, 1800})
	p.winX, p.winY = 1000, 500
	p.pressing, p.dragging = true, true
	p.cursorScreenX, p.cursorScreenY = 1200, 700
	p.grabDX, p.grabDY = 200, 200
	p.dragLastX, p.dragLastY = 1200, 700
	p.dragVX, p.dragVY, p.dragAngle = 12, 5, 8

	if !p.changeDPI(96) {
		t.Fatal("changeDPI during drag returned false")
	}
	if p.size != 200 || p.winW != 320 || p.winH != 334 {
		t.Fatalf("drag rescale: size=%d win=%dx%d", p.size, p.winW, p.winH)
	}
	// Old window was 560x585; the grab point is scaled with the window box.
	wantGX := int(math.Round(200 * float64(320) / float64(560)))
	wantGY := int(math.Round(200 * float64(334) / float64(585)))
	if p.grabDX != wantGX || p.grabDY != wantGY {
		t.Fatalf("grab offset=(%d,%d), want scaled (%d,%d)", p.grabDX, p.grabDY, wantGX, wantGY)
	}
	if p.winX != p.cursorScreenX-p.grabDX || p.winY != p.cursorScreenY-p.grabDY {
		t.Fatalf("after DPI drag anchor win=(%d,%d), cursor=(%d,%d) grab=(%d,%d)",
			p.winX, p.winY, p.cursorScreenX, p.cursorScreenY, p.grabDX, p.grabDY)
	}
	if p.dragVX != 0 || p.dragVY != 0 || p.dragAngle != 0 {
		t.Fatalf("velocity/angle should reset on DPI change, got v=(%v,%v) angle=%v", p.dragVX, p.dragVY, p.dragAngle)
	}
	if !p.dragging || !p.pressing {
		t.Fatal("drag state should survive DPI change")
	}
}

func TestResetAfterMovingToLowerDPIMonitor(t *testing.T) {
	// Window is on a 100% secondary monitor with the 200px fallback size;
	// reset first scales back to primary 175% (350px), then places at the
	// primary work area's bottom-right corner.
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.dpiScale = 1
	p.setWorkArea(rect{0, 0, 2880, 1716})
	p.setMoveBounds(rect{0, 0, 4800, 1800})
	p.winX, p.winY = 3200, 600
	if !p.changeDPI(168) {
		t.Fatal("changeDPI(168) returned false")
	}
	p.resetPosition()
	wantX := 2880 - 560 - 24
	wantY := 1716 - 585 - 24
	if p.winX != wantX || p.winY != wantY {
		t.Fatalf("reset after DPI return=(%d,%d), want primary bottom-right (%d,%d)", p.winX, p.winY, wantX, wantY)
	}
}

// Guard that a bogus/zero DPI never changes anything.
func TestChangeDPIRejectsInvalid(t *testing.T) {
	p := &Pet{size: 200, sizeBase: 200, dpiScale: 1}
	if p.changeDPI(0) || p.changeDPI(-96) {
		t.Fatal("invalid DPI should be rejected")
	}
	if p.changeDPI(96) {
		t.Fatal("same DPI should be a no-op")
	}
}
