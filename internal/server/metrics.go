package server

import (
	"forecast/internal/cache"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type observedResponse struct {
	http.ResponseWriter
	status, bytes int
}

func (w *observedResponse) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *observedResponse) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func (a api) instrument(mux *http.ServeMux) http.Handler {
	reg := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "forecast_http_requests_total", Help: "Completed HTTP requests."}, []string{"route", "code", "source"})
	latency := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "forecast_http_request_duration_seconds", Help: "HTTP handler duration.", Buckets: []float64{.000025, .00005, .0001, .00025, .0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 5}}, []string{"route"})
	sent := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "forecast_http_response_bytes_total", Help: "HTTP response body bytes."}, []string{"route"})
	reg.MustRegister(requests, latency, sent,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "forecast_open_archives", Help: "PMTiles files currently open."}, func() float64 { return float64(a.reader.OpenFiles()) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "forecast_catalog_archives", Help: "Rows in the active forecast snapshot."}, func() float64 { n, _, _ := a.Catalog.Stats(); return float64(n) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "forecast_catalog_loads_total", Help: "Successful snapshot loads."}, func() float64 { _, n, _ := a.Catalog.Stats(); return float64(n) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "forecast_catalog_errors_total", Help: "Failed snapshot loads."}, func() float64 { _, _, n := a.Catalog.Stats(); return float64(n) }))
	for kind, stats := range map[string]func() cache.Stats{"tile": a.tilesLRU.Stats, "directory": a.reader.DirectoryStats} {
		labels := prometheus.Labels{"cache": kind}
		reg.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "forecast_cache_bytes", Help: "Estimated memory used by cache entries.", ConstLabels: labels}, func() float64 { return float64(stats().Bytes) }))
		for name, value := range map[string]func(cache.Stats) uint64{
			"hits":      func(s cache.Stats) uint64 { return s.Hits },
			"misses":    func(s cache.Stats) uint64 { return s.Misses },
			"waits":     func(s cache.Stats) uint64 { return s.Waits },
			"evictions": func(s cache.Stats) uint64 { return s.Evictions },
		} {
			reg.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: "forecast_cache_" + name + "_total", Help: "Cache " + name + ".", ConstLabels: labels}, func() float64 { return float64(value(stats())) }))
		}
	}
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		out := &observedResponse{ResponseWriter: w, status: 200}
		mux.ServeHTTP(out, r)
		// Only route templates and server-generated values become labels.
		route := r.Pattern
		if route == "GET /metrics" {
			return
		}
		if route == "" {
			route = "unmatched"
		}
		source := out.Header().Get("X-Forecast-Source")
		if source == "" {
			source = "none"
		}
		requests.WithLabelValues(route, strconv.Itoa(out.status), source).Inc()
		latency.WithLabelValues(route).Observe(time.Since(start).Seconds())
		if r.Method != "HEAD" {
			sent.WithLabelValues(route).Add(float64(out.bytes))
		}
	})
}
