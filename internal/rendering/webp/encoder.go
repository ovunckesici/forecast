package webp

/*
#cgo pkg-config: libwebp
#include <webp/encode.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"unsafe"
)

var (
	ErrNilImage          = errors.New("image is required")
	ErrInvalidDimensions = errors.New("invalid WebP image dimensions")
	ErrInvalidBuffer     = errors.New("invalid image buffer")
	ErrEncodingFailed    = errors.New("WebP encoding failed")
)

func Version() string {
	v := uint32(C.WebPGetEncoderVersion())
	return fmt.Sprintf("%d.%d.%d", v>>16, (v>>8)&255, v&255)
}

// EncodeLossless accepts straight-alpha pixels, including subimages with padded rows.
func EncodeLossless(img *image.NRGBA) ([]byte, error) {
	if img == nil {
		return nil, ErrNilImage
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= 0 || h <= 0 || w > C.WEBP_MAX_DIMENSION || h > C.WEBP_MAX_DIMENSION {
		return nil, fmt.Errorf("%w: %dx%d", ErrInvalidDimensions, w, h)
	}
	row := w * 4
	if img.Stride < row || img.Stride > math.MaxInt32 || len(img.Pix) < row || h-1 > (len(img.Pix)-row)/img.Stride {
		return nil, ErrInvalidBuffer
	}
	var out *C.uint8_t
	n := C.WebPEncodeLosslessRGBA((*C.uint8_t)(unsafe.Pointer(&img.Pix[0])), C.int(w), C.int(h), C.int(img.Stride), &out)
	runtime.KeepAlive(img)
	if out != nil {
		defer C.WebPFree(unsafe.Pointer(out))
	}
	if out == nil || n == 0 || n > math.MaxInt32 {
		return nil, ErrEncodingFailed
	}
	return C.GoBytes(unsafe.Pointer(out), C.int(n)), nil
}
