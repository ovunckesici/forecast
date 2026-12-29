package webp

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEncodeLossless(t *testing.T) {
	if Version() == "" {
		t.Fatal("empty libwebp version")
	}
	parent := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	img := parent.SubImage(image.Rect(2, 2, 4, 4)).(*image.NRGBA)
	for i, a := range []uint8{255, 128, 0, 17} {
		img.SetNRGBA(2+i%2, 2+i/2, color.NRGBA{R: 201, G: 100, B: 77, A: a})
	}
	data, err := EncodeLossless(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 16 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" {
		t.Fatal("expected lossless WebP")
	}
	t.Run("round trip", func(t *testing.T) {
		path, err := exec.LookPath("dwebp")
		if err != nil {
			t.Skip("dwebp unavailable")
		}
		input := filepath.Join(t.TempDir(), "test.webp")
		if err := os.WriteFile(input, data, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(path, "-quiet", input, "-o", "-")
		decoded, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		out, err := png.Decode(bytes.NewReader(decoded))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != image.Rect(0, 0, 2, 2) {
			t.Fatal(out.Bounds())
		}
		for i := range 4 {
			want := img.NRGBAAt(2+i%2, 2+i/2)
			got := color.NRGBAModel.Convert(out.At(i%2, i/2)).(color.NRGBA)
			if got.A != want.A || (want.A != 0 && got != want) {
				t.Errorf("pixel %d: got %v want %v", i, got, want)
			}
		}
	})
}

func TestEncodeInvalid(t *testing.T) {
	for _, tc := range []struct {
		img  *image.NRGBA
		want error
	}{
		{nil, ErrNilImage},
		{&image.NRGBA{}, ErrInvalidDimensions},
		{&image.NRGBA{Rect: image.Rect(0, 0, 16384, 1)}, ErrInvalidDimensions},
		{&image.NRGBA{Rect: image.Rect(0, 0, 1, 1)}, ErrInvalidBuffer},
		{&image.NRGBA{Rect: image.Rect(0, 0, 1, 2), Stride: 8, Pix: make([]byte, 11)}, ErrInvalidBuffer},
	} {
		if _, err := EncodeLossless(tc.img); !errors.Is(err, tc.want) {
			t.Errorf("got %v want %v", err, tc.want)
		}
	}
}

func TestGridLossless(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 260, 260)).SubImage(image.Rect(1, 2, 258, 259)).(*image.NRGBA)
	for y := range 257 {
		for x := range 257 {
			if (x+y)%17 != 0 {
				img.SetNRGBA(x+1, y+2, color.NRGBA{R: uint8(x + y), A: 255})
			}
		}
	}
	body, err := EncodeGrid(img)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeTile(body)
	if err != nil {
		t.Fatal(err)
	}
	for y := range 257 {
		if !bytes.Equal(decoded.Pix[y*decoded.Stride:y*decoded.Stride+257*4], img.Pix[y*img.Stride:y*img.Stride+257*4]) {
			t.Fatalf("row %d differs", y)
		}
	}
	if _, err := EncodeGrid(nil); !errors.Is(err, ErrNilImage) {
		t.Fatal(err)
	}
}
