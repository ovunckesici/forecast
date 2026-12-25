package server

import (
	"forecast/internal/catalog"
	"forecast/internal/resolver"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCORSPreflight(t *testing.T) {
	c, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := New(resolver.Resolver{Catalog: c})
	defer h.Close()

	paths := []string{
		"/livez",
		"/readyz",
		"/v1/timeline",
		"/v1/forecast?time=1782864000",
		"/v1/tiles/1782864000/6/37/24.webp",
		"/metrics",
		"/missing",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodOptions, path, nil)
			req.Header.Set("Origin", "https://map.example")
			req.Header.Set("Access-Control-Request-Method", http.MethodGet)
			req.Header.Set("Access-Control-Request-Headers", "authorization, x-map-client")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
				t.Fatalf("OPTIONS %s: status=%d body=%q", path, w.Code, w.Body.String())
			}
			if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
			}
			if got := w.Header().Get("Access-Control-Allow-Methods"); got != "GET, HEAD, OPTIONS" {
				t.Errorf("Access-Control-Allow-Methods = %q", got)
			}
			if got := w.Header().Get("Access-Control-Allow-Headers"); got != "authorization, x-map-client" {
				t.Errorf("Access-Control-Allow-Headers = %q", got)
			}
			if got := w.Header().Get("Access-Control-Expose-Headers"); got != "ETag, X-Forecast-Source, X-Valid-Time, X-Run-Time, X-Stale" {
				t.Errorf("Access-Control-Expose-Headers = %q", got)
			}
			if !hasVary(w.Header(), "Access-Control-Request-Headers") {
				t.Errorf("Vary does not include Access-Control-Request-Headers: %q", w.Header().Get("Vary"))
			}
			if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("Access-Control-Allow-Credentials = %q, want absent", got)
			}
		})
	}
}

func TestCORSMethodsAndErrors(t *testing.T) {
	c, err := catalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := New(resolver.Resolver{Catalog: c, Tolerance: 30 * time.Minute})
	defer h.Close()

	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/livez", http.StatusOK},
		{http.MethodHead, "/livez", http.StatusOK},
		{http.MethodGet, "/v1/forecast?time=1782864000000", http.StatusBadRequest},
		{http.MethodGet, "/v1/forecast?time=1782864000", http.StatusNotFound},
		{http.MethodPost, "/livez", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Origin", "https://map.example")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
			}
			if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("Access-Control-Allow-Credentials = %q, want absent", got)
			}
		})
	}
}

func hasVary(header http.Header, want string) bool {
	for _, value := range header.Values("Vary") {
		for _, field := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(field), want) {
				return true
			}
		}
	}
	return false
}
