package main

import (
	"image"
	"math"
	"time"
)

type particleKind uint8

const (
	pDot particleKind = iota
	pSpark
	pHeart
)

type particle struct {
	kind   particleKind
	born   time.Time
	ttl    time.Duration
	x, y   float64 // starting centre in window pixels
	drift  float64
	rise   float64
	radius float64
}

// spawnBurst adds the same three families as upstream's dot/spark/heart
// particles. Positions start near the pet's centre at 35% height and rise
// 30-36 px while drifting sideways. Capped at 30 live particles.
func (p *Pet) spawnBurst(now time.Time, n int) {
	const maxParticles = 30
	kinds := [...]particleKind{pDot, pSpark, pHeart}
	centerX := float64(p.offsetX) + float64(p.size)/2
	startY := float64(p.offsetY) + float64(p.size)*0.35
	for i := 0; i < n; i++ {
		if len(p.particles) >= maxParticles {
			break
		}
		kind := kinds[(len(p.particles)+i)%len(kinds)]
		drift := (p.rng.Float64() - 0.5) * 30 * p.unit
		pt := particle{
			kind:  kind,
			born:  now,
			ttl:   900 * time.Millisecond,
			x:     centerX + drift,
			y:     startY,
			drift: drift,
			rise:  (-30 - p.rng.Float64()*6) * p.unit,
		}
		switch kind {
		case pHeart:
			pt.radius = 6.0 * p.unit
			pt.ttl = 1000 * time.Millisecond
		case pSpark:
			pt.radius = 5.5 * p.unit
		case pDot:
			pt.radius = 3.0 * p.unit
		}
		p.particles = append(p.particles, pt)
	}
}

// renderFrame clears the reusable RGBA canvas and paints one frame:
// pose layer first, then the short-lived particles on top.
func renderFrame(p *Pet, now time.Time, dst *image.RGBA) {
	clear(dst.Pix)
	pose := p.poses[p.currentPose]
	if pose == nil {
		pose = p.poses[p.basePose]
	}
	drawPose(dst, pose, p.poseMatrix(now))
	drawBubble(dst, p, now)
	drawParticles(dst, p.particles, now)
}

// drawPose does the entire animation with one inverse-mapped affine sample
// per destination pixel. Source and destination are both premultiplied RGBA,
// so normal source-over compositing is just:
//
//	out = src + dst*(1-srcA)
//
// The sampler is bilinear; rotation and sub-pixel translation stay smooth
// because the transform is continuous rather than keyed to whole pixels.
func drawPose(dst, src *image.RGBA, m affine) {
	drawImageAlpha(dst, src, m, 1)
}

// drawImageAlpha is the general form used for both the pose and the speech
// bubble sprite. It supports non-square sources and a global opacity factor
// (multiplying premultiplied RGBA by opacity is the correct fade).
func drawImageAlpha(dst, src *image.RGBA, m affine, opacity float32) {
	if opacity <= 0 {
		return
	}
	if opacity > 1 {
		opacity = 1
	}
	inv, ok := m.invert()
	if !ok {
		return
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	sfw, sfh := float64(sw), float64(sh)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, corner := range [][2]float64{{0, 0}, {sfw, 0}, {sfw, sfh}, {0, sfh}} {
		x, y := m.apply(corner[0], corner[1])
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	b := dst.Bounds()
	x0 := clampInt(int(math.Floor(minX))-1, b.Min.X, b.Max.X-1)
	x1 := clampInt(int(math.Ceil(maxX))+1, b.Min.X, b.Max.X-1)
	y0 := clampInt(int(math.Floor(minY))-1, b.Min.Y, b.Max.Y-1)
	y1 := clampInt(int(math.Ceil(maxY))+1, b.Min.Y, b.Max.Y-1)

	sp := src.Pix
	dp := dst.Pix
	stride := dst.Stride

	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			// Sample the source at the destination pixel centre.
			sx, sy := inv.apply(float64(x)+0.5, float64(y)+0.5)
			fx, fy := sx-0.5, sy-0.5
			ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
			tx, ty := float32(fx-float64(ix)), float32(fy-float64(iy))
			if ix < -1 || iy < -1 || ix >= sw || iy >= sh {
				continue
			}

			var c [4][4]float32
			for j := 0; j < 2; j++ {
				for i := 0; i < 2; i++ {
					px, py := ix+i, iy+j
					if px < 0 || py < 0 || px >= sw || py >= sh {
						continue
					}
					o := (py*sw + px) * 4
					c[i+j*2] = [4]float32{float32(sp[o]), float32(sp[o+1]), float32(sp[o+2]), float32(sp[o+3])}
					_, _ = px, py
				}
			}
			w00 := (1 - tx) * (1 - ty)
			w10 := tx * (1 - ty)
			w01 := (1 - tx) * ty
			w11 := tx * ty
			r := c[0][0]*w00 + c[1][0]*w10 + c[2][0]*w01 + c[3][0]*w11
			g := c[0][1]*w00 + c[1][1]*w10 + c[2][1]*w01 + c[3][1]*w11
			bl := c[0][2]*w00 + c[1][2]*w10 + c[2][2]*w01 + c[3][2]*w11
			a := c[0][3]*w00 + c[1][3]*w10 + c[2][3]*w01 + c[3][3]*w11
			if a <= 0.01 {
				continue
			}
			if opacity < 1 {
				r *= opacity
				g *= opacity
				bl *= opacity
				a *= opacity
			}
			o := y*stride + x*4
			invA := float32(1) - a/255
			dp[o] = clampByte(r + float32(dp[o])*invA)
			dp[o+1] = clampByte(g + float32(dp[o+1])*invA)
			dp[o+2] = clampByte(bl + float32(dp[o+2])*invA)
			dp[o+3] = clampByte(a + float32(dp[o+3])*invA)
		}
	}
}

func clampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// ---------------------------------------------------------------------------
// Small procedural particle sprites. Each pixel is 2x2 supersampled for an
// antialiased edge; shapes live in normalised [-1,1] local coordinates.
// ---------------------------------------------------------------------------

func drawParticles(dst *image.RGBA, parts []particle, now time.Time) {
	for _, pt := range parts {
		t := float64(now.Sub(pt.born)) / float64(pt.ttl)
		if t < 0 || t >= 1 {
			continue
		}
		e := easeOut(t)
		cx := pt.x + pt.drift*e
		cy := pt.y + pt.rise*e
		radius := pt.radius * lerp(0.6, 1.0, e)

		// 0%: 0 -> 20%: .9 -> 100%: 0 (same fade shape as wm-particle-rise)
		alpha := 0.9
		if t < 0.2 {
			alpha = 0.9 * (t / 0.2)
		} else {
			alpha = 0.9 * (1 - (t-0.2)/0.8)
		}
		if alpha <= 0 {
			continue
		}
		var cr, cg, cb float64
		switch pt.kind {
		case pHeart:
			cr, cg, cb = 242, 139, 171
		case pSpark:
			cr, cg, cb = 255, 217, 138
		default:
			cr, cg, cb = 247, 178, 200
		}
		drawSprite(dst, pt.kind, cx, cy, radius, float64(alpha), cr, cg, cb)
	}
}

func drawSprite(dst *image.RGBA, kind particleKind, cx, cy, radius, alpha, cr, cg, cb float64) {
	b := dst.Bounds()
	x0 := clampInt(int(math.Floor(cx-radius)), b.Min.X, b.Max.X-1)
	x1 := clampInt(int(math.Ceil(cx+radius)), b.Min.X, b.Max.X-1)
	y0 := clampInt(int(math.Floor(cy-radius)), b.Min.Y, b.Max.Y-1)
	y1 := clampInt(int(math.Ceil(cy+radius)), b.Min.Y, b.Max.Y-1)
	if x1 < x0 || y1 < y0 || radius <= 0 {
		return
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for j := 0; j < 2; j++ {
				for i := 0; i < 2; i++ {
					px := float64(x) + 0.25 + 0.5*float64(i)
					py := float64(y) + 0.25 + 0.5*float64(j)
					u := (px - cx) / radius
					v := (py - cy) / radius
					if insideSprite(kind, u, v) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			a := alpha * float64(hits) / 4 // 0..1 coverage
			a255 := a * 255
			invA := 1 - a
			o := y*dst.Stride + x*4
			dst.Pix[o] = clampByte(float32(cr*a) + float32(dst.Pix[o])*float32(invA))
			dst.Pix[o+1] = clampByte(float32(cg*a) + float32(dst.Pix[o+1])*float32(invA))
			dst.Pix[o+2] = clampByte(float32(cb*a) + float32(dst.Pix[o+2])*float32(invA))
			dst.Pix[o+3] = clampByte(float32(a255) + float32(dst.Pix[o+3])*float32(invA))
		}
	}
}

func insideSprite(kind particleKind, u, v float64) bool {
	switch kind {
	case pHeart:
		// Classic implicit heart: (x²+y²−1)³ − x²y³ ≤ 0, y pointing up.
		x := u * 1.2
		y := -v * 1.2
		q := x*x + y*y - 1
		return q*q*q-x*x*y*y*y <= 0
	case pSpark:
		return pointInPolygon(u, v, starPoints[:])
	default:
		return u*u+v*v <= 0.56*0.56
	}
}

var starPoints = func() (pts [10][2]float64) {
	for i := range pts {
		r := 1.0
		if i%2 == 1 {
			r = 0.43
		}
		a := -math.Pi/2 + float64(i)*math.Pi/5
		pts[i] = [2]float64{math.Cos(a) * r, math.Sin(a) * r}
	}
	return pts
}()

func pointInPolygon(x, y float64, poly [][2]float64) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

// blitToDIB copies premultiplied RGBA into a top-down 32bpp BGRA DIB buffer,
// the layout UpdateLayeredWindow expects with AC_SRC_ALPHA.
func blitToDIB(dst *image.RGBA, dib []byte) {
	pix := dst.Pix
	n := len(pix)
	if len(dib) < n {
		n = len(dib)
	}
	for i := 0; i+3 < n; i += 4 {
		dib[i] = pix[i+2] // blue
		dib[i+1] = pix[i+1]
		dib[i+2] = pix[i] // red
		dib[i+3] = pix[i+3]
	}
}

// Make sure the particle struct layout is not accidentally zero-sized even on
// future edits; go vet does not complain, but this keeps documentation nearby.
var _ = particle{}
