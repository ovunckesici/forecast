# Continuous publishing

Run one long-lived `forecastctl watch --publish` process and one `forecastctl serve` process. The upstream producer owns the input directory. It can deliver NetCDF and GRIB files at any time. Forecast reads the input mount, creates a private snapshot and publishes a verified PMTiles archive for each valid time. The API refreshes its SQLite index once per second. No restart or per-file CLI invocation is required.

## Docker Compose

From the repository root, create the input directory before starting Compose.

```sh
mkdir -p data/incoming
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -f http://127.0.0.1:8080/readyz
docker compose logs -f watch
```

In another terminal, use the two-hour NetCDF sample from the [quick start](../README.md#publish-a-two-hour-demo) or substitute a supported source.

```sh
cp data/demo/raw/cloud.nc data/incoming/cloud.part
mv data/incoming/cloud.part data/incoming/cloud.nc
curl -fsS http://127.0.0.1:8080/v1/timeline
```

The timeline may still be empty during stability checks. Compose scans every five seconds and requires three stable observations. Allow about 10–15 seconds plus processing time for the first publication. Poll /v1/timeline from the client to discover new valid times.

Set `FORECAST_RAW_HOST_DIR` to an existing host directory and `FORECAST_HTTP_PORT` to change the published port. These two settings are Compose substitutions. Only environment variables explicitly passed to the containers affect the CLI. The project's local `.env` is excluded from the image.

`docker compose down` stops both services and preserves the named volumes. The `archives` volume stores the catalog and published data. The `scratch` volume holds the publisher's temporary files. Avoid removing the archive volume unless you intend to rebuild the catalog.

## Kubernetes

[forecast.yaml](kubernetes/forecast.yaml) defines a ConfigMap, a 50 GiB archive PVC, a Deployment and a ClusterIP Service. One Pod runs the watcher and API in separate containers. They share the archive volume on the same node. A Recreate rollout stops the old Pod before starting its replacement. Expect a brief interruption and keep the replica count at one.

Before applying the manifest:

1. Select the intended cluster and an existing namespace. The raw PVC must already exist in that namespace. Change `claimName: forecast-raw` to the producer's claim name. The manifest never creates the input claim.
2. Ensure that the PVC access mode and storage driver allow simultaneous reads by this Pod and writes by the producer. Only the watcher mounts this claim, read-only. UID/GID 10001 must be able to read the input and write the archive volume. Check the CSI driver's group ownership behavior before sharing an existing volume.
3. Use a default StorageClass or set `storageClassName` on the archive claim. The filesystem must support hard links and SQLite locking. Size the claim for your retention window. No automatic pruning is enabled.
4. Set image registry credentials and resource limits for the target cluster. The watcher has a disk-backed 10 GiB scratch volume for the full source copy and up to two intermediate MBTiles files. Increase it for larger deliveries.

Build and push an image using a registry and tag under your control. The following commands render both container image references locally before applying the manifest.

```sh
export IMAGE=registry.example.org/weather/forecast:1.0.0
export NS=weather
docker build -t "$IMAGE" .
docker push "$IMAGE"
kubectl -n "$NS" get pvc forecast-raw
sed "s|image: forecast:local|image: $IMAGE|g" deploy/kubernetes/forecast.yaml \
  | kubectl -n "$NS" apply -f -
kubectl -n "$NS" rollout status deployment/forecast
kubectl -n "$NS" logs -f deployment/forecast -c watch
```

In another terminal, set the same namespace and forward the Service.

```sh
kubectl -n weather port-forward service/forecast 8080:8080
```

Both containers have startup, liveness and readiness probes. Startup uses the liveness path and allows up to two minutes for the listener to start.

| Container | GET /livez | GET /readyz |
|---|---|---|
| API (8080) | HTTP server responds | SQLite archive table is readable, even when empty |
| Watcher (8081, Pod only) | Progress within the last 15 minutes | Live, last directory scan succeeded, and the publishing catalog is readable |

The watcher reports progress on scans, source copy chunks, tile writes and completed frames. Idle directories are healthy. A failed scan makes the watcher unready while retries continue. Individual invalid inputs are logged and do not trigger restart loops. Set `--health-timeout` above the longest expected uninterrupted operation, including external conversion or verification. The watcher health listener is disabled by default outside Kubernetes.

Both containers must be ready for the Pod to receive Service traffic. A watcher readiness failure can temporarily remove the single API endpoint even if historical tiles are still available.


- `GET /metrics` exposes HTTP and catalog metrics. Monitor watcher logs separately for validation and publication failures.
- ConfigMap values are read at process start. After an update, restart the Deployment to load changed environment variables.

The server is internal by default. Configure ingress and TLS separately. Keep probes and metrics internal.

## CBS OpenShift GitOps

The CBS manifests live in `gkty-gitops/cbs/forecast`. The deployment runs one Pod with separate `watch` and `serve` containers; `Recreate` avoids concurrent writers to the SQLite catalog. The existing `cloud-coverage-pvc` is mounted read-only at `/raw`, and `FORECAST_STORAGE_RAW_DIR` points to `/raw/cloud-coverage`. Ensure that producer files are present under the `cloud-coverage/` directory at the root of that claim and that the OpenShift-assigned UID can read them.

`forecast-data-pvc` is a separate `ReadWriteOnce` claim mounted at `/data` in both containers. PMTiles and the SQLite catalog live under `/data/archives`; staging and scratch directories use the watcher’s temporary `emptyDir`. The data PVC must use a filesystem that supports SQLite locking and hard links. Configure an appropriate default StorageClass if the cluster has none, and confirm the storage driver and namespace security policy let the assigned UID write to the data claim and temporary volumes. No fixed UID or GID is set on the Pod so the namespace’s OpenShift security policy can assign its runtime identity.

GitLab runs the Dockerfile’s `test` stage on merge requests, `main`, and tags. A tag pipeline publishes `nexus-docker-gkty-env.apps.gkty.sdt.local/sdt-gkty/forecast-server` with both the tag and `latest`. Configure `NEXUS_USER` and `NEXUS_PASS` as protected GitLab CI/CD variables; the pipeline intentionally does not store registry credentials in the repository. For a release, update the GitOps Deployment image to the published tag, then allow Argo CD/OpenShift GitOps to apply the manifests. Verify the watcher logs and the `GET /v1/timeline` and tile endpoints through the CBS Route.

## Delivery and recovery

Write incoming files with an unrecognized temporary suffix and rename them on the same filesystem when complete. Avoid overwriting a published source in place. The stability tracker checks size and modification time. It cannot distinguish a complete file from a long pause during upload.

Files are processed sequentially. Large inputs delay subsequent scans. Each successful frame becomes visible independently, including while a longer run is still processing. After a restart the watcher rediscovers inputs and verifies existing archives. Removing an input does not remove published history. Use a separate retention policy for raw files, archives and scratch space.
