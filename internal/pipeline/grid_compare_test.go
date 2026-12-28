package pipeline

import (
	"forecast/internal/decoder/netcdf"
	"forecast/internal/rendering"
	"forecast/internal/rendering/webp"
	"forecast/internal/tile"
	"image"
	"math"
	"os"
	"testing"
	"time"
)

// Sample the displayed field at 2x resolution with per-tile linear filtering.
func displayed(img *image.NRGBA, x, y float64) float64 {
	n := img.Rect.Dx()
	channel := 0
	if n == 256 {
		x -= .5
		y -= .5
		channel = 3
	}
	x = max(0, min(x, float64(n-1)))
	y = max(0, min(y, float64(n-1)))
	i, j := int(x), int(y)
	fx, fy := x-float64(i), y-float64(j)
	read := func(a, b int) float64 { return float64(img.Pix[min(b, n-1)*img.Stride+4*min(a, n-1)+channel]) / 255 }
	return (read(i, j)*(1-fx)+read(i+1, j)*fx)*(1-fy) + (read(i, j+1)*(1-fx)+read(i+1, j+1)*fx)*fy
}

func TestCompareTCC(t *testing.T) {
	path := os.Getenv("FORECAST_TCC_FIXTURE")
	if path == "" {
		t.Skip("set FORECAST_TCC_FIXTURE to July 2026 regional NC")
	}
	ds, err := netcdf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ds.Close()
	frame, err := ds.ReadFrame("tcc", 0)
	if err != nil {
		t.Fatal(err)
	}
	grid, err := LoadRegularGrid(ds, frame)
	if err != nil {
		t.Fatal(err)
	}
	old, err := tile.NewGenerator(grid, rendering.CloudOverlay, 256)
	if err != nil {
		t.Fatal(err)
	}
	data, err := tile.NewDataGenerator(grid)
	if err != nil {
		t.Fatal(err)
	}
	var coords []tile.XYZ
	for y := 22; y <= 25; y++ {
		for x := 34; x <= 39; x++ {
			coords = append(coords, tile.XYZ{Z: 6, X: x, Y: y})
		}
	}
	var enc, dec [3]time.Duration
	var sizes [3]int
	images := [3]map[tile.XYZ]*image.NRGBA{{}, {}, {}}
	const runs = 6
	for run := 0; run <= runs; run++ {
		for k := range 3 {
			idx := (run + k) % 3
			gen := []*tile.Generator{old, data, data}[idx]
			for _, xyz := range coords {
				start := time.Now()
				result, err := gen.Generate(t.Context(), xyz)
				if err != nil {
					t.Fatal(err)
				}
				encoder := webp.EncodeLossless
				if idx == 2 {
					encoder = webp.EncodeGrid
				}
				body, err := encoder(result.Image)
				if err != nil {
					t.Fatal(err)
				}
				mid := time.Now()
				img, err := webp.DecodeTile(body)
				if err != nil {
					t.Fatal(err)
				}
				if run > 0 {
					dec[idx] += time.Since(mid)
					enc[idx] += mid.Sub(start)
				} else {
					images[idx][xyz] = img
					sizes[idx] += len(body)
				}
			}
		}
	}
	for idx, tiles := range images {
		var sq, jump, peak float64
		var count, edges, unequal int
		for _, xyz := range coords {
			img := tiles[xyz]
			for y := range 512 {
				for x := range 512 {
					lon, lat, _ := xyz.PixelLonLat(x, y, 512)
					ref, ok := grid.Sample(lon, lat)
					if !ok {
						t.Fatal("unexpected missing sample", xyz)
					}
					diff := displayed(img, (float64(x)+.5)/2, (float64(y)+.5)/2) - float64(ref)
					sq += diff * diff
					count++
				}
			}
			for axis := range 2 {
				next := xyz
				if axis == 0 {
					next.X++
				} else {
					next.Y++
				}
				other := tiles[next]
				if other == nil {
					continue
				}
				for i := range 257 {
					a, b := 256., float64(i)
					c, d := 0., b
					if axis == 1 {
						a, b = b, a
						c, d = d, c
					}
					diff := math.Abs(displayed(img, a, b) - displayed(other, c, d))
					if diff != 0 {
						unequal++
					}
					jump += diff
					peak = max(peak, diff)
					edges++
				}
			}
		}
		if idx > 0 && unequal > 0 {
			t.Fatal("grid seams", unequal)
		}
		n := time.Duration(runs * len(coords))
		t.Logf("mode=%s bytes=%d generate+encode=%v decode=%v RMSE=%.5f pp meanJump=%.5f pp peak=%.4f pp unequal=%d/%d", []string{"overlay", "grid", "fast-grid"}[idx], sizes[idx], enc[idx]/n, dec[idx]/n, 100*math.Sqrt(sq/float64(count)), 100*jump/float64(edges), 100*peak, unequal, edges)
	}
}
