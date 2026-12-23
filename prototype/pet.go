package main

import (
	"image"
	"log"
	"math"
	"math/rand"
	"time"
)

// Pet owns all animation state. Win32 only supplies a clock, a cursor and four
// mouse events; every visual decision lives in this file and anim.go.
type Pet struct {
	poses map[string]*image.RGBA

	// Window geometry. offsetX/offsetY place the square pose frame inside the
	// slightly larger transparent layered window. unit is the CSS-pixel scale
	// relative to the upstream 200px frame: sizes and distances scale together.
	size, offsetX, offsetY int
	winW, winH             int
	unit                   float64
	sizeBase               int     // startup size; base for the small/medium/large presets
	sizeMode               int     // 0 auto, 1 small, 2 medium, 3 large
	dpiScale               float64 // scale of the monitor currently hosting the pet (96 DPI = 1.0)
	winX, winY             int
	workLeft, workTop      int
	workRight, workBottom  int
	// Union of all monitors (virtual desktop) allowed for dragging. The first
	// four bounds above stay the primary work area, used for 回到原位.
	moveLeft, moveTop     int
	moveRight, moveBottom int

	// Pose state
	basePose    string
	currentPose string
	moodPose    string
	moodUntil   time.Time
	swap        *poseSwap
	action      *actionState
	settle      *settleState
	bounce      *bounceState

	// Particles
	particles []particle

	// Right-click dialogue bubble (text + timing; the rendered sprite is a cache)
	bubbleText   string
	bubbleStart  time.Time
	bubbleHideAt time.Time
	bubbleCache  *bubbleRenderCache

	// Mouse / drag
	pressing                      bool
	mouseDownScreenX, mouseDownSy int
	mouseDownLocalX, mouseDownLy  float64
	grabDX, grabDY                int
	dragLastX, dragLastY          int
	dragging                      bool
	dragAngle                     float64
	dragVX, dragVY                float64
	cursorScreenX, cursorScreenY  int

	// Gaze-follow values (-4..4 px, -3..3 px, small rotation)
	gazeX, gazeY, gazeRot float64

	// Click history
	headClicks     []time.Time
	lastTriple     time.Time
	celebrateUntil time.Time

	// Timing
	start        time.Time
	rng          *rand.Rand
	nextMicro    time.Time
	nextMood     time.Time
	demo         bool
	demoIndex    int
	demoInterval time.Duration
	nextDemo     time.Time
	verbose      bool
}

type poseSwap struct {
	to       string
	start    time.Time
	switched bool
}

type actionState struct {
	kind  actionKind
	start time.Time
	dur   time.Duration
}

type settleState struct {
	start   time.Time
	fromDeg float64
	dur     time.Duration
}

type bounceState struct {
	start time.Time
}

func (p *Pet) logf(format string, args ...any) {
	if p.verbose {
		log.Printf(format, args...)
	}
}

func geometryFor(size int) (unit float64, offsetX, offsetY, winW, winH int) {
	unit = float64(size) / 200.0
	// The layered window is larger than the pose frame: 320 CSS px wide and
	// room above the frame for a 3-line bubble + drop shadow. Alpha=0 padding
	// is click-through under UpdateLayeredWindow, so it does not enlarge the
	// clickable area.
	offsetX = int(math.Round(60 * unit))
	offsetY = int(math.Round(120 * unit))
	bottomMargin := int(math.Round(14 * unit))
	return unit, offsetX, offsetY, offsetX*2 + size, offsetY + size + bottomMargin
}

func newPet(size int, demo bool, verbose bool) (*Pet, error) {
	poses, err := loadPoses(size)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	unit, offsetX, offsetY, winW, winH := geometryFor(size)
	p := &Pet{
		poses:       poses,
		size:        size,
		unit:        unit,
		offsetX:     offsetX,
		offsetY:     offsetY,
		winW:        winW,
		winH:        winH,
		sizeBase:    size,
		dpiScale:    1,
		basePose:    "idle-cute",
		currentPose: "idle-cute",
		start:       now,
		rng:         rand.New(rand.NewSource(now.UnixNano())),
		demo:        demo,
		verbose:     verbose,
	}
	p.nextMicro = now.Add(p.randBetween(18*time.Second, 28*time.Second))
	p.nextMood = now.Add(p.randBetween(35*time.Second, 60*time.Second))
	if demo {
		p.demoInterval = 2400 * time.Millisecond
		p.nextDemo = now.Add(900 * time.Millisecond)
	}
	return p, nil
}

