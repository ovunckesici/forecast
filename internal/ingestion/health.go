package ingestion

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

// Health tracks worker progress independently of upstream file arrivals.
type Health struct {
	mu      sync.Mutex
	last    time.Time
	scanned bool
	timeout time.Duration
}

func NewHealth(timeout time.Duration) *Health {
	return &Health{last: time.Now(), timeout: timeout}
}

func (h *Health) Progress() {
	h.mu.Lock()
	h.last = time.Now()
	h.mu.Unlock()
}

func (h *Health) scanFinished(success bool) {
	h.mu.Lock()
	h.last = time.Now()
	h.scanned = success
	h.mu.Unlock()
}

func (h *Health) Handler(check func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	probe := func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		alive := time.Since(h.last) < h.timeout
		scanned := h.scanned
		h.mu.Unlock()
		if !alive {
			http.Error(w, "watcher stalled", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/readyz" {
			if !scanned {
				http.Error(w, "waiting for successful scan", http.StatusServiceUnavailable)
				return
			}
			if check != nil {
				ctx, cancel := context.WithTimeout(r.Context(), time.Second)
				defer cancel()
				if check(ctx) != nil {
					http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
					return
				}
			}
		}
		w.WriteHeader(http.StatusOK)
	}
	mux.HandleFunc("GET /livez", probe)
	mux.HandleFunc("GET /readyz", probe)
	return mux
}

// RunWithHealth stops both loops if the listener fails or the command is canceled.
func (w *Watcher) RunWithHealth(ctx context.Context, addr string, h *Health, check func(context.Context) error) error {
	if addr == "" {
		return w.Run(ctx)
	}
	if h.timeout <= w.interval {
		return errors.New("health timeout must exceed scan interval")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	w.health = h
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := http.Server{Handler: h.Handler(check), ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		done <- err
		cancel()
	}()
	runErr := w.Run(ctx)
	closeErr := server.Close()
	return errors.Join(runErr, closeErr, <-done)
}
