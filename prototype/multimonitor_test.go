package main

import (
	"testing"
	"time"
)

func TestDragAllowsSecondaryMonitorWithNegativeCoords(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// Primary work area 1920x1040; a monitor placed left of it makes the
	// virtual-desktop x range [-1920, 1920).
	p.setWorkArea(rect{0, 0, 1920, 1040})
	p.setMoveBounds(rect{-1920, 0, 1920, 1080})
	p.winX, p.winY = 500, 300
	t0 := time.Now()
	p.mouseDown(t0, 600, 400, 100, 100)
	p.updatePointer(t0.Add(10*time.Millisecond), -1700, 300)
	if !p.dragging || p.currentPose != "pick-up" {
		t.Fatalf("drag to secondary did not start: dragging=%v pose=%q", p.dragging, p.currentPose)
	}
	if p.winX != -1800 || p.winY != 200 {
		t.Fatalf("secondary-monitor drag position=(%d,%d), want (-1800,200)", p.winX, p.winY)
	}
	// Clamp to the far edge of the virtual desktop, not the primary work area.
	p.updatePointer(t0.Add(20*time.Millisecond), -5000, 100)
	if p.winX != -1920+8 || p.winY != 8 {
		t.Fatalf("virtual-desktop clamp=(%d,%d), want (%d,8)", p.winX, p.winY, -1920+8)
	}
	// Dragging back to the primary monitor is allowed too.
	p.updatePointer(t0.Add(30*time.Millisecond), 1700, 300)
	if p.winX != 1920-p.winW-8 || p.winY != 200 {
		t.Fatalf("drag back to primary=(%d,%d), want (%d,200)", p.winX, p.winY, 1920-p.winW-8)
	}
	// 回到原位 goes back to the primary work area's bottom-right corner.
	p.cancelMouse()
	p.resetPosition()
	if p.winX != 1920-p.winW-24 || p.winY != 1040-p.winH-24 {
		t.Fatalf("reset after secondary drag=(%d,%d), want primary bottom-right (%d,%d)",
			p.winX, p.winY, 1920-p.winW-24, 1040-p.winH-24)
	}
}

func TestVirtualScreenBoundsContainPrimaryWorkArea(t *testing.T) {
	wa := getWorkArea()
	vs := getVirtualScreenRect()
	if vs.Left > wa.Left || vs.Top > wa.Top || vs.Right < wa.Right || vs.Bottom < wa.Bottom {
		t.Fatalf("virtual screen %+v does not contain primary work area %+v", vs, wa)
	}
	if vs.Right <= vs.Left || vs.Bottom <= vs.Top {
		t.Fatalf("invalid virtual screen rect %+v", vs)
	}
}
