package tile

import "context"

type EncodedTile struct {
	XYZ  XYZ
	Data []byte
}

type Writer interface {
	WriteTile(
		ctx context.Context,
		tile EncodedTile,
	) error
}
