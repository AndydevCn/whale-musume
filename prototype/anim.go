package main

import (
	"math"
	"time"
)

// affine is a 2-D affine transform stored as the six meaningful entries of
//
//	| a b c |
//	| d e f |
//	| 0 0 1 |
//
// It maps (x,y) to (a*x+b*y+c, d*x+e*y+f). All units are destination pixels.
type affine struct{ a, b, c, d, e, f float64 }

func affineTranslate(x, y float64) affine { return affine{1, 0, x, 0, 1, y} }

func affineRotate(deg, cx, cy float64) affine {
	r := deg * math.Pi / 180
	s, c := math.Sin(r), math.Cos(r)
	// translate(-c) * rotate * translate(c)
	return affine{c, -s, cx - c*cx + s*cy, s, c, cy - s*cx - c*cy}
}

func affineScale(sx, sy, cx, cy float64) affine {
	return affine{sx, 0, cx * (1 - sx), 0, sy, cy * (1 - sy)}
}

// mul returns m∘n: n is applied first, then m.
func (m affine) mul(n affine) affine {
	return affine{
		m.a*n.a + m.b*n.d,
		m.a*n.b + m.b*n.e,
		m.a*n.c + m.b*n.f + m.c,
		m.d*n.a + m.e*n.d,
		m.d*n.b + m.e*n.e,
		m.d*n.c + m.e*n.f + m.f,
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.b*y + m.c, m.d*x + m.e*y + m.f
}

// invert returns the destination->source transform used by the sampler.
func (m affine) invert() (affine, bool) {
	det := m.a*m.e - m.b*m.d
	if math.Abs(det) < 1e-12 {
		return affine{}, false
	}
	return affine{
		m.e / det, -m.b / det, (m.b*m.f - m.e*m.c) / det,
		-m.d / det, m.a / det, (m.d*m.c - m.a*m.f) / det,
	}, true
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if lo > hi {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// bezierEase builds a CSS cubic-bezier(x1,y1,x2,y2) timing function.
// The x curve is monotonic for control points in [0,1], so a small bisection
// is a simple, robust way to find the parameter for a given progress.
func bezierEase(x1, y1, x2, y2 float64) func(float64) float64 {
	bezier := func(t, p1, p2 float64) float64 {
		mt := 1 - t
		return 3*mt*mt*t*p1 + 3*mt*t*t*p2 + t*t*t
	}
	return func(x float64) float64 {
		if x <= 0 {
			return 0
		}
		if x >= 1 {
			return 1
		}
		lo, hi := 0.0, 1.0
		for i := 0; i < 32; i++ {
			mid := (lo + hi) / 2
			if bezier(mid, x1, x2) < x {
				lo = mid
			} else {
				hi = mid
			}
		}
		return bezier((lo+hi)/2, y1, y2)
	}
}

var (
	easeInOut  = bezierEase(0.42, 0, 0.58, 1) // CSS ease-in-out
	easeOut    = bezierEase(0, 0, 0.58, 1)    // CSS ease-out
	easeReact  = bezierEase(0.34, 1.56, 0.64, 1)
	easeSpin   = bezierEase(0.34, 1.40, 0.64, 1)
	easeHide   = bezierEase(0.55, 0, 1, 0.45)
	easePop    = bezierEase(0.22, 1, 0.36, 1)
	easeSettle = bezierEase(0.20, 0.90, 0.30, 1)
	easeBounce = bezierEase(0.34, 1.30, 0.64, 1)
)

// motionSample is the transform applied to the "motion" layer. The pivot is
// expressed relative to the 0..1 pose frame. The transform order mirrors CSS:
// translate * rotate(pivot) * scale(pivot).
type motionSample struct {
	tx, ty float64
	rot    float64
	sx, sy float64
	pivotX float64
	pivotY float64
}

func neutralMotion() motionSample {
	return motionSample{sx: 1, sy: 1, pivotX: 0.5, pivotY: 0.5}
}

func lerpMotion(a, b motionSample, t float64) motionSample {
	return motionSample{
		tx:     lerp(a.tx, b.tx, t),
		ty:     lerp(a.ty, b.ty, t),
		rot:    lerp(a.rot, b.rot, t),
		sx:     lerp(a.sx, b.sx, t),
		sy:     lerp(a.sy, b.sy, t),
		pivotX: lerp(a.pivotX, b.pivotX, t),
		pivotY: lerp(a.pivotY, b.pivotY, t),
	}
}

type actionKind int

const (
	actionHop actionKind = iota
	actionSquint
	actionReact
	actionSpin
)

func (k actionKind) String() string {
	switch k {
	case actionHop:
		return "hop"
	case actionSquint:
		return "squint"
	case actionReact:
		return "react"
	case actionSpin:
		return "spin"
	}
	return "unknown"
}

func (k actionKind) duration() time.Duration {
	switch k {
	case actionHop:
		return 600 * time.Millisecond
	case actionSquint:
		return 560 * time.Millisecond
	case actionReact:
		return 620 * time.Millisecond
	case actionSpin:
		return 850 * time.Millisecond
	}
	return 0
}

// sampleAction reproduces the effective (later-in-file, "soft") keyframes of
// dsh-whale-moe.css. p is normalised elapsed time in [0,1].
func sampleAction(k actionKind, p float64) motionSample {
	p = clamp(p, 0, 1)
	neutral := neutralMotion()

	switch k {
	case actionHop:
		// wm-hop-soft: 0% 0 -> 40% -8px -> 100% 0, ease-out per segment.
		peak := neutral
		peak.ty = -8
		if p < 0.40 {
			return lerpMotion(neutral, peak, easeOut(p/0.40))
		}
		return lerpMotion(peak, neutral, easeOut((p-0.40)/0.60))

	case actionSquint:
		// wm-squint: 0% scale(1) -> 40% translateY(-6px) scale(1.04,.94).
		peak := neutral
		peak.ty = -6
		peak.sx, peak.sy = 1.04, 0.94
		if p < 0.40 {
			return lerpMotion(neutral, peak, easeInOut(p/0.40))
		}
		return lerpMotion(peak, neutral, easeInOut((p-0.40)/0.60))

	case actionReact:
		// wm-react-soft: 0% neutral -> 35% translateY(-12px) scale(1.1,.9)
		// rotate(-4deg) -> 100% neutral, with an overshooting cubic-bezier.
		peak := neutral
		peak.ty = -12
		peak.sx, peak.sy = 1.10, 0.90
		peak.rot = -4
		if p < 0.35 {
			return lerpMotion(neutral, peak, easeReact(p/0.35))
		}
		return lerpMotion(peak, neutral, easeReact((p-0.35)/0.65))

	case actionSpin:
		// wm-spin-soft: 0% -> 50% (-12px, 180deg, scale 1.04/.96) -> 100% (360deg).
		mid := neutral
		mid.ty = -12
		mid.rot = 180
		mid.sx, mid.sy = 1.04, 0.96
		if p < 0.5 {
			return lerpMotion(neutral, mid, easeSpin(p/0.5))
		}
		end := neutral
		end.rot = 360
		return lerpMotion(mid, end, easeSpin((p-0.5)/0.5))
	}
	return neutral
}

const (
	poseHideDur = 140 * time.Millisecond
	posePopDur  = 480 * time.Millisecond
)

// swapMotion is the "motion-hide swap": squash down, swap the image at the
// lowest point, then pop back with an ease-out curve. There is deliberately no
// cross-fade: only one pose layer is active at any instant.
func swapMotion(elapsed time.Duration) motionSample {
	neutral := neutralMotion()
	if elapsed < poseHideDur {
		e := easeHide(clamp(elapsed.Seconds()/poseHideDur.Seconds(), 0, 1))
		peak := neutral
		peak.ty = 12
		peak.sx, peak.sy = 0.86, 0.92
		return lerpMotion(neutral, peak, e)
	}
	e := easePop(clamp((elapsed-poseHideDur).Seconds()/posePopDur.Seconds(), 0, 1))
	start := neutral
	start.ty = 18
	start.sx, start.sy = 0.88, 0.94
	return lerpMotion(start, neutral, e)
}