func (p *Pet) randBetween(lo, hi time.Duration) time.Duration {
	if hi <= lo {
		return lo
	}
	return lo + time.Duration(p.rng.Int63n(int64(hi-lo)))
}

func (p *Pet) setWorkArea(r rect) {
	p.workLeft, p.workTop = int(r.Left), int(r.Top)
	p.workRight, p.workBottom = int(r.Right), int(r.Bottom)
	// Unit tests call only setWorkArea. Default the movable area to that
	// rectangle; main() widens it to the virtual desktop for multi-monitor.
	p.moveLeft, p.moveTop, p.moveRight, p.moveBottom = int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)
}

func (p *Pet) setMoveBounds(r rect) {
	p.moveLeft, p.moveTop = int(r.Left), int(r.Top)
	p.moveRight, p.moveBottom = int(r.Right), int(r.Bottom)
}

func (p *Pet) placeDefault() {
	p.winX = p.workRight - p.winW - 24
	p.winY = p.workBottom - p.winH - 24
	p.clampPosition()
}

func (p *Pet) clampPosition() {
	p.winX = clampInt(p.winX, p.moveLeft+8, p.moveRight-p.winW-8)
	p.winY = clampInt(p.winY, p.moveTop+8, p.moveBottom-p.winH-8)
}

// nextSize advances 自适应 → 小 → 中 → 大 → 自适应, mirroring the upstream
// context-menu cycle (120 / 150 / 200 logical px followed by auto). Our auto
// preset is the startup size, so it also works after a custom -size.
func (p *Pet) nextSize() (int, string) {
	p.sizeMode = (p.sizeMode + 1) % 4
	base := p.sizeBase
	if base <= 0 {
		base = p.size
	}
	var px int
	var name string
	switch p.sizeMode {
	case 1:
		px, name = int(math.Round(float64(base)*120/200)), "小"
	case 2:
		px, name = int(math.Round(float64(base)*150/200)), "中"
	case 3:
		px, name = base, "大"
	default:
		px, name = base, "自适应"
	}
	if px < 120 {
		px = 120
	}
	return px, name
}

// resizePose reloads/re-scales the embedded poses for newSize and recalculates
// window geometry while keeping the window centre in place.
func (p *Pet) resizePose(newSize int) error {
	if newSize == p.size {
		return nil
	}
	poses, err := loadPoses(newSize)
	if err != nil {
		return err
	}
	unit, offsetX, offsetY, winW, winH := geometryFor(newSize)
	centerX, centerY := p.winX+p.winW/2, p.winY+p.winH/2
	p.poses = poses
	p.size = newSize
	p.unit = unit
	p.offsetX, p.offsetY = offsetX, offsetY
	p.winW, p.winH = winW, winH
	p.winX = centerX - winW/2
	p.winY = centerY - winH/2
	p.clampPosition()
	p.particles = nil // old particles were placed for the old geometry
	p.bubbleText = "" // old bubble cache was sized for the old unit
	p.bubbleCache = nil
	return nil
}

