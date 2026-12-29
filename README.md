# Forecast

Forecast turns meteorological files into time-indexed map tiles. A web map asks for a time and an XYZ coordinate. The server selects the forecast run, finds the right PMTiles archive, and returns a transparent WebP overlay.

```http
GET /v1/tiles/1782864000/6/37/24.webp
```

The project was built for teams that receive regional and global forecasts in a shared directory. Other services can keep using the original NetCDF and GRIB files while Forecast publishes a separate archive for each forecast time. A map can then replay past forecasts, step through future predictions, and show the age of the model run without knowing file names or variable names.

**Current scope** — The working layer is instantaneous total cloud cover (TCC). The repository includes a Go CLI and an HTTP API for external map clients. Wind, temperature, precipitation, and arbitrary meteorological variables are outside the current publishing pipeline.

[Quick start](#quick-start) · [Docker and Kubernetes](deploy/README.md) · [Input formats](#input-formats) · [CLI reference](#cli-reference) · [HTTP API](#http-api) · [Configuration](#configuration) · [Operations](#operations) · [Development](#development)

## Quick start

### Build from source

Run these commands from the repository root. The examples use a POSIX shell.

| Dependency | Purpose |
|---|---|
| Go 1.27.5 or a compatible newer toolchain | Build the version declared in [go.mod](go.mod) |
| C compiler, CGO and `pkg-config` | Link the native decoders, encoder and SQLite driver |
| NetCDF-C, ecCodes and libwebp development files | Read scientific data and encode/decode WebP |
| ecCodes definitions | Interpret GRIB metadata at runtime |
| `ncgen` | Create the small demo below |
| `go-pmtiles` | Convert and verify archives for publication or PMTiles export |

Install the native libraries with their headers and pkg-config files. On macOS with Homebrew, for example, run `brew install pkg-config netcdf eccodes webp`. The Go SQLite driver uses its bundled SQLite by default.

```sh
pkg-config --modversion netcdf eccodes libwebp
mkdir -p bin
export PATH="$PWD/bin:$PATH"
export CGO_ENABLED=1
go build -o bin/forecastctl ./cmd/forecastctl
GOBIN="$PWD/bin" go install github.com/protomaps/go-pmtiles@v1.31.2
forecastctl version
forecastctl config validate
```

The server reads PMTiles directly. Only the publisher and PMTiles export need the external converter. In a new shell, add the project's `bin` directory to `PATH` again or use absolute paths.

### Publish a two-hour demo

No forecast download is required. This synthetic grid covers part of Europe and the Mediterranean. The cloud pattern changes between 00:00 and 01:00 UTC on July 1, 2026.

```sh
mkdir -p data/demo/raw
ncgen -o data/demo/raw/cloud.nc <<'CDL'
netcdf cloud {
dimensions:
  time = 2 ;
  latitude = 3 ;
  longitude = 4 ;
variables:
  int time(time) ;
    time:units = "hours since 2026-07-01T00:00:00" ;
  double latitude(latitude) ;
  double longitude(longitude) ;
  double tcc(time, latitude, longitude) ;
    tcc:units = "0-1" ;
data:
  time = 0, 1 ;
  latitude = 30, 40, 50 ;
  longitude = 10, 25, 40, 55 ;
  tcc = 0, 0.2, 0.4, 0.1,  0.2, 1, 0.6, 0.2,  0.1, 0.5, 0.3, 0,
        0, 0.1, 0.2, 0.4,  0.1, 0.2, 1, 0.6,  0, 0.1, 0.5, 0.3 ;
}
CDL
forecastctl publish -i data/demo/raw/cloud.nc -o data/demo/archives
forecastctl serve -d data/demo/archives --addr 127.0.0.1:8080
```

In another terminal, check the published times and download a tile.

```sh
base=http://127.0.0.1:8080
curl -fsS "$base/v1/timeline"
curl -fsS "$base/v1/forecast?time=1782864000"
curl -fsS -D - "$base/v1/tiles/1782864000/6/37/24.webp" -o data/demo/tile.webp
```

Expect two timestamps, `1782864000` and `1782867600`. Use those times for the demo. A request for `now` returns 404 outside the configured tolerance. A historical model run can be marked stale and still be available.

## Input formats

| Input | Supported data | Default publication |
|---|---|---|
| NetCDF `.nc`, `.nc4` | Regular longitude/latitude grid, `tcc(time, latitude, longitude)`, units `0-1` | Priority 100, zoom 0–6 |
| GRIB1/2 `.grib`, `.grib1`, `.grib2`, `.grb`, `.grb2` | Global instantaneous `tcc` on `reduced_gg` or `regular_ll` grids | Priority 50, zoom 0–4 |

**NetCDF.** Use one-dimensional spatial coordinate variables and an increasing `time` axis. The publisher interprets the origin of `seconds`, `minutes`, `hours`, or `days since …` as the model run time. Offsets must be nonnegative and resolve to whole seconds. An origin without a timezone is interpreted as UTC. Verify that your provider uses this convention before relying on run age or lead time.

**GRIB.** ecCodes supplies run and validity times. The decoder supports scanning mode 0, full reduced Gaussian grids starting at 0° longitude, and global regular latitude/longitude grids. It interpolates each latitude ring independently across the longitude seam. Fractional and percentage cloud cover are supported. Pressure-level fields and fully missing messages are skipped. Multiple selected messages with the same valid time in one file are rejected. A file with no usable TCC produces no archive.

The extension allowlist controls discovery. Both publishing commands select a decoder from the file signature after structural checks. Add `.grb1` to the allowlist to discover that suffix.

## CLI reference

Run `forecastctl --help` to list commands. Every command and subcommand accepts `-h, --help`. Use `--recursive=false` to disable a boolean that defaults to true. Durations use Go syntax such as `500ms`, `30m`, or `1h30m`.

### Help, version, configuration and completion

| Command | Behavior |
|---|---|
| `forecastctl help [command ...]` | Show help for a command path, for example `forecastctl help config show` |
| `forecastctl version` | Print version, commit, build time, Go version and platform |
| `forecastctl config` | List configuration subcommands |
| `forecastctl config show` | Print app, log, storage and ingestion settings as JSON. Server settings are currently omitted. Durations appear in nanoseconds. |
| `forecastctl config validate` | Load and validate shared configuration. Server-specific limits are checked by `serve`. |
| `forecastctl completion` | List supported shells |
| `forecastctl completion bash`, `fish`, `powershell`, or `zsh` | Write a shell completion script to stdout. Each shell accepts `--no-descriptions` to omit descriptions. |

For the current Bash session, run `source <(forecastctl completion bash)`. For other shells, see `forecastctl completion <shell> --help` for installation instructions.

### scan

List candidate files once. Scanning uses the configured extension filter. It does not wait for stability or publish data.

```sh
forecastctl scan -d data/demo/raw -o json --recursive=false
```

| Option | Default | Purpose |
|---|---|---|
| `-d, --directory` | Configured raw directory | Input directory |
| `-o, --output` | `table` | Output format, `table` or `json` |
| `-r, --recursive` | Configured, normally `true` | Include subdirectories |

### watch

Poll a directory for stable files. By default the watcher detects, validates and fingerprints files. **Pass `--publish` to generate archives.** One directory can contain both NetCDF and GRIB.

```sh
forecastctl watch -d data/demo/raw --publish -o data/demo/archives \
  --interval 10s --stability-interval 10s --stable-checks 3
```

| Option | Default | Purpose |
|---|---|---|
| `-d, --directory` | Configured raw directory | Directory to monitor |
| `-i, --interval` | `60s` | Delay between scan cycles |
| `-r, --recursive` | `true` | Scan subdirectories |
| `--stability-interval` | `60s` | Minimum time between counted observations |
| `--stable-checks` | `3` | Required observations with unchanged size and modification time, at least 2 |
| `--health-addr` | Disabled | Optional watcher HTTP listener, for example `:8081` for Kubernetes or `127.0.0.1:8081` locally |
| `--health-timeout` | `15m` | Maximum time without progress when probes are enabled. Must exceed the scan interval. |
| `--publish` | `false` | Publish supported cloud frames after validation |

The watcher also accepts all shared publication options below. Explicit priority and zoom overrides apply to every input format in that watcher. Files are processed sequentially. Workers parallelize tiles within a frame. Once a version succeeds, the running watcher skips it until it changes. Failed files can be retried. A GRIB file without usable cloud cover is logged and skipped.

### publish

Publish every supported frame in one file. Use this command for a file that has finished writing. It bypasses the watcher's stability checks.

```sh
forecastctl publish -i /raw/regional.nc -o /archives
forecastctl publish -i /raw/global.grib -o /archives --max-zoom 4
```

`-i, --input` is required for `publish`. For `watch`, the same short flag means scan interval.

| Shared publication option | Default | Purpose |
|---|---|---|
| `-o, --output` | Configured output directory | Store PMTiles and `catalog.sqlite` together |
| `--data-tiles` | false | Also publish a lossless 257 × 257 TCC grid for each frame |
| `--max-zoom` | NetCDF 6, GRIB 4 | Highest zoom to generate, inclusive |
| `--priority` | NetCDF 100, GRIB 50 | Higher values win among equally fresh candidates at the selected time |
| `-w, --workers` | `8` | Concurrent tile workers, 1–256 |
| `--pmtiles-binary` | `go-pmtiles` | Converter executable name or path |

The publisher hashes the source while copying it to a private snapshot. A single conversion worker converts and verifies each MBTiles file while the renderer prepares the next frame. The publisher uses 256 px lossless WebP tiles and preserves source order. Each verified frame is registered independently. Repeating a publication verifies existing archives and updates priority. If a later frame fails, earlier frames remain available.

### render, tile and pyramid

Use these commands to inspect a single **NetCDF** frame. They do not register output in the forecast catalog.

```sh
input=data/demo/raw/cloud.nc
forecastctl render -i "$input" -o data/demo/frame.webp -t 1 -p grayscale
forecastctl tile -i "$input" -o data/demo/detail.webp -z 6 -x 37 -y 24
forecastctl pyramid -i "$input" -o data/demo/xyz --max-zoom 4
forecastctl pyramid -i "$input" -o data/demo/cloud.mbtiles --format mbtiles
forecastctl pyramid -i "$input" -o data/demo/cloud.pmtiles --format pmtiles
```

| Option | Applies to | Default | Purpose |
|---|---|---|---|
| `-i, --input` | All three | Required | NetCDF path |
| `-o, --output` | All three | Required | New `.webp` file for render/tile, directory or archive path for pyramid |
| `-v, --variable` | All three | `tcc` | Cloud fraction variable with units `0-1` |
| `-t, --time-index` | All three | `0` | Zero-based frame index, independent of Unix time |
| `-p, --palette` | All three | `cloud` | White cloud opacity or opaque `grayscale` |
| `--size` | tile, pyramid | `256` | Tile width and height in pixels, 256 or 512 |
| `-z, --zoom` | tile | Required | XYZ zoom, 0–30 |
| `-x, --x` | tile | Required | Column from the west, 0 through 2ᶻ − 1 |
| `-y, --y` | tile | Required | Row from the north, 0 through 2ᶻ − 1 |
| `--format` | pyramid | `directory` | `directory`, `mbtiles`, or `pmtiles` |
| `--min-zoom` | pyramid | `0` | First zoom, inclusive |
| `--max-zoom` | pyramid | `6` | Last zoom, inclusive, at most 30 |
| `-w, --workers` | pyramid | Go's `GOMAXPROCS` | Parallel tile workers, 1–256 |
| `--pmtiles-binary` | pyramid | `go-pmtiles` | Converter for PMTiles output |

`render` writes a north-up image at the source grid size. `tile` and `pyramid` sample Web Mercator pixel centers using bilinear interpolation. Directory output uses `{z}/{x}/{y}.webp`. MBTiles uses TMS row numbering internally. Choose new output paths to avoid overwriting files. Start with low zoom levels because each additional global zoom quadruples the tile count.

### serve

Start the HTTP API. Point the server at the directory populated by `publish` or `watch --publish`. Copying standalone PMTiles files into an empty directory does not register them.

```sh
forecastctl serve -d data/demo/archives --addr 127.0.0.1:8080 \
  --tolerance 90m --stale-after 12h
```

| Option | Default | Purpose |
|---|---|---|
| `-d, --directory` | Configured output directory | Catalog and archive root |
| `--addr` | `127.0.0.1:8080` | Listen address and port |
| `--tolerance` | `90m` | Maximum absolute time difference. Use `0s` for exact matches. |
| `--stale-after` | `12h` | Positive model age threshold for stale status |

## HTTP API

### Optional TCC data tiles

Use `publish --data-tiles` or `watch --publish --data-tiles` to create a second PMTiles archive per valid time. Re-run publish on the original input with the same zoom to backfill an existing catalog. Keep the `grid257-v1-` companion beside its overlay when copying or deleting archives. Both formats together need roughly twice the storage.

| GET path | Representation |
| --- | --- |
| `/v1/tiles/{time}/{z}/{x}/{y}.webp` | Existing 256 × 256 white overlay, alpha indicates TCC |
| `/v1/data/{time}/{z}/{x}/{y}.webp` | Lossless 257 × 257 vertex grid, red divided by 255 gives TCC, alpha 255 means valid and 0 means missing. Green and blue are reserved. |
| `/v1/data/metadata` | Grid encoding and timeline filtered to available companion archives |

Both requests use the same time and source selection rules. Missing companions are skipped. The data route returns 404 when no matching grid exists. Check the response time and source headers when comparing partially backfilled catalogs.

Each tile covers 256 cells per axis. Adjacent grids duplicate their common edge. For linear filtering use texture coordinates `(0.5 + 256 * uv) / 257`, with tile-local `uv` in [0,1]. Disable color conversion, exclude missing samples and normalize the remaining weights before applying a palette.

Grid tiles use libwebp lossless preset 3 with exact transparent pixels. Existing archives are reused on publish. To compare encoder settings, publish into a fresh directory. The overlay encoder remains unchanged.

For temporal playback, prefetch the next timestamp and use one GPU texture per time. Sample both grids at the same position. For valid samples use `mix(tcc0, tcc1, (time - t0) / (t1 - t0))` before applying the palette. Premultiply red by validity before texture filtering and divide the blended red by blended validity when positive. Keep zero validity transparent. This is linear interpolation of cloud fraction at a fixed location. It does not estimate motion.

Reproduce the comparison with the local July 2026 fixture and go-pmtiles on PATH.

```sh
forecastctl publish -i testdata/GKT_20260701_00UTC_Regional_TCC.nc -o data/grid-poc --data-tiles
FORECAST_TCC_FIXTURE="$PWD/testdata/GKT_20260701_00UTC_Regional_TCC.nc" go test ./internal/pipeline -run TestCompareTCC -v -count=1
FORECAST_BENCH_DIR="$PWD/data/grid-poc" go test ./internal/server -run '^$' -bench 'BenchmarkHTTP/(Data)?Regional$' -cpu=4 -count=3
forecastctl serve -d data/grid-poc --addr 127.0.0.1:18735
```

The comparison uses 24 interior tiles at zoom 6 in the first frame. It measures serial generation plus encoding, WebP decoding, and reconstruction error against the source sampler at twice the display resolution. Edge jump compares both sides of a shared edge with per-tile clamping. HTTP benchmarks use warm caches and loopback connections.

### Standard API

The application serves the API and metrics on the same port. Use Unix **seconds** in UTC or the literal `now` wherever a request accepts a time. CORS allows requests from any origin without credentials; `GET`, `HEAD` and `OPTIONS` are allowed. Preflight `OPTIONS` requests return `204`, and requested headers are allowed. JavaScript clients can read the tile ETag and forecast metadata headers.

| GET endpoint | Response |
|---|---|
| `/v1/timeline` | Distinct valid times in ascending order, UTC bounds, interval and maximum serving zoom |
| `/v1/forecast?time={time}` | Preferred forecast metadata without a location filter |
| `/v1/tiles/{time}/{z}/{x}/{y}.webp` | A 256 × 256 WebP tile in XYZ coordinates |
| `/livez`, `/readyz` | API liveness and catalog readiness |
| `/metrics` | Prometheus exposition endpoint |

### Reading the timeline

Read `times` from `/v1/timeline` and use the selected entry directly in the tile URL. The optional `revisions` object maps Unix seconds to opaque per-time catalog fingerprints. External clients can use these to refresh tiles when the time list stays unchanged. Check for an empty array before using the bounds. A zero `intervalSeconds` indicates an irregular series or fewer than two times.

```json
{
  "minTime": "2026-07-01T00:00:00Z",
  "maxTime": "2026-07-01T01:00:00Z",
  "intervalSeconds": 3600,
  "maxZoom": 6,
  "times": [1782864000, 1782867600]
}
```

### Forecast selection

A **run time** is when the model was initialized. A **valid time** is when its prediction applies. **Lead time** is the difference between them. A long lead time does not by itself mean that the model run is stale.

1. Filter by the time tolerance and, for tile requests, zoom and geographic coverage.
2. Prefer the closest valid time. A tie goes to the earlier time.
3. At that time, prefer a fresh run, then higher priority, then the newer run. Remaining ties favor regional coverage and higher native zoom.
4. Try the next candidate if an archive or tile is unavailable. For a regional boundary tile, fill pixels outside the regional bounds from a global forecast at the same valid time when available. Transparent regional pixels inside the bounds represent clear sky.
5. Global imagery can be resampled from a parent tile up to zoom 6 when its native maximum is lower. This does not add forecast detail.

The built-in tolerance is `90m`, so a three-hour series can serve the entire interval between forecasts using its nearest entry: at 07:00, a 06:00 forecast is selected; at 08:00, a 09:00 forecast is selected; and an exact midpoint selects the earlier forecast. Requests more than 90 minutes from any available forecast still return 404. An explicit `FORECAST_SERVER_TOLERANCE` setting or `--tolerance` flag overrides this default, so update any existing `30m` setting to `90m` to avoid gaps.

The metadata endpoint returns `requestedTime`, `validTime`, `runTime`, `leadHours`, `offsetSeconds` (valid minus requested), `source`, `stale` and `available`. Staleness is evaluated against the current server clock. Since this endpoint has no location, the actual tile may use a different source.

### Tile responses and caching

Inspect `X-Forecast-Source` (`regional`, `global`, or `regional+global`), `X-Valid-Time`, `X-Run-Time` and `X-Stale` on the tile response. A strong ETag identifies the final WebP bytes. Clients can store the response and revalidate it using `If-None-Match`. The server recalculates source and freshness metadata during revalidation.

```sh
url=http://127.0.0.1:8080/v1/tiles/1782864000/6/37/24.webp
tag=$(curl -fsSI "$url" | awk 'tolower($1)=="etag:" {print $2}' | tr -d '\r')
curl -sS -D - -o /dev/null -H "If-None-Match: $tag" "$url"
```

| Status | Meaning |
|---|---|
| 200 | Tile or metadata available |
| 304 | Matching tile ETag, no response body |
| 400 | Invalid timestamp or tile coordinates |
| 404 | No matching time, coverage or tile |
| 500 | Catalog unavailable |
| 503 | An archive read failed and no fallback succeeded |

## Configuration

Run from the intended working directory. Forecast loads an optional `.env` there using godotenv and reads settings with Viper. Explicit command flags take precedence over corresponding settings. Process environment variables take precedence over `.env`, then built-in defaults apply. See [.env.example](.env.example) for a development configuration with verbose text logging.

The tables list the built-in defaults. Paths are relative to the working directory unless absolute. Keep storage directories distinct.

| Environment variable | Default | Purpose |
|---|---|---|
| `FORECAST_APP_NAME` | `forecast` | Application name in logs |
| `FORECAST_APP_ENV` | `development` | `development`, `test`, `staging`, or `production` |
| `FORECAST_APP_TIMEZONE` | `UTC` | Only UTC is supported |
| `FORECAST_APP_SHUTDOWN_TIMEOUT` | `30s` | Graceful HTTP shutdown timeout |
| `FORECAST_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `FORECAST_LOG_FORMAT` | `json` | `json` or `text` |
| `FORECAST_LOG_ADD_SOURCE` | `false` | Include source locations |
| `FORECAST_STORAGE_DRIVER` | `filesystem` | Only filesystem storage is implemented |
| `FORECAST_STORAGE_RAW_DIR` | `./testdata` | Input directory for scan and watch |
| `FORECAST_STORAGE_OUTPUT_DIR` | `./data/archives` | Published archives and SQLite catalog |
| `FORECAST_STORAGE_STAGING_DIR` | `./data/staging` | Reserved staging path |
| `FORECAST_STORAGE_TEMP_DIR` | `./data/tmp` | Reserved path. Publication currently uses the OS temporary directory. |
| `FORECAST_STORAGE_GEOMETRY_DIR` | `./data/geometry` | Reserved geometry path |

| Environment variable | Default | Purpose |
|---|---|---|
| `FORECAST_INGESTION_ENABLED` | `true` | Ingestion configuration switch. Explicit `watch` enables ingestion. |
| `FORECAST_INGESTION_SCAN_INTERVAL` | `60s` | Delay between scans |
| `FORECAST_INGESTION_STABILITY_INTERVAL` | `60s` | Minimum observation interval |
| `FORECAST_INGESTION_STABLE_CHECKS` | `3` | Consecutive stable observations |
| `FORECAST_INGESTION_RECURSIVE` | `true` | Traverse subdirectories |
| `FORECAST_INGESTION_FOLLOW_SYMLINKS` | `false` | Keep false. Following symlinks is unsupported. |
| `FORECAST_INGESTION_EXTENSIONS` | `.grib,.grib1,.grib2,.grb,.grb2,.nc,.nc4` | Comma-separated extension allowlist |
| `FORECAST_INGESTION_MAX_CONCURRENT_SCANS` | `1` | Validated setting. The watcher currently runs one scan at a time. |

| Environment variable | Default | Purpose |
|---|---|---|
| `FORECAST_SERVER_ADDRESS` | `127.0.0.1:8080` | HTTP listen address |
| `FORECAST_SERVER_TOLERANCE` | `90m` | Allowed valid-time offset |
| `FORECAST_SERVER_STALE_AFTER` | `12h` | Maximum fresh run age |
| `FORECAST_SERVER_CATALOG_REFRESH` | `1s` | Positive interval between full index refreshes |
| `FORECAST_SERVER_OPEN_FILES` | `64` | Maximum open PMTiles files, at least 1 |
| `FORECAST_SERVER_DIRECTORY_CACHE_MB` | `16` | Decoded PMTiles root and leaf directory budget in MiB |
| `FORECAST_SERVER_TILE_CACHE_MB` | `128` | WebP, resampled and merged tile budget in MiB |

## Operations

### Continuous deployment

See the [Docker Compose and Kubernetes guide](deploy/README.md) for the always-on watcher, read-only raw mount, archive PVC, health probes and delivery workflow.

### Shared storage

Run a publisher and server as separate processes. Mount the raw directory read-only and give the publisher a separate writable archive directory. Use a filesystem that supports hard links and reliable SQLite locking. The server also opens the catalog in read/write mode. Use one publisher per archive directory.

```text
NetCDF / GRIB → watch --publish → PMTiles + catalog.sqlite
                                               ↓
Map client ← WebP + forecast metadata ← forecastctl serve
```

Allow temporary space for a full source copy and up to two intermediate MBTiles files. On Unix, set `TMPDIR` to choose the scratch volume. Archive publication also stages files on the destination filesystem. Plan retention separately as new runs accumulate.

Each server loads a sorted, in-memory index at startup. Requests use binary search over that index. A background refresh picks up external commits and keeps the previous snapshot on failure. Treat published files as immutable. The server checks file identity on access and shares open handles between readers.

Each process has its own caches. Set either cache budget to zero to disable that cache. The budgets cover estimated entry sizes. Allow additional memory for Go, native libraries, active requests and filesystem caching.

### Monitoring

Scrape `/metrics` on the HTTP port. Keep this endpoint internal when configuring an ingress. The application provides no built-in authentication or TLS termination.

| Metric | Interpretation |
|---|---|
| `forecast_http_requests_total` | Requests by route template, status code and source |
| `forecast_http_request_duration_seconds` | Handler latency histogram by route |
| `forecast_http_response_bytes_total` | Response body bytes by route |
| `forecast_catalog_archives` | Archives in the active snapshot |
| `forecast_catalog_loads_total`, `forecast_catalog_errors_total` | Successful and failed index loads |
| `forecast_open_archives` | Currently open PMTiles files |
| `forecast_cache_bytes` | Estimated memory by cache |
| `forecast_cache_hits_total`, `forecast_cache_misses_total` | Cache lookups by outcome |
| `forecast_cache_waits_total`, `forecast_cache_evictions_total` | Shared in-flight loads and evicted entries |

Use these PromQL queries to track request rates, p95 latency, cache hit ratios and catalog failures.

```promql
sum by (code, source) (rate(forecast_http_requests_total[5m]))
histogram_quantile(0.95, sum by (le, route) (rate(forecast_http_request_duration_seconds_bucket[5m])))
sum by (cache) (rate(forecast_cache_hits_total[5m])) / (sum by (cache) (rate(forecast_cache_hits_total[5m])) + sum by (cache) (rate(forecast_cache_misses_total[5m])))
increase(forecast_catalog_errors_total[5m])
```

## Development

### Tests

The small NetCDF test fixtures are checked in alongside their CDL definitions. To generate any missing fixtures, use `ncgen` as follows:

```sh
export PATH="$PWD/bin:$PATH"
for source in internal/decoder/netcdf/testdata/*.cdl; do
  target="${source%.cdl}.nc"
  [ -f "$target" ] && continue
  case "$source" in
    */classic.cdl|*/no_dimensions.cdl|*/render.cdl) ncgen -k classic -o "$target" "$source" ;;
    *) ncgen -k netCDF-4 -o "$target" "$source" ;;
  esac
