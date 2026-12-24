package tile

import (
	"context"
	"errors"
	"testing"
)

type writerFunc func(context.Context, EncodedTile) error

func (f writerFunc) WriteTile(ctx context.Context, tile EncodedTile) error {
	return f(ctx, tile)
}

var _ Writer = writerFunc(nil)

func TestWriterFuncReceivesEncodedTileAndReturnsError(t *testing.T) {
	wantErr := errors.New("writer failure")
	wantTile := EncodedTile{XYZ: XYZ{Z: 2, X: 1, Y: 3}, Data: []byte{1, 2, 3}}
	wantContext := context.WithValue(context.Background(), struct{}{}, "writer-context")
	called := false
	writer := writerFunc(func(ctx context.Context, got EncodedTile) error {
		called = true
		if ctx != wantContext {
			t.Errorf("writer context = %v, want supplied context", ctx)
		}
		if got.XYZ != wantTile.XYZ || string(got.Data) != string(wantTile.Data) {
			t.Errorf("writer tile = %#v, want %#v", got, wantTile)
		}
		return wantErr
	})
	if err := writer.WriteTile(wantContext, wantTile); !errors.Is(err, wantErr) {
		t.Errorf("WriteTile() error = %v, want %v", err, wantErr)
	}
	if !called {
		t.Error("WriteTile() did not invoke the writer")
	}
}