// changeDPI re-renders the pet at the same apparent (logical) size on a
// monitor with a different DPI. It scales both the current pose frame and the
// preset base, keeping the window centre anchored. During an active drag the
// cursor grab point is scaled with the window so the pet stays under the same
// spot of the cursor while crossing the monitor boundary.
func (p *Pet) changeDPI(dpi int) bool {
	if dpi <= 0 {
		return false
	}
	if p.dpiScale <= 0 {
		p.dpiScale = 1
	}
	newScale := float64(dpi) / 96
	if math.Abs(newScale-p.dpiScale) < 1e-6 {
		return false
	}
	ratio := newScale / p.dpiScale
	oldW, oldH := p.winW, p.winH
	oldSize := p.size
	newSize := int(math.Round(float64(p.size) * ratio))
	newBase := int(math.Round(float64(p.sizeBase) * ratio))
	if newSize < 32 {
		newSize = 32
	}
	if newBase < 32 {
		newBase = 32
	}
	oldScale := p.dpiScale
	if err := p.resizePose(newSize); err != nil {
		p.logf("changeDPI(%d): resizePose: %v", dpi, err)
		return false
	}
	p.sizeBase = newBase
	p.dpiScale = newScale
	if p.dragging {
		// Keep the same logical point under the cursor: scale grab offsets by
		// the window box ratio, then re-anchor at the last absolute cursor.
		p.grabDX = int(math.Round(float64(p.grabDX) * float64(p.winW) / float64(oldW)))
		p.grabDY = int(math.Round(float64(p.grabDY) * float64(p.winH) / float64(oldH)))
		p.winX = p.cursorScreenX - p.grabDX
		p.winY = p.cursorScreenY - p.grabDY
		p.clampPosition()
		p.dragVX, p.dragVY = 0, 0
		p.dragAngle = 0
	}
	p.logf("dpi %.3f -> %.3f, size %d -> %d (window %dx%d at %d,%d)",
		oldScale, newScale, oldSize, newSize, p.winW, p.winH, p.winX, p.winY)
	return true
}

// resetPosition returns the pet to its default bottom-right corner.
func (p *Pet) resetPosition() {
	p.placeDefault()
}

// feed / poke / praise are the lightweight, no-growth counterparts of the
// upstream context-menu interactions. Each holds its pose for 3 seconds.
func (p *Pet) feed(now time.Time) {
	p.setMood("eat", 3*time.Second, now, false)
	p.spawnBurst(now, 8)
	p.showDialogue(feedLines, now)
}

func (p *Pet) poke(now time.Time) {
	p.setMood("angry", 3*time.Second, now, false)
	p.spawnBurst(now, 6)
	p.showDialogue(pokeLines, now)
}

func (p *Pet) praise(now time.Time) {
	p.setMood("tail-swing", 3*time.Second, now, true)
	p.spawnBurst(now, 8)
	p.showDialogue(praiseLines, now)
}

// showDialogue shows one of the upstream interact lines in a speech bubble.
// The bubble follows the pose frame and is visible for 4.5s (plus a 180ms
// fade-out), matching the upstream bubbleHideAt window.
func (p *Pet) showDialogue(pool []string, now time.Time) {
	if len(pool) == 0 {
		return
	}
	p.showNotice(pool[p.rng.Intn(len(pool))], now)
}

// showNotice reuses the dialogue bubble for a one-shot status message (for
// example confirming that the startup toggle was turned on or off). It uses
// the same pop/hold/fade timing and replaces any bubble already on screen.
func (p *Pet) showNotice(text string, now time.Time) {
	if text == "" {
		return
	}
	p.bubbleText = text
	p.bubbleStart = now
	p.bubbleHideAt = now.Add(bubbleHold)
	p.bubbleCache = nil
	p.logf("bubble: %s", p.bubbleText)
}

// ---------------------------------------------------------------------------
// Pose / mood state machine
// ---------------------------------------------------------------------------

func (p *Pet) hardSetPose(pose string) {
	p.swap = nil
	p.currentPose = pose
}

func (p *Pet) beginSoftSwap(to string, now time.Time) {
	p.action = nil
	p.settle = nil
	p.bounce = nil
	p.swap = &poseSwap{to: to, start: now}
	p.logf("pose swap -> %s (soft)", to)
}

// setMood shows pose for d. soft=true uses the squash/swap/pop transition;
// soft=false is an instant reaction pose change.
func (p *Pet) setMood(pose string, d time.Duration, now time.Time, soft bool) {
	p.moodPose = pose
	p.moodUntil = now.Add(d)
	if soft {
		if p.currentPose != pose || p.swap != nil {
			p.beginSoftSwap(pose, now)
		}
	} else {
		p.hardSetPose(pose)
	}
	p.logf("mood %s for %s (soft=%v)", pose, d, soft)
}

func (p *Pet) startAction(kind actionKind, now time.Time) {
	p.action = &actionState{kind: kind, start: now, dur: kind.duration()}
	p.logf("action %s", kind)
}

// idlePool is a subset of the upstream IDLE_ACTION_POOL that ships with this
// prototype's embedded assets.
var idlePool = []string{"daily-coffee", "daily-stretch", "tail-swing", "wink"}

