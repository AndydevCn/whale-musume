//go:build windows

package main

import (
	"fmt"
	"image"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	bubbleHold    = 4500 * time.Millisecond
	bubbleFadeOut = 180 * time.Millisecond
	bubblePopDur  = 220 * time.Millisecond
)

var (
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procTextOutW              = gdi32.NewProc("TextOutW")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procGdiFlush              = gdi32.NewProc("GdiFlush")
)

type bubbleSprite struct {
	img *image.RGBA
	x   int // rest top-left in window pixels
	y   int
}

type bubbleRenderCache struct {
	text   string
	unit   float64
	sprite *bubbleSprite
}

var easeBubbleFade = bezierEase(0.25, 0.1, 0.25, 1) // CSS "ease"

// drawBubble paints the active dialogue bubble. The text/layout is built once
// per line into a cached premultiplied RGBA sprite (GDI is used only at build
// time); per-frame animation then only composites that sprite with an affine
// opacity pass. It matches the upstream durations: 220ms pop, 4.5s hold, 180ms
// fade-out with a 4px downward drift.
func drawBubble(dst *image.RGBA, p *Pet, now time.Time) {
	if p.bubbleText == "" {
		return
	}
	since := now.Sub(p.bubbleStart)
	thisHide := now.Sub(p.bubbleHideAt)
	if since < 0 || thisHide >= bubbleFadeOut {
		return
	}

	if p.bubbleCache == nil || p.bubbleCache.text != p.bubbleText || p.bubbleCache.unit != p.unit {
		sprite, err := buildBubbleSprite(p.bubbleText, p.unit, p.winW, p.offsetY)
		if err != nil {
			p.logf("bubble build failed: %v", err)
			p.bubbleCache = &bubbleRenderCache{text: p.bubbleText, unit: p.unit}
			return
		}
		p.bubbleCache = &bubbleRenderCache{text: p.bubbleText, unit: p.unit, sprite: sprite}
	}
	sp := p.bubbleCache.sprite
	if sp == nil {
		return
	}

	opacity, scale := float32(1), 1.0
	if since < bubblePopDur {
		pn := float64(since) / float64(bubblePopDur)
		if pn < 0.7 {
			e := easeSpin(pn / 0.7)
			opacity = float32(clamp(e, 0, 1))
			scale = lerp(0.92, 1.03, e)
		} else {
			e := easeSpin((pn - 0.7) / 0.3)
			scale = lerp(1.03, 1.0, e)
		}
	}
	drift := 0.0
	if thisHide > 0 {
		f := easeBubbleFade(clamp(thisHide.Seconds()/bubbleFadeOut.Seconds(), 0, 1))
		opacity *= float32(1 - f)
		drift = 4 * p.unit * f
	}
	if opacity <= 0 {
		return
	}

	sw, sh := float64(sp.img.Bounds().Dx()), float64(sp.img.Bounds().Dy())
	cx, cy := float64(sp.x)+sw/2, float64(sp.y)+sh/2
	base := affineTranslate(float64(sp.x), float64(sp.y))
	m := affineTranslate(0, drift).mul(affineScale(scale, scale, cx, cy)).mul(base)
	drawImageAlpha(dst, sp.img, m, opacity)
}

