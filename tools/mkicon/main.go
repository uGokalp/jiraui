// mkicon draws resources/icon.png: a dark, softly lit tile on Apple's icon
// grid (an 824 point squircle inside 1024, with its shadow) and a faceted
// kite with a tail, lit from the top left.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

const (
	n    = 1024
	half = 412.0
	mid  = 512.0
	ss   = 4
)

type vec struct{ x, y float64 }

type rgba struct{ r, g, b, a float64 }

func over(dst, src rgba) rgba {
	a := src.a + dst.a*(1-src.a)
	if a == 0 {
		return rgba{}
	}
	mix := func(d, s float64) float64 { return (s*src.a + d*dst.a*(1-src.a)) / a }
	return rgba{mix(dst.r, src.r), mix(dst.g, src.g), mix(dst.b, src.b), a}
}

func hex(v uint32) rgba {
	return rgba{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255, 1}
}

func lerp(a, b rgba, t float64) rgba {
	t = clamp(t)
	return rgba{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

func clamp(t float64) float64 { return math.Max(0, math.Min(1, t)) }

func smooth(e0, e1, x float64) float64 {
	t := clamp((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// tileDist is roughly the distance from p to the squircle's edge, negative
// inside.
func tileDist(p vec) float64 {
	const e = 5.0
	x, y := math.Abs(p.x-mid)/half, math.Abs(p.y-mid)/half
	f := math.Pow(math.Pow(x, e)+math.Pow(y, e), 1/e)
	return (f - 1) * half
}

func rotate(p, c vec, deg float64) vec {
	s, co := math.Sincos(deg * math.Pi / 180)
	dx, dy := p.x-c.x, p.y-c.y
	return vec{c.x + dx*co - dy*s, c.y + dx*s + dy*co}
}

func cross(a, b, p vec) float64 { return (b.x-a.x)*(p.y-a.y) - (b.y-a.y)*(p.x-a.x) }

func inTri(p, a, b, c vec) bool {
	d1, d2, d3 := cross(a, b, p), cross(b, c, p), cross(c, a, p)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func segDist(p, a, b vec) (float64, float64) {
	ab := vec{b.x - a.x, b.y - a.y}
	t := clamp(((p.x-a.x)*ab.x + (p.y-a.y)*ab.y) / (ab.x*ab.x + ab.y*ab.y))
	dx, dy := p.x-(a.x+ab.x*t), p.y-(a.y+ab.y*t)
	return math.Hypot(dx, dy), t
}

func polyDist(p vec, pts []vec) float64 {
	d := math.Inf(1)
	for i := range pts {
		v, _ := segDist(p, pts[i], pts[(i+1)%len(pts)])
		d = math.Min(d, v)
	}
	return d
}

func main() {
	tilt := -14.0
	c := vec{mid + 20, 450}
	top := rotate(vec{mid + 20, 214}, c, tilt)
	left := rotate(vec{mid - 150, 392}, c, tilt)
	right := rotate(vec{mid + 190, 392}, c, tilt)
	bottom := rotate(vec{mid + 20, 668}, c, tilt)
	hub := rotate(vec{mid + 20, 392}, c, tilt)
	kite := []vec{top, right, bottom, left}

	facets := []struct {
		a, b, c  vec
		from, to rgba
	}{
		{top, left, hub, hex(0xbfe6ff), hex(0x6fbcff)},
		{top, hub, right, hex(0x78c2ff), hex(0x3d8cf5)},
		{left, bottom, hub, hex(0x4f9bff), hex(0x2c63e0)},
		{hub, bottom, right, hex(0x2a5fd8), hex(0x1a3a9e)},
	}

	var tail []vec
	for i := 0; i <= 80; i++ {
		t := float64(i) / 80
		y := bottom.y + t*196
		x := bottom.x - t*70 + math.Sin(t*math.Pi*2)*46
		tail = append(tail, vec{x, y})
	}

	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			p := vec{float64(px) + 0.5, float64(py) + 0.5}

			var out rgba
			sd := tileDist(vec{p.x, p.y - 14})
			out = over(out, rgba{0, 0, 0, 0.42 * (1 - smooth(-24, 34, sd))})
			sd = tileDist(vec{p.x, p.y - 4})
			out = over(out, rgba{0, 0, 0, 0.25 * (1 - smooth(-4, 8, sd))})

			var cover, rim float64
			var facet [4]float64
			var kiteCover float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					q := vec{float64(px) + (float64(sx)+0.5)/ss, float64(py) + (float64(sy)+0.5)/ss}
					d := tileDist(q)
					if d <= 0 {
						cover++
						if d > -3 {
							rim++
						}
					}
					for i, f := range facets {
						if inTri(q, f.a, f.b, f.c) {
							facet[i]++
							kiteCover++
							break
						}
					}
				}
			}
			k := float64(ss * ss)
			cover /= k
			if cover > 0 {
				t := (p.y - (mid - half)) / (2 * half)
				bg := lerp(hex(0x34343a), hex(0x0b0b0d), math.Pow(t, 0.8))
				glow := math.Exp(-(math.Pow(p.x-hub.x, 2) + math.Pow(p.y-hub.y-20, 2)) / (2 * 230 * 230))
				bg = lerp(bg, hex(0x1d3f8f), glow*0.55)
				sheen := smooth(mid-half+260, mid-half, p.y) * 0.07
				bg = lerp(bg, hex(0xffffff), sheen)

				kd := polyDist(p, kite)
				inside := kiteCover > 0
				if !inside {
					sh := math.Exp(-kd*kd/(2*26*26)) * 0.55
					if kd2 := polyDist(vec{p.x - 10, p.y - 22}, kite); kd2 < kd {
						sh = math.Max(sh, math.Exp(-kd2*kd2/(2*30*30))*0.5)
					}
					bg = lerp(bg, hex(0x000000), sh)
				}

				var tailA float64
				var tailT float64
				td := math.Inf(1)
				for i := 0; i+1 < len(tail); i++ {
					d, tt := segDist(p, tail[i], tail[i+1])
					if d < td {
						td, tailT = d, (float64(i)+tt)/float64(len(tail)-1)
					}
				}
				w := 7 - tailT*3
				tailA = clamp(w-td+0.5) * (1 - tailT*0.55)
				bg = lerp(bg, lerp(hex(0x9fd4ff), hex(0x5b8fe8), tailT), tailA)
				for i, f := range facets {
					if facet[i] == 0 {
						continue
					}
					ft := ((p.x-f.a.x)*(f.c.x-f.a.x) + (p.y-f.a.y)*(f.c.y-f.a.y)) /
						(math.Pow(f.c.x-f.a.x, 2) + math.Pow(f.c.y-f.a.y, 2))
					col := lerp(f.from, f.to, ft)
					bg = lerp(bg, col, facet[i]/k)
				}
				if inside {
					edge := clamp(1 - kd/2.2)
					bg = lerp(bg, hex(0xffffff), edge*0.35*(1-(p.y-top.y)/(bottom.y-top.y)))
					sd1, _ := segDist(p, top, bottom)
					sd2, _ := segDist(p, left, right)
					spar := clamp(1.6-math.Min(sd1, sd2)) * 0.28
					bg = lerp(bg, hex(0xffffff), spar)
				}

				rimA := rim / k * smooth(mid+100, mid-half, p.y) * 0.5
				bg = lerp(bg, hex(0xffffff), rimA*0.35)
				bg.a = cover
				out = over(out, bg)
			}
			img.SetNRGBA(px, py, color.NRGBA{
				uint8(clamp(out.r)*255 + 0.5), uint8(clamp(out.g)*255 + 0.5),
				uint8(clamp(out.b)*255 + 0.5), uint8(clamp(out.a)*255 + 0.5),
			})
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
