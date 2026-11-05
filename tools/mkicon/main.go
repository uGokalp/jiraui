// mkicon draws resources/icon.png: a blue rounded square and a white kite.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	const n = 1024
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := color.NRGBA{12, 102, 228, 255}
	white := color.NRGBA{255, 255, 255, 255}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if round(x, y, n, 220) {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	// A diamond, the kite, slightly above center.
	cx, cy := float64(n)/2, float64(n)*0.48
	hw, hh := float64(n)*0.16, float64(n)*0.30
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := math.Abs(float64(x)-cx) / hw
			dy := math.Abs(float64(y)-cy) / hh
			if dx+dy <= 1 {
				img.SetNRGBA(x, y, white)
			}
		}
	}
	// A small notch under the diamond so it reads as a kite, not a gem.
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := (float64(x) - cx) / (hw * 0.55)
			dy := (float64(y) - (cy + hh*0.15)) / (hh * 0.55)
			if dy > 0 && dx*dx+dy*dy <= 1 && math.Abs(dx) < 0.35 {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	f, err := os.Create("resources/icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func round(x, y, n, r int) bool {
	fx, fy := float64(x)+0.5, float64(y)+0.5
	fn, fr := float64(n), float64(r)
	nx, ny := fx, fy
	if fx < fr {
		nx = fr
	} else if fx > fn-fr {
		nx = fn - fr
	}
	if fy < fr {
		ny = fr
	} else if fy > fn-fr {
		ny = fn - fr
	}
	dx, dy := fx-nx, fy-ny
	return dx*dx+dy*dy <= fr*fr
}