// buildBubbleSprite lays out wrapped Chinese text with GDI, draws the text
// into a temporary grayscale-on-white DIB, converts it to an alpha mask and
// then builds a rounded white bubble (border, downward tail, soft shadow) as
// premultiplied RGBA in window pixels.
func buildBubbleSprite(text string, unit float64, winW, offsetY int) (*bubbleSprite, error) {
	fontPx := maxInt(8, int(math.Round(13*unit)))
	lineH := maxInt(fontPx+2, int(math.Round(19.5*unit)))
	padX := maxInt(4, int(math.Round(12*unit)))
	padY := maxInt(3, int(math.Round(8*unit)))
	border := maxInt(1, int(math.Round(1*unit)))
	radius := maxInt(4, int(math.Round(12*unit)))
	gap := maxInt(4, int(math.Round(10*unit)))
	shadowTop := maxInt(6, int(math.Round(20*unit)))
	shadowSide := shadowTop
	shadowBottom := maxInt(8, int(math.Round(34*unit)))
	tailHalf := maxInt(3, int(math.Round(7*unit)))
	tailH := maxInt(3, int(math.Round(8*unit)))
	// Leave room for hanging closing punctuation at line end; the upstream
	// max-width is 250 CSS px. 236+one 13px glyph+padding still fits the
	// 320 CSS px wide layered window.
	maxContent := maxInt(40, int(math.Round(236*unit)))

	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdc)

	hfont := createBubbleFont(fontPx)
	if hfont == 0 {
		return nil, fmt.Errorf("CreateFontW failed for Microsoft YaHei UI")
	}
	oldFont, _, _ := procSelectObject.Call(hdc, hfont)
	defer func() {
		procSelectObject.Call(hdc, oldFont)
		procDeleteObject.Call(hfont)
	}()

	lines, widths := wrapBubbleLines(hdc, text, maxContent)
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty bubble text")
	}
	maxLineW := 0
	for _, w := range widths {
		if w > maxLineW {
			maxLineW = w
		}
	}
	if maxLineW <= 0 {
		return nil, fmt.Errorf("GDI text measurement returned zero width")
	}
	var probe size
	probePtr, _ := syscall.UTF16PtrFromString("鲸")
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(probePtr)), 1, uintptr(unsafe.Pointer(&probe)))
	textCellH := int(probe.CY)
	if textCellH <= 0 {
		textCellH = fontPx
	}

	// Two spare columns on the right avoid clipping the last antialias pixel.
	contentW := maxLineW + 2
	textH := len(lines) * lineH
	bmi := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       int32(contentW),
		biHeight:      -int32(textH),
		biPlanes:      1,
		biBitCount:    32,
		biCompression: 0,
		biSizeImage:   uint32(contentW * textH * 4),
	}
	var bitsPtr unsafe.Pointer
	hbmp, _, err := procCreateDIBSection.Call(
		hdc, uintptr(unsafe.Pointer(&bmi)), 0,
		uintptr(unsafe.Pointer(&bitsPtr)), 0, 0,
	)
	if hbmp == 0 || bitsPtr == nil {
		return nil, fmt.Errorf("CreateDIBSection(text) failed: %v", err)
	}
	oldBmp, _, _ := procSelectObject.Call(hdc, hbmp)
	defer func() {
		procSelectObject.Call(hdc, oldBmp)
		procDeleteObject.Call(hbmp)
	}()
	bits := unsafe.Slice((*byte)(bitsPtr), contentW*textH*4)
	for i := range bits {
		bits[i] = 0xff
	}
	procSetTextColor.Call(hdc, 0) // black on white -> luminance is an alpha mask
	procSetBkMode.Call(hdc, 1)    // TRANSPARENT
	for i, line := range lines {
		u16, err := syscall.UTF16FromString(line)
		if err != nil || len(u16) <= 1 {
			continue
		}
		y := i*lineH + (lineH-textCellH)/2
		if y < 0 {
			y = 0
		}
		procTextOutW.Call(hdc, 0, uintptr(y), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1))
	}
	procGdiFlush.Call()

	bubbleW := contentW + 2*padX + 2*border
	bubbleH := textH + 2*padY + 2*border
	spriteW := bubbleW + 2*shadowSide
	spriteH := shadowTop + bubbleH + shadowBottom
	img := image.NewRGBA(image.Rect(0, 0, spriteW, spriteH))

	bx0, by0 := float64(shadowSide), float64(shadowTop)
	bx1, by1 := bx0+float64(bubbleW), by0+float64(bubbleH)
	cx := (bx0 + bx1) / 2

	// Soft drop shadow, equivalent of box-shadow: 0 8px 20px rgb(0 0 0 / 18%).
	sigma := 10 * unit
	shadowCx, shadowCy := cx, (by0+by1)/2+8*unit
	shadowHalfW, shadowHalfH := float64(bubbleW)/2, float64(bubbleH)/2
	reach := int(math.Ceil(4 * sigma))
	x0s := clampInt(int(math.Floor(bx0))-reach, 0, spriteW-1)
	x1s := clampInt(int(math.Ceil(bx1))+reach, 0, spriteW-1)
	y0s := clampInt(int(math.Floor(by0+8*unit))-reach, 0, spriteH-1)
	y1s := clampInt(int(math.Ceil(by1+8*unit))+reach, 0, spriteH-1)
	for y := y0s; y <= y1s; y++ {
		for x := x0s; x <= x1s; x++ {
			d := roundRectSDF(float64(x)+0.5, float64(y)+0.5, shadowCx, shadowCy, shadowHalfW, shadowHalfH, float64(radius))
			cov := 0.5 * math.Erfc(d/(math.Sqrt2*sigma))
			if cov <= 0.002 {
				continue
			}
			blendSpritePixel(img, x, y, 0, 0, 0, 46*cov)
		}
	}

	// Opaque border, then white inner surface. RGBA values are straight
	// colours here; the helper premultiplies when compositing.
	fillRoundRect(img, bx0, by0, bx1, by1, float64(radius), 207, 209, 218, 255)
	// Tail outline (draw before the white inner layer).
	outerTail := [][2]float64{
		{cx - float64(tailHalf), by1 - 0.5},
		{cx + float64(tailHalf), by1 - 0.5},
		{cx, by1 + float64(tailH)},
	}
	fillPolygonAA(img, outerTail, 207, 209, 218, 255)
	fillRoundRect(img, bx0+float64(border), by0+float64(border), bx1-float64(border), by1-float64(border),
		math.Max(1, float64(radius-border)), 255, 255, 255, 255)
	innerHalf := float64(tailHalf) - float64(border)*1.5
	if innerHalf > 1 {
		innerTail := [][2]float64{
			{cx - innerHalf, by1 - float64(border) - 1},
			{cx + innerHalf, by1 - float64(border) - 1},
			{cx, by1 + float64(tailH) - float64(border)*1.4},
		}
		fillPolygonAA(img, innerTail, 255, 255, 255, 255)
	}

	// Text: the DIB is black antialiased glyphs on white; (255-luminance) is
	// the coverage mask. Blend dark text over the white inner surface.
	textX0 := int(bx0) + border + padX
	textY0 := int(by0) + border + padY
	for yy := 0; yy < textH; yy++ {
		for xx := 0; xx < contentW; xx++ {
			o := (yy*contentW + xx) * 4
			gray := (int(bits[o]) + int(bits[o+1]) + int(bits[o+2])) / 3
			a := 255 - gray
			if a <= 1 {
				continue
			}
			blendSpritePixel(img, textX0+xx, textY0+yy, 26, 26, 26, float64(a))
		}
	}

	x := (winW - spriteW) / 2
	y := offsetY - gap - bubbleH - shadowTop
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return &bubbleSprite{img: img, x: x, y: y}, nil
}