done
go vet ./...
go test -race -count=1 ./...
```

Some integration tests skip when external tools or local GRIB datasets are unavailable. Install `ncgen`, `grib_copy`, `dwebp` and `go-pmtiles` to exercise those paths. Use `go test -v ./...` to see skipped tests.

### HTTP benchmarks

The benchmark expects a specific regional and global dataset covering July 1–11, 2026. The synthetic quick start does not provide that coverage. Large input files are excluded from source control. If you have the original files, prepare the benchmark catalog as follows.

```sh
forecastctl publish -i testdata/GKT_20260701_00UTC_Regional_TCC.nc -o data/cloud-poc
forecastctl publish -i testdata/GKT_20260701_00UTC_GLOBAL_TCC.grib -o data/cloud-poc
FORECAST_BENCH_DIR="$PWD/data/cloud-poc" FORECAST_BENCH_MODE=all \
  go test ./internal/server -run '^$' -bench BenchmarkHTTP -cpu 8 -benchtime 4096x -count 5 -benchmem -v
```

Use `FORECAST_BENCH_MODE=pool` for the file pool alone, `directory` for the pool and directory cache, or `all` for both caches. Regional repeats a tile across four hours. Mixed includes native, resampled and merged tiles. GlobalScan cycles through 256 tiles. Conditional repeats Mixed with matching entity tags.

The following historical measurements used warm caches, real loopback HTTP on macOS arm64, eight concurrent clients and five runs. Values are medians. The two experiments used different clients and should be compared within each table. Go allocation counts include the client and server and exclude native memory.

**Cache rollout** · 2,048 requests per run, throughput in requests per second.

| Workload | Original | File pool | + Directory cache | + Tile cache | p95 change |
|---|---:|---:|---:|---:|---:|
| Regional | 17,665 | 21,113 | 25,937 | 29,611 | 927 → 646 µs |
| Mixed | 2,975 | 3,101 | 3,132 | 27,995 | 9,163 → 664 µs |
| GlobalScan | 13,691 | 14,200 | 23,474 | 33,259 | 1,035 → 545 µs |

**In-memory catalog, ETags and metrics** · 4,096 requests per run. The baseline already included the file pool and both caches.

| Workload | Before (req/s) | After (req/s) | p95 (µs) | Go bytes/op |
|---|---:|---:|---:|---:|
| Regional | 34,137 | 58,016 | 547 → 321 | 15,377 → 12,890 |
| Mixed | 21,825 | 25,299 | 787 → 597 | 36,227 → 33,955 |
| GlobalScan | 32,154 | 53,388 | 562 → 354 | 61,002 → 58,416 |
| Conditional | 18,972 | 56,027 | 904 → 340 | 37,129 → 8,182 |

These measurements describe repeated local reads. Benchmark your own storage, network, cache miss rate and forecast coverage before sizing a deployment.

### Contributing

Start with [the entry point](cmd/forecastctl), [CLI commands](internal/cli), [publication pipeline](internal/pipeline), [decoders](internal/decoder), [tile generation](internal/tile), [catalog](internal/catalog), [resolver](internal/resolver) or [HTTP handlers](internal/server). For a new data provider, include a small reproducible fixture, its time and unit conventions, and tests for missing values and geographic coverage. Keep raw datasets and generated archives out of commits.
