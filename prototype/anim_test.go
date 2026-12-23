package main

import (
	"image"
	"math"
	"testing"
	"time"
)

func nearly(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestBreatheAndSwayKeyframes(t *testing.T) {
	// Effective upstream values after the later "soft" CSS block wins:
	// breathe 3.4s / -4px, sway 6s / +1.2deg.
	if y := breatheY(epoch); math.Abs(y) > 1e-9 {
		t.Fatalf("breathe at phase 0 = %v, want 0", y)
	}
	if y := breatheY(epoch.Add(1700 * time.Millisecond)); !nearly(y, -4, 1e-6) {
		t.Fatalf("breathe at half period = %v, want -4", y)
	}
	if y := breatheY(epoch.Add(3400 * time.Millisecond)); math.Abs(y) > 1e-9 {
		t.Fatalf("breathe at full period = %v, want 0", y)
	}
	if d := swayDeg(epoch.Add(3 * time.Second)); !nearly(d, 1.2, 1e-6) {
		t.Fatalf("sway at half period = %v, want 1.2", d)
	}
	if d := swayDeg(epoch.Add(6 * time.Second)); math.Abs(d) > 1e-9 {
		t.Fatalf("sway at full period = %v, want 0", d)
	}
}

func TestActionKeyframesStartAndEndNeutral(t *testing.T) {
	for _, k := range []actionKind{actionHop, actionSquint, actionReact, actionSpin} {
		start := sampleAction(k, 0)
		if !nearly(start.ty, 0, 1e-9) || !nearly(start.sx, 1, 1e-9) || !nearly(start.sy, 1, 1e-9) || !nearly(start.rot, 0, 1e-9) {
			t.Fatalf("%v start not neutral: %+v", k, start)
		}
		end := sampleAction(k, 1)
		wantRot := 0.0
		if k == actionSpin {
			wantRot = 360
		}
		if !nearly(end.ty, 0, 1e-9) || !nearly(end.sx, 1, 1e-9) || !nearly(end.rot, wantRot, 1e-6) {
			t.Fatalf("%v end not neutral-equivalent: %+v", k, end)
		}
	}

	// The react curve overshoots its -12px keyframe because of the >1
	// cubic-bezier control point (the springy pop).
	minTy := 0.0
	for i := 0; i <= 1000; i++ {
		if ty := sampleAction(actionReact, float64(i)/1000).ty; ty < minTy {
			minTy = ty
		}
	}
	if minTy > -12.05 {
		t.Fatalf("react should overshoot -12px, got min ty %v", minTy)
	}
}

func TestSwapMotionHidesAtHeaviestPoint(t *testing.T) {
	if m := swapMotion(0); m.ty != 0 || m.sx != 1 || m.sy != 1 {
		t.Fatalf("swap start = %+v, want neutral", m)
	}
	nearPeak := swapMotion(poseHideDur - time.Millisecond)
	if nearPeak.ty < 10.4 || nearPeak.sx > 0.89 {
		t.Fatalf("expected squash near hide end, got %+v", nearPeak)
	}
	popStart := swapMotion(poseHideDur)
	if popStart.ty != 18 || popStart.sx != 0.88 || popStart.sy != 0.94 {
		t.Fatalf("pop start = %+v, want ty18 sx.88 sy.94", popStart)
	}
	if m := swapMotion(poseHideDur + posePopDur); m.ty != 0 || m.sx != 1 {
		t.Fatalf("swap end = %+v, want neutral", m)
	}
}

func TestHitZonesMatchUpstreamTable(t *testing.T) {
	cases := []struct {
		x, y float64
		want string
	}{
		{0.50, 0.10, "head"},
		{0.50, 0.60, "belly"},
		{0.50, 0.90, "tail"},
		{0.05, 0.90, "tail"}, // tail spans the full x range
		{0.50, 0.78, "tail"}, // tail boundary, checked first
		{0.50, 0.45, "head"}, // inclusive shared edge, head before belly
		{0.50, 0.46, "belly"},
		{0.82, 0.60, "belly"},
		{0.83, 0.60, "head"}, // miss falls back to head
		{0.05, 0.60, "head"},
	}
	for _, c := range cases {
		if got := hitZone(c.x, c.y); got != c.want {
			t.Errorf("hitZone(%v,%v)=%q want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestAffineInverseRoundTrip(t *testing.T) {
	m := affineTranslate(30, 40).
		mul(affineRotate(-17, 123, 145)).
		mul(affineScale(1.1, 0.9, 123, 145))
	inv, ok := m.invert()
	if !ok {
		t.Fatal("invert failed")
	}
	for _, p := range [][2]float64{{0, 0}, {200, 200}, {37.5, 149.25}} {
		x, y := m.apply(p[0], p[1])
		bx, by := inv.apply(x, y)
		if !nearly(bx, p[0], 1e-7) || !nearly(by, p[1], 1e-7) {
			t.Fatalf("roundtrip %v -> %v -> %v", p, [2]float64{x, y}, [2]float64{bx, by})
		}
	}
}

func TestDragStateMachine(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.setWorkArea(rect{0, 0, 1920, 1040})
	p.winX, p.winY = 500, 300
	t0 := time.Now()

	p.mouseDown(t0, 600, 400, 100, 100)
	p.updatePointer(t0.Add(10*time.Millisecond), 620, 405)
	if !p.dragging || p.currentPose != "pick-up" {
		t.Fatalf("drag should start: dragging=%v pose=%q", p.dragging, p.currentPose)
	}
	if p.winX != 520 || p.winY != 305 {
		t.Fatalf("first drag position=(%d,%d), want (520,305)", p.winX, p.winY)
	}
	// The frame timer and WM_MOUSEMOVE both call updatePointer. While the
	// cursor is stationary those repeated absolute samples must be a no-op:
	// they must not zero the tilt/velocity or move the window.
	for i := 0; i < 5; i++ {
		p.updatePointer(t0.Add(time.Duration(11+i)*time.Millisecond), 620, 405)
	}
	if p.winX != 520 || p.winY != 305 || !nearly(p.dragAngle, 16, 1e-9) || !nearly(p.dragVX, 20, 1e-9) {
		t.Fatalf("stationary pointer tick changed drag state: pos=(%d,%d) angle=%v vx=%v",
			p.winX, p.winY, p.dragAngle, p.dragVX)
	}
	p.updatePointer(t0.Add(20*time.Millisecond), 660, 420)
	if p.winX != 560 || p.winY != 320 {
		t.Fatalf("drag position=(%d,%d), want (560,320)", p.winX, p.winY)
	}
	if !nearly(p.dragAngle, 16, 1e-9) { // 40px * 1.1 -> clamped to 16deg
		t.Fatalf("drag angle=%v, want 16", p.dragAngle)
	}
	p.mouseUp(t0.Add(30*time.Millisecond), 660, 420)
	if p.dragging || p.pressing || p.currentPose != "idle-cute" {
		t.Fatalf("after release dragging=%v pressing=%v pose=%q", p.dragging, p.pressing, p.currentPose)
	}
	// Velocity was 40,15 CSS px/event: clamped step (70,36); rotation 20deg.
	if p.winX != 630 || p.winY != 356 {
		t.Fatalf("release position=(%d,%d), want (630,356)", p.winX, p.winY)
	}
	if p.settle == nil || !nearly(p.settle.fromDeg, 20, 1e-9) {
		t.Fatalf("settle=%+v, want 20deg rotation back", p.settle)
	}
}

func TestDragSyncUsesAbsoluteCursorWithoutFeedback(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.setWorkArea(rect{0, 0, 3000, 2000})
	p.winX, p.winY = 500, 300
	a := newWinApp(p, 0)
	t0 := time.Now()

	// WndProc's WM_LBUTTONDOWN path reads the same absolute cursor as the timer.
	a.readCursor = func() (int, int) { return 600, 400 }
	cx, cy := a.readCursor()
	p.mouseDown(t0, cx, cy, 100, 100)
	if p.grabDX != 100 || p.grabDY != 100 {
		t.Fatalf("grab offset=(%d,%d), want (100,100)", p.grabDX, p.grabDY)
	}

	// Simulate 100 timer ticks while the mouse travels diagonally at 5px/tick.
	// Each tick also calls syncPointer twice as a queued WM_MOUSEMOVE would.
	// The absolute cursor is the only input: position must track it exactly and
	// must never accumulate stale window-relative mouse coordinates.
	for i := 1; i <= 100; i++ {
		x, y := 600+i*5, 400+i*3
		a.readCursor = func() (int, int) { return x, y }
		now := t0.Add(time.Duration(i) * 5 * time.Millisecond)
		a.syncPointer(now)
		a.syncPointer(now.Add(time.Millisecond))
		if p.winX != x-100 || p.winY != y-100 {
			t.Fatalf("tick %d: window=(%d,%d), want cursor-grab=(%d,%d)", i, p.winX, p.winY, x-100, y-100)
		}
		if p.winX < 500 || p.winX > 1100 {
			t.Fatalf("tick %d: window drifted outside expected drag range: x=%d", i, p.winX)
		}
	}
	// One more absolute-position sample (same cursor) must not change anything.
	beforeX, beforeY := p.winX, p.winY
	a.syncPointer(t0.Add(600 * time.Millisecond))
	if p.winX != beforeX || p.winY != beforeY {
		t.Fatalf("stationary sample moved window from (%d,%d) to (%d,%d)", beforeX, beforeY, p.winX, p.winY)
	}
	a.readCursor = func() (int, int) { return 800, 500 }
	cx, cy = a.syncPointer(t0.Add(610 * time.Millisecond))
	p.mouseUp(t0.Add(610*time.Millisecond), cx, cy)
	if p.dragging || p.pressing {
		t.Fatalf("mouseUp should end drag: dragging=%v pressing=%v", p.dragging, p.pressing)
	}
}

func TestRenderFrameHasVisiblePoseAndTransparentMargins(t *testing.T) {
	p, err := newPet(160, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.setWorkArea(rect{0, 0, 1920, 1040})
	p.winX, p.winY = 100, 100
	p.cursorScreenX = p.winX + p.offsetX + p.size/2
	p.cursorScreenY = p.winY + p.offsetY + p.size/2
	p.updateGaze()
	dst := image.NewRGBA(image.Rect(0, 0, p.winW, p.winH))
	renderFrame(p, epoch.Add(850*time.Millisecond), dst)

	opaque := 0
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] > 0 {
			opaque++
		}
	}
	if opaque < 2000 {
		t.Fatalf("too few visible pose pixels: %d", opaque)
	}
	if dst.Pix[3] != 0 {
		t.Fatalf("top-left corner should be transparent, alpha=%d", dst.Pix[3])
	}
}