func createBubbleFont(fontPx int) uintptr {
	for _, face := range []string{"Microsoft YaHei UI", "Microsoft YaHei", "SimSun"} {
		name, err := syscall.UTF16PtrFromString(face)
		if err != nil {
			continue
		}
		h, _, _ := procCreateFontW.Call(
			uintptr(int64(-fontPx)), 0, 0, 0,
			400, 0, 0, 0, // weight normal, no italic/underline/strikeout
			1, 4, 0, 4, 0, // DEFAULT_CHARSET, OUT_TT_PRECIS, CLIP_DEFAULT_PRECIS, ANTIALIASED_QUALITY, FF_DONTCARE
			uintptr(unsafe.Pointer(name)),
		)
		if h != 0 {
			return h
		}
	}
	return 0
}

func gdiTextExtent(hdc uintptr, s string) (int, int) {
	if s == "" {
		return 0, 0
	}
	u16, err := syscall.UTF16FromString(s)
	if err != nil || len(u16) <= 1 {
		return 0, 0
	}
	var sz size
	r, _, _ := procGetTextExtentPoint32W.Call(
		hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&sz)),
	)
	if r == 0 {
		return 0, 0
	}
	return int(sz.CX), int(sz.CY)
}

// wrapBubbleLines greedily wraps by UTF-16 glyph advance (good for CJK text,
// which is the whole dialogue pools). A Latin run is kept together in the
// simple case because it is always far narrower than the 250px content width.
func wrapBubbleLines(hdc uintptr, text string, maxWidth int) ([]string, []int) {
	var lines []string
	var widths []int
	var cur []rune
	flush := func() {
		if len(cur) == 0 {
			return
		}
		s := strings.TrimRight(string(cur), " ")
		cur = cur[:0]
		if s == "" {
			return
		}
		w, _ := gdiTextExtent(hdc, s)
		lines = append(lines, s)
		widths = append(widths, w)
	}
	for _, r := range text {
		if r == '\n' {
			flush()
			continue
		}
		if len(cur) == 0 && r == ' ' {
			continue
		}
		cur = append(cur, r)
		w, _ := gdiTextExtent(hdc, string(cur))
		if len(cur) > 1 && w > maxWidth {
			if cannotStartLine(r) {
				// Keep closing punctuation on this line even if it hangs a
				// little into the right padding; the next glyph will break.
				continue
			}
			// Remove the character that overflowed, flush the previous line,
			// then put the character on the next line.
			cur = cur[:len(cur)-1]
			flush()
			cur = append(cur, r)
		}
	}
	flush()
	return lines, widths
}

