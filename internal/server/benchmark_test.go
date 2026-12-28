package server

import (
	"crypto/sha256"
	"fmt"
	"forecast/internal/catalog"
	"forecast/internal/resolver"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"sync/atomic"
	"testing"
	"time"
)

// BenchmarkHTTP uses a real loopback connection and the published PoC catalog.
func BenchmarkHTTP(b *testing.B) {
	dir := os.Getenv("FORECAST_BENCH_DIR")
	if dir == "" {
		b.Skip("set FORECAST_BENCH_DIR to the published cloud-poc directory")
	}
	c, err := catalog.Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	for _, name := range []string{"Regional", "DataRegional", "Mixed", "GlobalScan", "Conditional"} {
		b.Run(name, func(b *testing.B) {
			r := resolver.Resolver{Catalog: c, Tolerance: 30 * time.Minute, StaleAfter: 12 * time.Hour}
			var handler *Handler
			switch os.Getenv("FORECAST_BENCH_MODE") {
			case "pool":
				handler = NewWithCache(r, 64, 0, 0)
			case "directory":
				handler = NewWithCache(r, 64, 16<<20, 0)
			default:
				handler = New(r)
			}
			defer handler.Close()
			srv := httptest.NewServer(handler)
			defer srv.Close()
			client := srv.Client()
			client.Transport.(*http.Transport).MaxIdleConnsPerHost = 16
			route := "tiles"
			if name == "DataRegional" {
				route = "data"
			}
			urls := []string{}
			for i := range 16 {
				coords := "6/37/24"
				if name == "Mixed" || name == "Conditional" {
					coords = []string{"6/37/24", "6/1/1", "0/0/0", "4/1/1"}[i%4]
				}
				urls = append(urls, fmt.Sprintf("%s/v1/%s/%d/%s.webp", srv.URL, route, 1782867600+3600*(i/4), coords))
			}
			if name == "GlobalScan" {
				urls = nil
				for i := range 256 {
					urls = append(urls, fmt.Sprintf("%s/v1/tiles/1783728000/4/%d/%d.webp", srv.URL, i/16, i%16))
				}
			}
			tags := map[string]string{}
			var count304, bodyBytes atomic.Int64
			request := func(url string, measured bool) [32]byte {
				req, err := http.NewRequest("GET", url, nil)
				if err != nil {
					panic(err)
				}
				if measured && name == "Conditional" {
					req.Header.Set("If-None-Match", tags[url])
				}
				res, err := client.Do(req)
				if err != nil {
					panic(err)
				}
				defer res.Body.Close()
				if measured && name == "Conditional" && res.StatusCode == 304 {
					if res.Header.Get("ETag") != tags[url] {
						panic("validator changed")
					}
					count304.Add(1)
					return [32]byte{}
				}
				if res.StatusCode != 200 {
					panic(url + res.Status)
				}
				h := sha256.New()
				io.WriteString(h, res.Header.Get("X-Forecast-Source"))
				body, err := io.ReadAll(res.Body)
				if measured {
					bodyBytes.Add(int64(len(body)))
				} else {
					tags[url] = fmt.Sprintf("\"%x\"", sha256.Sum256(body))
				}
				h.Write(body)
				if err != nil {
					panic(err)
				}
				return [32]byte(h.Sum(nil))
			}
			hashes := make([][32]byte, len(urls))
			digest := sha256.New()
			for i, url := range urls {
				hashes[i] = request(url, false)
				digest.Write(hashes[i][:])
			}
			b.Logf("digest %x", digest.Sum(nil))
			samples := make([]time.Duration, b.N)
			var seq atomic.Uint64
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					i := int(seq.Add(1) - 1)
					k := i % len(urls)
					start := time.Now()
					if got := request(urls[k], true); got != hashes[k] && got != ([32]byte{}) {
						panic("response changed")
					}
					samples[i] = time.Since(start)
				}
			})
			b.StopTimer()
			b.ReportMetric(float64(count304.Load()), "responses304")
			b.ReportMetric(float64(bodyBytes.Load())/float64(b.N), "bodyBytes/op")
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			b.ReportMetric(float64(samples[len(samples)*95/100].Microseconds()), "us/p95")
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
		})
	}
}
