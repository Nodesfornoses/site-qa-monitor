# site-qa-monitor

Go service that checks live websites for uptime, **affiliate-link hygiene**
(`rel="sponsored nofollow"`), UTM/tracking parameters and **`/app-ads.txt`**.

Built and run against my own production sites:
`aitoolsforgigs.com`, `teamstackguide.com`, `peptiderank.app`, `pendleghostcapital.com`.

## What it checks

For every site it returns:

| Field | Meaning |
|---|---|
| `ok` / `status_code` / `latency_ms` | uptime + response time |
| `outbound_links` | external `<a href>` links on the homepage |
| `affiliate_links` | outbound links carrying `utm_*`, `ref=`, `via=`, `aff=`, `affiliate=` or `promo=` |
| `missing_rel` | affiliate links whose `<a>` lacks `rel="nofollow"` or `rel="sponsored"` |
| `utm_links` | links with tracking parameters |
| `app_ads_txt` | `present` / `missing` / `empty` / `error` for `/app-ads.txt` |

## Layout

```
main.go                     CLI entry point (-sites, -sites-file, -json, -serve)
server.go                   HTTP + gRPC server mode
internal/checker/           CheckSite + worker-pool CheckSites (context-aware)
internal/api/               gRPC service (Gin) and HTTP API (Gin)
sites.txt                   production site list
```

## Architecture

- **Fetcher**: `net/http` with per-site timeout and a 4 MB body limit.
- **Worker pool**: `CheckSites` fans out over a bounded number of goroutines and
  respects `context.Context` cancellation.
- **gRPC**: `siteqamonitor.v1.SiteQAService` with `Check` + `CheckBatch`
  unary methods (hand-written `grpc.ServiceDesc` + JSON codec, no protoc).
- **HTTP (Gin)**: `GET /healthz`, `GET /api/reports`, `POST /api/check`,
  `POST /api/check-batch`.

## Run

```bash
go test ./...
go run . -sites-file sites.txt            # one-shot JSON report, exit 1 if any site is not ok
go run . -serve                           # HTTP :8080 + gRPC :50051
```

Server mode examples:

```bash
curl -s localhost:8080/healthz
curl -s -X POST localhost:8080/api/check -H 'content-type: application/json' \
  -d '{"url":"https://peptiderank.app"}'
```

## Sample production output (2026-12-28)

```json
{
  "url": "https://aitoolsforgigs.com",
  "ok": true,
  "status_code": 200,
  "latency_ms": 145,
  "outbound_links": 10,
  "affiliate_links": 3,
  "missing_rel": 2,
  "utm_links": 3,
  "app_ads_txt": "missing"
}
```

## CI / scheduled runs

- `.github/workflows/ci.yml` — `go vet`, `go test ./...`, `go build`, Docker build.
- `.github/workflows/monitor.yml` — runs the monitor every 6 hours (`0 */6 * * *`) against
  `sites.txt` and uploads the JSON report as an artifact.

## Docker

```bash
docker build -t site-qa-monitor .
docker run --rm site-qa-monitor -sites-file sites.txt
```

## Tech

Go 1.26, Gin, gRPC-go, `net/http`, `context`, goroutine worker pool.
