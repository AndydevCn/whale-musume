// Command whalepet is a small, dependency-light Windows desktop-pet demo in
// pure Go. It borrows the look and motion language of dsh-whale-musume
// (https://github.com/Sutera-Diffusus/dsh-whale-musume, MIT) while replacing
// the DSH web overlay with a native per-pixel-alpha Win32 window.
//
// Interactions:
//
//	left click  - pat head / belly / tail; three quick head pats celebrate
//	left drag   - pick her up; release to throw-and-settle
//	right click - lightweight context menu: 投喂/戳一下/夸夸, 尺寸切换, 回到原位, 关闭菜单, 退出
//
// Run with -demo to see the scripted showcase or -h to list flags.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
)

func main() {
	size := flag.Int("size", 0, "pose frame size in physical pixels; 0 = auto: 200 CSS px scaled by the system DPI")
	x := flag.Int("x", -1, "window left in screen pixels (-1 = bottom-right of the work area)")
	y := flag.Int("y", -1, "window top in screen pixels (-1 = bottom-right of the work area)")
	demo := flag.Bool("demo", false, "run a repeating scripted showcase of poses and interactions")
	exitAfter := flag.Duration("exit-after", 0, "quit automatically after this duration (e.g. 20s); 0 = run until 退出 is chosen from the right-click menu")
	verbose := flag.Bool("v", false, "log state transitions to stderr")
	flag.Parse()

	if *verbose {
		log.SetFlags(log.Ltime | log.Lmicroseconds)
	} else {
		log.SetOutput(discard{})
	}

	// The Win32 window, its timer and its WndProc must all stay on one OS
	// thread. LockOSThread is required before any window is created.
	runtime.LockOSThread()
	enableDPIAwareness()

	dpiScale := getDPIScale()
	sizePx := *size
	if sizePx <= 0 {
		sizePx = int(math.Round(200 * dpiScale))
	}
	if sizePx < 120 {
		fmt.Fprintln(os.Stderr, "size must be at least 120")
		os.Exit(2)
	}
	if *verbose {
		log.Printf("dpiScale=%.2f sizePx=%d unit=%.2f", dpiScale, sizePx, float64(sizePx)/200)
	}
	pet, err := newPet(sizePx, *demo, *verbose)
	if err != nil {
		log.Fatalf("load poses: %v", err)
	}
	// Remember the startup monitor's scale so a WM_DPICHANGED rescale can keep
	// the same apparent size (e.g. 350px@175% -> 200px@100%).
	pet.dpiScale = dpiScale
	wa := getWorkArea()
	pet.setWorkArea(wa)
	moveBounds := getVirtualScreenRect()
	pet.setMoveBounds(moveBounds)
	if *verbose {
		log.Printf("primary work area=(%d,%d)-(%d,%d) move bounds=(%d,%d)-(%d,%d)",
			wa.Left, wa.Top, wa.Right, wa.Bottom,
			moveBounds.Left, moveBounds.Top, moveBounds.Right, moveBounds.Bottom)
	}
	pet.placeDefault()
	if *x >= 0 {
		pet.winX = *x
	}
	if *y >= 0 {
		pet.winY = *y
	}
	pet.clampPosition()

	app := newWinApp(pet, *exitAfter)
	if err := app.run(); err != nil {
		log.Fatalf("window: %v", err)
	}
}

// discard lets a windowsgui build (no console) run without an attached stderr.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