func (p *Pet) tick(now time.Time) {
	// 1. Retire timed state. All durations are measured against now, never
	// accumulated per frame, so a missed timer tick cannot slow an animation.
	if s := p.swap; s != nil {
		elapsed := now.Sub(s.start)
		if !s.switched && elapsed >= poseHideDur {
			p.currentPose = s.to
			s.switched = true
		}
		if elapsed >= poseHideDur+posePopDur {
			p.swap = nil
		}
	}
	if p.action != nil && now.Sub(p.action.start) >= p.action.dur {
		p.action = nil
	}
	if p.settle != nil && now.Sub(p.settle.start) >= p.settle.dur {
		p.settle = nil
	}
	if p.bounce != nil && now.Sub(p.bounce.start) >= 300*time.Millisecond {
		p.bounce = nil
	}
	if len(p.particles) > 0 {
		alive := p.particles[:0]
		for _, pt := range p.particles {
			if now.Sub(pt.born) < pt.ttl {
				alive = append(alive, pt)
			}
		}
		p.particles = alive
	}
	if p.bubbleText != "" && now.After(p.bubbleHideAt.Add(bubbleFadeOut)) {
		p.logf("bubble expired")
		p.bubbleText = ""
		p.bubbleCache = nil
	}

	// 2. End a mood and return to the base pose through the soft swap.
	if p.moodPose != "" && !now.Before(p.moodUntil) {
		p.logf("mood %s expired", p.moodPose)
		p.moodPose = ""
		if !p.dragging && p.swap == nil && p.currentPose != p.basePose {
			p.beginSoftSwap(p.basePose, now)
		}
	}

	// 3. If nothing else owns the pose, drift back to the base pose.
	if p.moodPose == "" && !p.dragging && p.swap == nil && p.settle == nil &&
		p.bounce == nil && p.currentPose != p.basePose {
		p.beginSoftSwap(p.basePose, now)
	}

	if p.demo {
		if !now.Before(p.nextDemo) {
			p.runDemoStep(p.demoIndex, now)
			p.demoIndex++
			p.nextDemo = now.Add(p.demoInterval)
		}
		return
	}

	// 4. Normal mode: only while genuinely idle. These are the upstream
	// cadences: micro-motion every 18-28 s; a longer mood every 35-60 s.
	if !p.dragging && p.swap == nil && p.action == nil && p.settle == nil &&
		p.bounce == nil && p.moodPose == "" && p.currentPose == p.basePose {
		if !now.Before(p.nextMicro) {
			p.nextMicro = now.Add(p.randBetween(18*time.Second, 28*time.Second))
			if p.rng.Intn(2) == 0 {
				p.startAction(actionHop, now)
			} else {
				p.startAction(actionSquint, now)
			}
		}
		if !now.Before(p.nextMood) {
			p.nextMood = now.Add(p.randBetween(35*time.Second, 60*time.Second))
			choice := idlePool[p.rng.Intn(len(idlePool))]
			d := 4200*time.Millisecond + time.Duration(p.rng.Intn(1600))*time.Millisecond
			p.setMood(choice, d, now, true)
		}
	}
}

// runDemoStep is a scripted showcase used by -demo and by the screenshots.
// It calls exactly the same entry points as real pointer input.
func (p *Pet) runDemoStep(i int, now time.Time) {
	p.logf("demo step %d", i%9)
	frame := float64(p.size)
	px := func(nx, ny float64) (float64, float64) {
		return float64(p.offsetX) + frame*nx, float64(p.offsetY) + frame*ny
	}
	switch i % 9 {
	case 0:
		p.moodPose = ""
		p.moodUntil = time.Time{}
		p.swap = nil
		p.action = nil
		p.settle = nil
		p.bounce = nil
		p.particles = nil
		p.headClicks = nil
		p.celebrateUntil = time.Time{}
		p.currentPose = p.basePose
		p.logf("demo[%d] idle reset", i)
	case 1:
		x, y := px(0.50, 0.30) // head square: x .20-.80, y 0-.45
		p.handleClick(x, y, now)
	case 2:
		p.setMood("daily-coffee", 4000*time.Millisecond, now, true)
	case 3:
		p.setMood("running", 4800*time.Millisecond, now, true)
	case 4:
		x, y := px(0.86, 0.90) // tail strip: y >= .78
		p.handleClick(x, y, now)
	case 5:
		p.setMood("wink", 4000*time.Millisecond, now, true)
	case 6:
		// Three quick pats on the head: celebrate pose + spin + 12 particles.
		x, y := px(0.50, 0.32)
		for k := 0; k < 3; k++ {
			p.handleClick(x, y, now)
		}
	case 7:
		p.setMood("daily-stretch", 4000*time.Millisecond, now, true)
	case 8:
		p.setMood("thinking", 4000*time.Millisecond, now, true)
	}
}

