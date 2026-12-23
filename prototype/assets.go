package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"io/fs"
	"path"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// The WebP files are the upstream artwork from dsh-whale-musume 2.5.4
// (MIT, see LICENSE-dsh-whale-musume.txt). They are embedded so the built exe
// is a single self-contained file.
//
//go:embed assets/*.webp
var poseFS embed.FS

// loadPoses decodes the 512x512 RGBA WebP files once and pre-scales them with
// Catmull-Rom. Scaling 512 -> 220 on every frame would be wasteful and would
// shimmer while rotating; doing it once gives crisp, stable sampling.
func loadPoses(size int) (map[string]*image.RGBA, error) {
	files, err := fs.Glob(poseFS, "assets/*.webp")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no embedded pose assets")
	}
	poses := make(map[string]*image.RGBA, len(files))
	for _, file := range files {
		data, err := poseFS.ReadFile(file)
		if err != nil {
			return nil, err
		}
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", file, err)
		}
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
		name := strings.TrimSuffix(path.Base(file), ".webp")
		name = strings.TrimPrefix(name, "dsh-whale-state-")
		poses[name] = dst
	}
	return poses, nil
}
