# syntax=docker/dockerfile:1
FROM golang:1.27.5-trixie AS build
RUN apt-get update && apt-get install -y --no-install-recommends \
    pkg-config libnetcdf-dev libeccodes-dev libwebp-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
ENV CGO_ENABLED=1 GOBIN=/out
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go install github.com/protomaps/go-pmtiles@v1.31.2
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal/ internal/
COPY cmd/ cmd/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/forecastctl ./cmd/forecastctl

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates libnetcdf22 libeccodes0 libeccodes-data libwebp7 \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -o 10001 -g 10001 /archives /raw /app
COPY --from=build /out/ /usr/local/bin/
WORKDIR /app
ENV HOME=/tmp TMPDIR=/tmp FORECAST_APP_ENV=production \
    FORECAST_STORAGE_RAW_DIR=/raw FORECAST_STORAGE_OUTPUT_DIR=/archives \
    FORECAST_SERVER_ADDRESS=0.0.0.0:8080
USER 10001:10001
RUN forecastctl config validate && go-pmtiles --help >/dev/null
EXPOSE 8080
ENTRYPOINT ["forecastctl"]
CMD ["serve"]
