package main

import (
	"image"
	"testing"
	"time"
	"unicode/utf8"
)

func containsLine(pool []string, line string) bool {
	for _, s := range pool {
		if s == line {
			return true
		}
	}
	return false
}

func TestDialogueBubbleLifecycle(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cases := []struct {
		name string
		go_  func(time.Time)
		pool []string
	}{
		{"feed", p.feed, feedLines},
		{"poke", p.poke, pokeLines},
		{"praise", p.praise, praiseLines},
	}
	for _, c := range cases {
		c.go_(now)
		if p.bubbleText == "" || !containsLine(c.pool, p.bubbleText) {
			t.Fatalf("%s: bubble text %q is not from its upstream dialogue pool", c.name, p.bubbleText)
		}
		if !p.bubbleStart.Equal(now) || !p.bubbleHideAt.Equal(now.Add(4500*time.Millisecond)) {
			t.Fatalf("%s: bubble timing start=%v hide=%v, want now / now+4.5s", c.name, p.bubbleStart, p.bubbleHideAt)
		}
	}
	if len(feedLines) != 10 || len(pokeLines) != 10 || len(praiseLines) != 10 {
		t.Fatalf("dialogue pool sizes = %d/%d/%d, want 10 each", len(feedLines), len(pokeLines), len(praiseLines))
	}
	// Bubble survives the 3s mood, is still in fade-out margin before +4.68s,
	// then tick clears it.
	p.feed(now)
	p.tick(now.Add(3 * time.Second))
	if p.bubbleText == "" {
		t.Fatal("bubble should outlast the 3s mood")
	}
	p.tick(now.Add(4500 * time.Millisecond))
	if p.bubbleText == "" {
		t.Fatal("bubble should still exist exactly at hideAt (180ms fade starts)")
	}
	p.tick(now.Add(4500*time.Millisecond + 181*time.Millisecond))
	if p.bubbleText != "" {
		t.Fatalf("bubble should be cleared after fade-out, still %q", p.bubbleText)
	}
}

func TestBubbleSpritesFitAtSmallAndDefaultScale(t *testing.T) {
	for _, size := range []int{200, 350} {
		unit, _, offsetY, winW, winH := geometryFor(size)
		all := append(append(append([]string{}, feedLines...), pokeLines...), praiseLines...)
		for _, line := range all {
			sp, err := buildBubbleSprite(line, unit, winW, offsetY)
			if err != nil {
				t.Fatalf("size %d: buildBubbleSprite(%q): %v", size, line, err)
			}
			w, h := sp.img.Bounds().Dx(), sp.img.Bounds().Dy()
			if sp.x < 0 || sp.y < 0 || sp.x+w > winW || sp.y+h > winH {
				t.Fatalf("size %d: sprite %dx%d at (%d,%d) outside window %dx%d for %q",
					size, w, h, sp.x, sp.y, winW, winH, line)
			}
			nonZero := 0
			for i := 3; i < len(sp.img.Pix); i += 4 {
				if sp.img.Pix[i] != 0 {
					nonZero++
				}
			}
			if nonZero < 500 {
				t.Fatalf("size %d: bubble sprite for %q has too few pixels (%d)", size, line, nonZero)
			}
			// A text line is measured by GDI; if font setup silently failed
			// the figure would clip or wrap degenerately. Guard the longest case.
			if utf8.RuneCountInString(line) > 30 {
				t.Fatalf("unexpectedly long upstream dialogue line: %q", line)
			}
		}
	}
}

func TestBubbleRendersAndClickOutsideFrameIsIgnored(t *testing.T) {
	p, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	p.setWorkArea(rect{0, 0, 1920, 1040})
	now := time.Now()
	dst := image.NewRGBA(image.Rect(0, 0, p.winW, p.winH))
	renderFrame(p, now, dst)
	before := countOpaque(dst)
	p.showDialogue([]string{"啊呜——好吃！主人偶尔也挺会做人的嘛"}, now)
	renderFrame(p, now.Add(300*time.Millisecond), dst)
	after := countOpaque(dst)
	fullAlpha := sumAlpha(dst)
	if after <= before+1500 {
		t.Fatalf("bubble did not add visible pixels: before=%d after=%d", before, after)
	}
	if p.bubbleCache == nil || p.bubbleCache.sprite == nil {
		t.Fatal("bubble sprite cache was not built while rendering")
	}
	// Fade-out: after hideAt+90ms the sprite's alpha sum should be lower.
	renderFrame(p, now.Add(4500*time.Millisecond+90*time.Millisecond), dst)
	fading := sumAlpha(dst)
	if fading >= fullAlpha {
		t.Fatalf("bubble did not fade: full alpha sum=%d fading alpha sum=%d", fullAlpha, fading)
	}

	// Clicking inside the enlarged window but above the pose frame must not
	// count as a head pat (the bubble must not become a button).
	idle, err := newPet(200, false, false)
	if err != nil {
		t.Fatal(err)
	}
	idle.setWorkArea(rect{0, 0, 1920, 1040})
	idle.handleClick(float64(idle.offsetX)+float64(idle.size)/2, float64(idle.offsetY)-5, now)
	if idle.moodPose != "" || idle.action != nil || idle.currentPose != idle.basePose {
		t.Fatalf("click above the pose frame was not ignored: mood=%q action=%v pose=%q", idle.moodPose, idle.action, idle.currentPose)
	}
}

func countOpaque(img *image.RGBA) int {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			n++
		}
	}
	return n
}

func sumAlpha(img *image.RGBA) int {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		n += int(img.Pix[i])
	}
	return n
}
