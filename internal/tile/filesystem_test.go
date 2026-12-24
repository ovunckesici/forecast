package tile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNewFilesystemWriterValidation(t *testing.T) {
	for _, directory := range []string{"", " \t\n"} {
		if writer, err := NewFilesystemWriter(directory); err == nil || writer != nil {
			t.Errorf("NewFilesystemWriter(%q) = (%v, %v), want nil writer and error", directory, writer, err)
		}
	}

	filePath := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(filePath, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if writer, err := NewFilesystemWriter(filepath.Join(filePath, "tiles")); err == nil || writer != nil {
		t.Errorf("NewFilesystemWriter() under file = (%v, %v), want nil writer and error", writer, err)
	}
}

func TestFilesystemWriterWritesXYZPathAndRejectsDuplicate(t *testing.T) {
	root := t.TempDir()
	writer, err := NewFilesystemWriter(root)
	if err != nil {
		t.Fatalf("NewFilesystemWriter() error = %v", err)
	}
	tile := EncodedTile{XYZ: XYZ{Z: 2, X: 1, Y: 3}, Data: []byte("encoded-webp")}
	if err := writer.WriteTile(context.Background(), tile); err != nil {
		t.Fatalf("WriteTile() error = %v", err)
	}
	path := filepath.Join(root, "2", "1", "3.webp")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written tile: %v", err)
	}
	if string(got) != string(tile.Data) {
		t.Errorf("tile data = %q, want %q", got, tile.Data)
	}
	if err := writer.WriteTile(context.Background(), tile); !errors.Is(err, os.ErrExist) {
		t.Errorf("WriteTile() duplicate error = %v, want os.ErrExist", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(tile.Data) {
		t.Errorf("duplicate write changed existing file: data=%q, error=%v", got, err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := writer.WriteTile(context.Background(), EncodedTile{XYZ: XYZ{}, Data: []byte{1}}); err == nil {
		t.Error("WriteTile() after Close() succeeded, want an error")
	}
}

func TestFilesystemWriterRejectsInvalidAndCanceledWrites(t *testing.T) {
	writer, err := NewFilesystemWriter(t.TempDir())
	if err != nil {
		t.Fatalf("NewFilesystemWriter() error = %v", err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	for _, tt := range []struct {
		name     string
		tile     EncodedTile
		wantErr  error
		wantText string
	}{
		{name: "invalid zoom", tile: EncodedTile{XYZ: XYZ{Z: MaxZoom + 1}, Data: []byte{1}}, wantErr: ErrInvalidZoom},
		{name: "empty data", tile: EncodedTile{XYZ: XYZ{}}, wantText: "empty encoded tile"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := writer.WriteTile(context.Background(), tt.tile)
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("WriteTile() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantText != "" && (err == nil || err.Error() != tt.wantText) {
				t.Errorf("WriteTile() error = %v, want %q", err, tt.wantText)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := writer.WriteTile(ctx, EncodedTile{XYZ: XYZ{}, Data: []byte{1}}); !errors.Is(err, context.Canceled) {
		t.Errorf("WriteTile() canceled error = %v, want context.Canceled", err)
	}
}

func TestFilesystemWriterDirectoryCreationError(t *testing.T) {
	root := t.TempDir()
	writer, err := NewFilesystemWriter(root)
	if err != nil {
		t.Fatalf("NewFilesystemWriter() error = %v", err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	if err := os.WriteFile(filepath.Join(root, "0"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteTile(context.Background(), EncodedTile{XYZ: XYZ{}, Data: []byte{1}}); err == nil {
		t.Error("WriteTile() with a file blocking its tile directory succeeded, want an error")
	}
}