// ---------------------------------------------------------------------------
// Hit zones and clicks
// ---------------------------------------------------------------------------

// hitZone mirrors whale-moe-core.js HIT_ZONES.full. Coordinates are normalised
// to the complete square pose frame (not the visible alpha silhouette).
func hitZone(nx, ny float64) string {
	nx = clamp(nx, 0, 1)
	ny = clamp(ny, 0, 1)
	if ny >= 0.78 {
		return "tail"
	}
	if nx >= 0.20 && nx <= 0.80 && ny >= 0 && ny <= 0.45 {
		return "head"
	}
	if nx >= 0.18 && nx <= 0.82 && ny >= 0.45 && ny <= 0.78 {
		return "belly"
	}
	return "head"
}

// handleClick expects client coordinates in window pixels.
func (p *Pet) handleClick(localX, localY float64, now time.Time) {
	nx := (localX - float64(p.offsetX)) / float64(p.size)
	ny := (localY - float64(p.offsetY)) / float64(p.size)
	// Enlarged transparent/bubble area is not part of the pose frame. Clicking
	// the speech bubble must not count as a head pat.
	if nx < 0 || nx > 1 || ny < 0 || ny > 1 {
		return
	}
	zone := hitZone(nx, ny)

	if now.Before(p.celebrateUntil) {
		return
	}

	const reaction = 2600 * time.Millisecond
	switch zone {
	case "tail":
		p.setMood("react-tail", reaction, now, false)
		p.startAction(actionReact, now)
		p.spawnBurst(now, 6)
		return
	case "belly":
		p.setMood("react-belly", reaction, now, false)
		p.startAction(actionReact, now)
		p.spawnBurst(now, 6)
		return
	}

	// Only head pats join the combo, exactly like patMascot upstream.
	keep := p.headClicks[:0]
	for _, t := range p.headClicks {
		if now.Sub(t) <= 2*time.Second {
			keep = append(keep, t)
		}
	}
	p.headClicks = append(keep, now)

	if len(p.headClicks) >= 3 && now.Sub(p.lastTriple) >= 2600*time.Millisecond {
		p.headClicks = p.headClicks[:0]
		p.lastTriple = now
		p.celebrateUntil = now.Add(2200 * time.Millisecond)
		p.setMood("star", 2200*time.Millisecond, now, false)
		p.startAction(actionSpin, now)
		p.spawnBurst(now, 12)
		return
	}

	p.setMood("react-head", reaction, now, false)
	p.startAction(actionReact, now)
	p.spawnBurst(now, 6)
}

// ---------------------------------------------------------------------------
// Pointer handling. Polling the cursor from the frame timer gives smoother
// drags than depending on mouse-move frequency and makes velocity sampling
// deterministic.
// ---------------------------------------------------------------------------

func (p *Pet) mouseDown(now time.Time, cursorX, cursorY, localX, localY int) {
	p.pressing = true
	p.cursorScreenX, p.cursorScreenY = cursorX, cursorY
	p.mouseDownScreenX, p.mouseDownSy = cursorX, cursorY
	p.mouseDownLocalX, p.mouseDownLy = float64(localX), float64(localY)
	p.grabDX, p.grabDY = cursorX-p.winX, cursorY-p.winY
	p.dragLastX, p.dragLastY = cursorX, cursorY
	p.dragVX, p.dragVY = 0, 0
	p.dragging = false
	p.dragAngle = 0
	_ = now
}

