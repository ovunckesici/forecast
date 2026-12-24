package pmtiles

import (
	"container/list"
	"errors"
	"forecast/internal/cache"
	"os"
	"sync"
)

type directoryKey struct{ generation, offset, length uint64 }
type Reader struct {
	mu         sync.Mutex
	changed    *sync.Cond
	files      map[string]*File
	idle       list.List
	limit      int
	generation uint64
	closed     bool
	dirs       *cache.LRU[directoryKey, []entry]
}
type File struct {
	reader     *Reader
	path       string
	file       *os.File
	info       os.FileInfo
	header     [127]byte
	generation uint64
	users      int
	idle       *list.Element
}

func NewReader(limit int, dirBytes int64) *Reader {
	r := &Reader{limit: max(1, limit), files: make(map[string]*File), dirs: cache.New[directoryKey, []entry](dirBytes)}
	r.changed = sync.NewCond(&r.mu)
	return r
}

// Acquire leases an archive. Release it before acquiring a second one.
// Active leases share ReadAt and cannot be evicted.
func (r *Reader) Acquire(path string) (*File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		if r.closed {
			return nil, os.ErrClosed
		}
		if f := r.files[path]; f != nil {
			info, err := os.Stat(path)
			if err != nil {
				return nil, err
			}
			if os.SameFile(info, f.info) && info.Size() == f.info.Size() && info.ModTime().Equal(f.info.ModTime()) {
				if f.idle != nil {
					r.idle.Remove(f.idle)
					f.idle = nil
				}
				f.users++
				return f, nil
			}
			if f.users > 0 {
				r.changed.Wait()
				continue
			}
			r.drop(f)
		}
		if len(r.files) < r.limit {
			break
		}
		if e := r.idle.Back(); e != nil {
			r.drop(e.Value.(*File))
			break
		}
		r.changed.Wait()
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	f := &File{reader: r, path: path, file: file, users: 1}
	f.info, err = file.Stat()
	if err == nil {
		err = f.readHeader()
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	r.generation++
	f.generation = r.generation
	r.files[path] = f
	return f, nil
}

func (f *File) Generation() uint64 { return f.generation }
func (f *File) Release() {
	r := f.reader
	r.mu.Lock()
	defer r.mu.Unlock()
	f.users--
	if f.users == 0 {
		f.idle = r.idle.PushFront(f)
		r.changed.Broadcast()
	}
}
func (r *Reader) drop(f *File) error {
	r.idle.Remove(f.idle)
	delete(r.files, f.path)
	return f.file.Close()
}
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.changed.Broadcast()
	for len(r.files) != r.idle.Len() {
		r.changed.Wait()
	}
	var err error
	for _, f := range r.files {
		err = errors.Join(err, r.drop(f))
	}
	return err
}

func (r *Reader) OpenFiles() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.files)
}
func (r *Reader) DirectoryStats() cache.Stats { return r.dirs.Stats() }
