// pxdiff compares two PNGs and reports how many pixels differ. Exit 1 on any mismatch.
//
// It exists because ImageMagick is not installed on this machine and one stdlib file is
// cheaper than a dependency. Masks exist because the PDF preview pane renders blank under
// headless Chrome, so that rectangle has to be excluded from an editor comparison and the
// PDF compared separately by rasterising it.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
)

type rect struct{ x, y, w, h int }

func load(p string) image.Image {
	f, err := os.Open(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	return im
}

func main() {
	masks := flag.String("mask", "", "x,y,w,h rectangles to ignore, semicolon separated")
	out := flag.String("out", "", "write a diff image here")
	tol := flag.Int("tol", 0, "per-channel tolerance, 0..255")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: pxdiff [-mask x,y,w,h] [-out diff.png] [-tol n] a.png b.png")
		os.Exit(2)
	}
	a, b := load(flag.Arg(0)), load(flag.Arg(1))
	ab, bb := a.Bounds(), b.Bounds()
	if ab != bb {
		fmt.Printf("SIZE MISMATCH %v vs %v\n", ab.Size(), bb.Size())
		os.Exit(1)
	}
	var skip []rect
	for _, s := range strings.Split(*masks, ";") {
		if s == "" {
			continue
		}
		var r rect
		fmt.Sscanf(s, "%d,%d,%d,%d", &r.x, &r.y, &r.w, &r.h)
		skip = append(skip, r)
	}
	masked := func(x, y int) bool {
		for _, r := range skip {
			if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
				return true
			}
		}
		return false
	}
	diff := image.NewRGBA(ab)
	n := 0
	for y := ab.Min.Y; y < ab.Max.Y; y++ {
		for x := ab.Min.X; x < ab.Max.X; x++ {
			if masked(x, y) {
				continue
			}
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			d := func(p, q uint32) int {
				v := int(p>>8) - int(q>>8)
				if v < 0 {
					return -v
				}
				return v
			}
			if d(r1, r2) > *tol || d(g1, g2) > *tol || d(b1, b2) > *tol {
				n++
				// orange, not red: it has to read as "changed" without relying on hue
				diff.Set(x, y, color.RGBA{255, 128, 0, 255})
			}
		}
	}
	total := ab.Dx() * ab.Dy()
	fmt.Printf("%d/%d pixels differ (%.4f%%)\n", n, total, 100*float64(n)/float64(total))
	if *out != "" && n > 0 {
		f, _ := os.Create(*out)
		png.Encode(f, diff)
		f.Close()
	}
	if n > 0 {
		os.Exit(1)
	}
}