func (p *Pet) updatePointer(now time.Time, cursorX, cursorY int) {
	p.cursorScreenX, p.cursorScreenY = cursorX, cursorY
	if !p.pressing {
		return
	}
	// Windows can deliver mouse-move messages caused by the window itself
	// moving under a stationary cursor. Treat "no cursor displacement" as a
	// no-op so those messages do not erase the current tilt/velocity.
	dx := cursorX - p.dragLastX
	dy := cursorY - p.dragLastY
	if dx == 0 && dy == 0 && !p.dragging {
		return
	}
	if !p.dragging &&
		(absInt(cursorX-p.mouseDownScreenX) > 4 || absInt(cursorY-p.mouseDownSy) > 4) {
		p.dragging = true
		p.moodPose = ""
		p.action = nil
		p.settle = nil
		p.bounce = nil
		p.hardSetPose("pick-up")
		p.logf("drag start")
	}
	if !p.dragging {
		return
	}
	if dx == 0 && dy == 0 {
		return
	}
	// Keep velocity in logical (upstream-CSS) pixels; motion distances are
	// multiplied by p.unit when sampled, so DPI/scale does not change feel.
	p.dragVX, p.dragVY = float64(dx)/p.unit, float64(dy)/p.unit
	p.dragAngle = clamp(float64(dx)/p.unit*1.1, -16, 16)
	// Drag across every monitor: bounds are the virtual desktop, not the
	// primary work area. Negative coordinates are normal for monitors left of
	// or above the primary.
	p.winX = clampInt(cursorX-p.grabDX, p.moveLeft+8, p.moveRight-p.winW-8)
	p.winY = clampInt(cursorY-p.grabDY, p.moveTop+8, p.moveBottom-p.winH-8)
	p.dragLastX, p.dragLastY = cursorX, cursorY
	_ = now
}

func (p *Pet) mouseUp(now time.Time, cursorX, cursorY int) {
	if !p.pressing {
		return
	}
	wasDragging := p.dragging
	p.pressing = false
	p.dragging = false
	if !wasDragging {
		p.dragAngle = 0
		p.handleClick(p.mouseDownLocalX, p.mouseDownLy, now)
		return
	}
	p.finishDrag(now, cursorX, cursorY)
}

func (p *Pet) cancelMouse() {
	p.pressing = false
	p.dragging = false
	p.dragAngle = 0
	if p.currentPose == "pick-up" {
		p.currentPose = p.basePose
	}
}

