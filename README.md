# Canada Callsigns API

A small Go service that downloads the Innovation, Science and Economic
Development Canada amateur radio callsign file daily and serves it from memory.
A successful refresh atomically replaces the previous data; a failed refresh
leaves the last valid snapshot available.

> **Data Source & Attribution:**
> Contains information licensed under the [Open Government Licence – Canada](https://open.canada.ca/en/open-government-licence-canada), provided by [Innovation, Science and Economic Development Canada (ISED)](https://ised-isde.canada.ca/site/spectrum-management-telecommunications/en/radiocommunications/amateur-radio-service/amateur-radio-operator-certificate-services).

The downloader uses `curl` when available because the ISED host rejects Go's
current default TLS client fingerprint. It falls back to the standard Go HTTP
client when `curl` is not installed.

## Run

```bash
go run ./cmd/canada-callsigns
```

The service downloads the upstream archive before opening its HTTP port. The
initial download must succeed.

Or build a container:

```bash
docker build -t canada-callsigns .
docker run --rm -p 8080:8080 canada-callsigns
```

For a quick local setup, Docker Compose builds and starts the service with a
health check:

```bash
docker compose up --build
```

The default host port is `8080`; override it when needed with
`HOST_PORT=3000 docker compose up --build`. Stop the service with
`docker compose down`.

GitHub Actions builds images for `linux/amd64` and `linux/arm64`, runs the test
suite on pull requests, and publishes images to
`ghcr.io/muskeg/canada-callsigns` from `main` and version tags. Published images
also receive an immutable commit SHA tag. The package owner must allow Actions to
publish packages and the repository's package visibility must be appropriate
for the Kubernetes cluster. Private images require an `imagePullSecret`.

Kubernetes manifests are in [`deploy/kubernetes`](deploy/kubernetes). Apply them
with:

```bash
kubectl apply -k deploy/kubernetes
```

The Kustomization targets the `canada-callsigns` namespace and creates a
Deployment and Service. The service does not listen until its initial dataset
load succeeds, so the startup probe allows up to three and a half minutes for
the ISED download. The image runs as UID/GID `10001`.

As in the Squawk deployment, the GitHub Actions workflow publishes images from
`main` with immutable `sha-<commit>` tags, then pins the Kubernetes Deployment
to the published image so a GitOps deployment notices the change. The namespace,
ingress, Argo CD registration, and any image pull secret remain the
responsibility of the cluster configuration.

## API

The public OpenAPI 3.1 specification is available at
`http://localhost:8080/openapi.json`. A human-readable landing page is available
at `http://localhost:8080/docs`; it links to the machine-readable specification
for import into Swagger UI, Postman, Bruno, and other OpenAPI clients. The
specification endpoint permits cross-origin reads.

### Lookup one callsign

```bash
curl http://localhost:8080/api/v1/callsigns/VA1AA
```

The callsign lookup is case-insensitive and returns `404` when it is absent.
Each record includes the original `qual_a` through `qual_e` markers and a
normalized `qualifications` array for clients:

```json
"qualifications": [
  { "code": "A", "name": "Basic Qualification" },
  { "code": "C", "name": "12 WPM Qualification" },
  { "code": "D", "name": "Advanced Qualification" }
]
```

The qualification codes are `A` (Basic Qualification), `B` (5 WPM
Qualification), `C` (12 WPM Qualification), `D` (Advanced Qualification), and
`E` (Basic with Honours).

### Search and paginate

```bash
curl 'http://localhost:8080/api/v1/callsigns?province=NS&city=Halifax&limit=20&offset=0'
```

Supported query parameters:

| Parameter | Behavior |
| --- | --- |
| `q` | Case-insensitive substring search across person, callsign, address, postal code, and club fields |
| `callsign` | Callsign substring |
| `name` | Given-name or surname substring |
| `city` | City substring |
| `province` | Exact personal province code |
| `postal_code` | Personal postal-code prefix |
| `club` | Club-name substring |
| `qualification` | Exact qualification code: `A`, `B`, `C`, `D`, or `E` |
| `limit` | Page size, default 50, maximum 500 |
| `offset` | Zero-based result offset, maximum 1,000,000 |

Search responses contain `records`, `total`, `limit`, and `offset`.

### Service metadata and health

```bash
curl http://localhost:8080/api/v1/metadata
curl http://localhost:8080/healthz
```

Metadata includes record and province counts, source URL, `data_updated_at`
(when the upstream dataset was last updated), successful load time, last refresh
time, and the last refresh error, if any. The upstream timestamp is read from
the source's `Last-Modified` header and falls back to the timestamp embedded in
the archive. The health endpoint includes the same data update timestamp and
returns `503` only while no valid data is loaded.

## Configuration

| Environment variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listener port |
| `CALLSIGNS_SOURCE_URL` | ISED archive URL | Archive URL |
| `CALLSIGNS_REFRESH_INTERVAL` | `24h` | Time between refresh attempts |
| `CALLSIGNS_DOWNLOAD_TIMEOUT` | `2m` | Timeout for the archive HTTP request |
| `CALLSIGNS_INITIAL_TIMEOUT` | `3m` | Timeout for the startup load |
| `CALLSIGNS_REFRESH_ATTEMPTS` | `3` | Download attempts for startup and each scheduled refresh |
| `CALLSIGNS_RETRY_DELAY` | `5s` | Delay between failed download attempts |
| `CALLSIGNS_CURL_PATH` | Auto-detected | Optional explicit path to the `curl` executable |

Durations use Go syntax, for example `30m` or `24h`. Data is intentionally kept
in RAM: the source text is roughly 7 MB, and this avoids a persistence
dependency.

## Test

```bash
go test ./...
```
