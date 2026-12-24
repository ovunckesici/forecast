package pmtiles

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"forecast/internal/tile"
	"io"
	"os"
	"sort"
)

var ErrMissing = errors.New("tile absent")
var errInvalid = errors.New("invalid or unsupported PMTiles v3 archive")

// Hilbert order within a zoom level, after all lower zoom levels.
func tileID(t tile.XYZ) uint64 {
	id := ((uint64(1) << (2 * t.Z)) - 1) / 3
	x, y := t.X, t.Y
	for k := t.Z - 1; k >= 0; k-- {
		bit := 1 << k
		a, b := (x>>k)&1, (y>>k)&1
		id += uint64((3*a)^b) << (2 * k)
		if b == 0 {
			if a == 1 {
				x, y = bit-1-x, bit-1-y
			}
			x, y = y, x
		}
	}
	return id
}

type entry struct{ id, run, length, offset uint64 }

func decodeDirectory(data []byte, compression byte) ([]entry, error) {
	if compression == 2 {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		data, err = io.ReadAll(io.LimitReader(gz, 16<<20))
		if err != nil {
			return nil, err
		}
	} else if compression != 1 {
		return nil, errInvalid
	}
	r := bytes.NewReader(data)
	n, err := binary.ReadUvarint(r)
	if err != nil || n > 1<<18 || n > uint64(r.Len()/4) {
		return nil, errInvalid
	}
	entries := make([]entry, n)
	for column := range 4 {
		var prev entry
		for i := range entries {
			v, err := binary.ReadUvarint(r)
			if err != nil {
				return nil, err
			}
			e := &entries[i]
			switch column {
			case 0:
				e.id = prev.id + v
			case 1:
				e.run = v
			case 2:
				e.length = v
			case 3:
				if v == 0 {
					if i == 0 {
						return nil, errInvalid
					}
					e.offset = prev.offset + prev.length
				} else {
					e.offset = v - 1
				}
			}
			prev = *e
		}
	}
	return entries, nil
}
func lookup(entries []entry, id uint64) (entry, error) {
	i := sort.Search(len(entries), func(i int) bool { return entries[i].id > id })
	if i == 0 {
		return entry{}, ErrMissing
	}
	e := entries[i-1]
	if e.run != 0 && id-e.id >= e.run {
		return entry{}, ErrMissing
	}
	return e, nil
}

func block(f *os.File, base, size, offset, length uint64) ([]byte, error) {
	if length == 0 || length > 16<<20 || offset > size || length > size-offset || base > 1<<62 || offset > 1<<62 {
		return nil, errInvalid
	}
	data := make([]byte, length)
	_, err := f.ReadAt(data, int64(base+offset))
	return data, err
}

// ReadTile reads only the header, relevant directories and one WebP payload.
func ReadTile(path string, t tile.XYZ) ([]byte, error) {
	r := NewReader(1, 0)
	defer r.Close()
	f, err := r.Acquire(path)
	if err != nil {
		return nil, err
	}
	defer f.Release()
	return f.ReadTile(t)
}

func (f *File) readHeader() error {
	h := f.header[:]
	if _, err := f.file.ReadAt(h, 0); err != nil {
		return err
	}
	if string(h[:8]) != "PMTiles\x03" || h[98] != 1 || h[99] != 4 {
		return errInvalid
	}
	return nil
}

func (f *File) ReadTile(t tile.XYZ) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	h := f.header[:]
	u := func(i int) uint64 { return binary.LittleEndian.Uint64(h[i:]) }
	id := tileID(t)
	base, size, offset, length := u(8), u(16), uint64(0), u(16)
	for range 4 {
		if offset > size || length > size-offset || base > 1<<62 || offset > 1<<62 {
			return nil, errInvalid
		}
		key := directoryKey{f.generation, base + offset, length}
		entries, err := f.reader.dirs.Get(key, func() ([]entry, int64, error) {
			data, err := block(f.file, base, size, offset, length)
			if err != nil {
				return nil, 0, err
			}
			entries, err := decodeDirectory(data, h[97])
			return entries, int64(len(entries))*32 + 128, err
		})
		if err != nil {
			return nil, err
		}
		e, err := lookup(entries, id)
		if err != nil {
			return nil, err
		}
		if e.run > 0 {
			payload, err := block(f.file, u(56), u(64), e.offset, e.length)
			if err != nil {
				return nil, err
			}
			if len(payload) < 12 || string(payload[:4]) != "RIFF" || string(payload[8:12]) != "WEBP" {
				return nil, errInvalid
			}
			return payload, nil
		}
		base, size, offset, length = u(40), u(48), e.offset, e.length
	}
	return nil, errInvalid
}
