package ingestion

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestWatcherHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		health := NewHealth(time.Minute)
		var storageErr error
		handler := health.Handler(func(context.Context) error { return storageErr })
		check := func(path string, want int) {
			t.Helper()
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
			if res.Code != want {
				t.Fatalf("%s got %d want %d", path, res.Code, want)
			}
		}
		check("/livez", 200)
		check("/readyz", 503)
		health.scanFinished(true)
		check("/readyz", 200)
		storageErr = errors.New("unavailable")
		check("/readyz", 503)
		check("/livez", 200)
		storageErr = nil
		time.Sleep(50 * time.Second)
		health.Progress()
		time.Sleep(50 * time.Second)
		check("/livez", 200)
		check("/readyz", 200)
		time.Sleep(11 * time.Second)
		check("/livez", 503)
		check("/readyz", 503)
		health.scanFinished(false)
		check("/livez", 200)
		check("/readyz", 503)
		health.scanFinished(true)
		check("/readyz", 200)
	})
}