// finishDrag follows upstream's release "physics" (a one-shot displacement,
// not an integration loop): step = clamp(velocity*2.4, ±70px), then a 420 ms
// rotation back to upright. A slow release only gets a tiny squash bounce.
func (p *Pet) finishDrag(now time.Time, cursorX, cursorY int) {
	p.hardSetPose(p.basePose)
	p.dragAngle = 0
	speed := math.Hypot(p.dragVX, p.dragVY)
	vx, vy := p.dragVX, p.dragVY
	p.dragVX, p.dragVY = 0, 0

	if speed < 6 {
		p.bounce = &bounceState{start: now}
		p.logf("drag release: soft bounce")
		return
	}

	stepX := clamp(vx*2.4, -70, 70) * p.unit
	stepY := clamp(vy*2.4, -70, 70) * p.unit
	oldX, oldY := p.winX, p.winY
	loX, hiX := p.moveLeft+8, p.moveRight-p.winW-8
	loY, hiY := p.moveTop+8, p.moveBottom-p.winH-8
	p.winX = clampInt(int(math.Round(float64(oldX)+stepX)), loX, hiX)
	p.winY = clampInt(int(math.Round(float64(oldY)+stepY)), loY, hiY)
	hitEdge := (p.winX == loX && stepX < 0) || (p.winX == hiX && stepX > 0) ||
		(p.winY == loY && stepY < 0) || (p.winY == hiY && stepY > 0)
	angle := clamp(vx*1.25, -20, 20)
	if hitEdge {
		angle = 0
	}
	if math.Abs(angle) > 0.01 {
		p.settle = &settleState{start: now, fromDeg: angle, dur: 420 * time.Millisecond}
	}
	p.logf("drag release: v=(%.1f,%.1f) logical/event step=(%.1f,%.1f)px settle=%.1fdeg", vx, vy, stepX, stepY, angle)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---------------------------------------------------------------------------
// Per-frame animation sample
// ---------------------------------------------------------------------------

func (p *Pet) motionAt(now time.Time) motionSample {
	neutral := neutralMotion()
	if p.dragging {
		// Pulled up by the top of the head: origin 50% 14%.
		m := neutral
		m.pivotX, m.pivotY = 0.50, 0.14
		m.ty = 3
		m.rot = p.dragAngle
		return m
	}
	if p.settle != nil {
		e := easeSettle(clamp(float64(now.Sub(p.settle.start))/float64(p.settle.dur), 0, 1))
		m := neutral
		m.rot = p.settle.fromDeg * (1 - e)
		return m
	}
	if p.bounce != nil {
		e := easeBounce(clamp(float64(now.Sub(p.bounce.start))/(300*time.Millisecond).Seconds(), 0, 1))
		m := neutral
		m.sx = lerp(1.05, 1, e)
		m.sy = lerp(0.96, 1, e)
		return m
	}
	if p.swap != nil {
		return swapMotion(now.Sub(p.swap.start))
	}
	if p.action != nil {
		return sampleAction(p.action.kind, now.Sub(p.action.start).Seconds()/p.action.dur.Seconds())
	}
	return neutral
}

// breatheY is the effective "wm-breathe-soft": 3.4 s, 0 -> -4px -> 0.
func breatheY(now time.Time) float64 {
	phase := math.Mod(now.Sub(epoch).Seconds()/3.4, 1)
	if phase < 0 {
		phase += 1
	}
	if phase < 0.5 {
		return lerp(0, -4, easeInOut(phase*2))
	}
	return lerp(-4, 0, easeInOut((phase-0.5)*2))
}

// swayDeg is the effective "wm-sway-soft": 6 s, 0 -> +1.2deg -> 0.
func swayDeg(now time.Time) float64 {
	phase := math.Mod(now.Sub(epoch).Seconds()/6, 1)
	if phase < 0 {
		phase += 1
	}
	if phase < 0.5 {
		return lerp(0, 1.2, easeInOut(phase*2))
	}
	return lerp(1.2, 0, easeInOut((phase-0.5)*2))
}

// updateGaze implements the small cursor-follow offset from the upstream JS:
// gx = clamp(dx/max(width,48)*5, -4,4), gy = clamp(dy/max(height,48)*4, -3,3).
func (p *Pet) updateGaze() {
	cx := float64(p.winX + p.offsetX + p.size/2)
	cy := float64(p.winY + p.offsetY + p.size/2)
	w := math.Max(float64(p.size), 48)
	gx := clamp((float64(p.cursorScreenX)-cx)/w*5, -4, 4)
	gy := clamp((float64(p.cursorScreenY)-cy)/w*4, -3, 3)
	p.gazeX, p.gazeY = gx*p.unit, gy*p.unit
	p.gazeRot = gx * 0.3
}

// poseMatrix composes the nested CSS-like transforms:
//
//	frame breathing translate
//	  -> touched motion layer (swap/action/drag)
//	    -> sway + gaze layer
//	      -> pose placed at (offsetX, offsetY)
func (p *Pet) poseMatrix(now time.Time) affine {
	m := p.motionAt(now)
	m.tx *= p.unit
	m.ty *= p.unit
	s := float64(p.size)
	ox, oy := float64(p.offsetX), float64(p.offsetY)

	// Sway pivot is at 50% 92% of the pose frame.
	layer := affineRotate(swayDeg(now)+p.gazeRot, ox+0.50*s, oy+0.92*s)
	layer = affineTranslate(p.gazeX, p.gazeY).mul(layer)

	// Motion pivot defaults to the frame centre, except while dragged.
	mpx, mpy := ox+m.pivotX*s, oy+m.pivotY*s
	motion := affineTranslate(m.tx, m.ty).mul(affineRotate(m.rot, mpx, mpy)).mul(affineScale(m.sx, m.sy, mpx, mpy))

	base := affineTranslate(ox, oy)
	return affineTranslate(0, breatheY(now)*p.unit).mul(motion).mul(layer).mul(base)
}

// epoch keeps the ambient loops phase-aligned. The package is initialised once
// per process, so both breathe and sway begin at their neutral keyframe.
var epoch = time.Now()