func cannotStartLine(r rune) bool {
	switch r {
	case '，', '。', '！', '？', '；', '：', '、', '）', '】', '」', '』', '”', '’', '…', '—':
		return true
	}
	return false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// blendSpritePixel does source-over on a premultiplied RGBA destination. The
// inputs r,g,b,a are straight colour (0..255) and coverage alpha.
func blendSpritePixel(img *image.RGBA, x, y int, sr, sg, sb, sa float64) {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() || sa <= 0 {
		return
	}
	f := sa / 255
	if f > 1 {
		f = 1
	}
	o := y*img.Stride + x*4
	inv := 1 - f
	img.Pix[o] = clampByte(float32(sr*f + float64(img.Pix[o])*inv))
	img.Pix[o+1] = clampByte(float32(sg*f + float64(img.Pix[o+1])*inv))
	img.Pix[o+2] = clampByte(float32(sb*f + float64(img.Pix[o+2])*inv))
	img.Pix[o+3] = clampByte(float32(255*f + float64(img.Pix[o+3])*inv))
}

func roundRectSDF(px, py, cx, cy, halfW, halfH, radius float64) float64 {
	qx := math.Abs(px-cx) - (halfW - radius)
	qy := math.Abs(py-cy) - (halfH - radius)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
}

func fillRoundRect(img *image.RGBA, x0, y0, x1, y1, radius float64, cr, cg, cb, ca float64) {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	halfW, halfH := (x1-x0)/2, (y1-y0)/2
	rad := math.Min(radius, math.Min(halfW, halfH))
	ix0 := clampInt(int(math.Floor(x0))-1, 0, img.Bounds().Dx()-1)
	ix1 := clampInt(int(math.Ceil(x1))+1, 0, img.Bounds().Dx()-1)
	iy0 := clampInt(int(math.Floor(y0))-1, 0, img.Bounds().Dy()-1)
	iy1 := clampInt(int(math.Ceil(y1))+1, 0, img.Bounds().Dy()-1)
	for y := iy0; y <= iy1; y++ {
		for x := ix0; x <= ix1; x++ {
			d := roundRectSDF(float64(x)+0.5, float64(y)+0.5, cx, cy, halfW, halfH, rad)
			cov := clamp(0.5-d, 0, 1)
			if cov > 0 {
				blendSpritePixel(img, x, y, cr, cg, cb, ca*cov)
			}
		}
	}
}

func fillPolygonAA(img *image.RGBA, pts [][2]float64, cr, cg, cb, ca float64) {
	if len(pts) < 3 {
		return
	}
	minX, minY := pts[0][0], pts[0][1]
	maxX, maxY := minX, minY
	for _, pt := range pts[1:] {
		minX, maxX = math.Min(minX, pt[0]), math.Max(maxX, pt[0])
		minY, maxY = math.Min(minY, pt[1]), math.Max(maxY, pt[1])
	}
	x0 := clampInt(int(math.Floor(minX))-1, 0, img.Bounds().Dx()-1)
	x1 := clampInt(int(math.Ceil(maxX))+1, 0, img.Bounds().Dx()-1)
	y0 := clampInt(int(math.Floor(minY))-1, 0, img.Bounds().Dy()-1)
	y1 := clampInt(int(math.Ceil(maxY))+1, 0, img.Bounds().Dy()-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					sx := float64(x) + (float64(i)+0.5)/4
					sy := float64(y) + (float64(j)+0.5)/4
					if pointInPolygon(sx, sy, pts) {
						hits++
					}
				}
			}
			if hits > 0 {
				blendSpritePixel(img, x, y, cr, cg, cb, ca*float64(hits)/16)
			}
		}
	}
}
