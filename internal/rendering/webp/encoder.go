package webp

/*
#cgo pkg-config: libwebp
#include <webp/encode.h>

static size_t encodeGrid(const uint8_t *pixels, int w, int h, int stride, uint8_t **out) {
 WebPConfig config;
 WebPPicture picture;
 WebPMemoryWriter writer;
 if (!WebPConfigInit(&config) || !WebPConfigLosslessPreset(&config, 3) ||
     !WebPPictureInit(&picture)) return 0;
 config.exact = 1; // Preserve transparent black for filtered data masks.
 picture.width = w;
 picture.height = h;
 picture.use_argb = 1;
 WebPMemoryWriterInit(&writer);
 picture.writer = WebPMemoryWrite;
 picture.custom_ptr = &writer;
 int ok = WebPPictureImportRGBA(&picture, pixels, stride) && WebPEncode(&config, &picture);
 WebPPictureFree(&picture);
 if (!ok) {
   WebPMemoryWriterClear(&writer);
   return 0;
 }
 *out = writer.mem;
 return writer.size;
}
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
	return encode(img, false)
}

// EncodeGrid uses a lower lossless compression effort for numeric tiles.
func EncodeGrid(img *image.NRGBA) ([]byte, error) { return encode(img, true) }

func encode(img *image.NRGBA, grid bool) ([]byte, error) {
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
	pixels := (*C.uint8_t)(unsafe.Pointer(&img.Pix[0]))
	var n C.size_t
	if grid {
		n = C.encodeGrid(pixels, C.int(w), C.int(h), C.int(img.Stride), &out)
	} else {
		n = C.WebPEncodeLosslessRGBA(pixels, C.int(w), C.int(h), C.int(img.Stride), &out)
	}
	runtime.KeepAlive(img)
	if out != nil {
		defer C.WebPFree(unsafe.Pointer(out))
	}
	if out == nil || n == 0 || n > math.MaxInt32 {
		return nil, ErrEncodingFailed
	}
	return C.GoBytes(unsafe.Pointer(out), C.int(n)), nil
}
