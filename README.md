# Food Order API

A production-ready REST API for the Oolio food ordering challenge, built in Go. Handles product listing and order placement with coupon/discount validation, backed by PostgreSQL and an in-process file-based coupon store.

---

## Table of Contents

- [Project Structure](#project-structure)
- [Architecture](#architecture)
- [API Reference](#api-reference)
- [Local Setup with Docker](#local-setup-with-docker)
  - [Downloading the coupon data files](#downloading-the-coupon-data-files)
- [Database Migrations](#database-migrations)
- [Running Without Docker](#running-without-docker)
- [Design & Trade-offs](#design--trade-offs)

---

## Project Structure

```
.
├── cmd/
│   ├── server/          # Main API server entrypoint
│   ├── migrate/         # Standalone DB migration runner
│   └── coupon-loader/   # One-shot batch coupon loader
├── internal/
│   ├── domain/          # Core types: Product, Order, Coupon, errors
│   ├── usecase/         # Business logic (product listing, order placement)
│   ├── repository/
│   │   └── postgres/    # PostgreSQL implementations
│   ├── infrastructure/
│   │   ├── config/      # YAML + env config loader
│   │   ├── database/    # Postgres connection pool & migrate runner
│   │   └── coupon/      # Coupon file loader & in-process validator
│   ├── store/           # Binary coupon store (coupons.db reader, binary search)
│   ├── token/           # Coupon code → uint64 encoder (base-37)
│   └── delivery/
│       └── http/        # Chi router, handlers, middleware
│           └── middleware/  # Auth (API key), panic recovery
├── migrations/          # SQL migration files (up/down)
├── data/                # Coupon gz files (couponbase1-3.gz) + coupons.db
├── scripts/             # Utility scripts
│   └── download_data.py # Downloads coupon data files
├── Dockerfile                # Multi-stage build → distroless runtime image (server + migrate)
├── Dockerfile.coupon-loader  # Dedicated image for the coupon-loader batch job
├── docker-compose.yml        # Full local stack
├── config.yaml          # Default server/db/coupon config
└── .env.example         # Environment secrets template
```

---

## Architecture

The project follows a layered / clean architecture pattern:

```
HTTP Handler  →  Usecase  →  Repository  →  PostgreSQL
                    ↓
              Coupon Validator
                    ↓
              In-process Store  ←  coupons.db (mmap-style binary file)
                                        ↑
                              coupon-loader (one-shot batch job)
```

- **Domain** — plain Go structs and error types; zero dependencies.
- **Usecase** — orchestrates business rules (discount logic, order totals).
- **Repository** — SQL queries isolated behind interfaces; swappable.
- **Delivery** — HTTP layer only knows about usecases, never touches SQL.
- **Infrastructure** — wires together real implementations (postgres, config).
- **Store / Token** — self-contained packages; no external dependencies.

Migrations and coupon loading are **separate binaries built into separate images** so the API server never runs schema changes or coupon loads on startup — safe for rolling deploys.

### Coupon loading pipeline

The `coupon-loader` binary is a one-shot batch job that runs three phases:

1. **Fan-out** — streams each `.gz` source file concurrently, encodes each 8–10 char code to a `uint64` via base-37, and writes tokens to 256 hash-partitioned binary temp files.
2. **Intersect** — per partition: sort + dedup each file's set, then N-way merge to find tokens present in ≥ `min_files` source files.
3. **Build** — global sort + dedup, write a binary `coupons.db` (KART magic header + sorted `uint64` array), atomically renamed into place.

### Coupon validation (hot path)

On startup the API loads `coupons.db` into a `store.Store` (sorted `[]uint64` in memory). Validation is a single `sort.Search` binary search — **O(log n), zero allocations, zero network hops**.

A background goroutine polls the file's `mtime` every 30 seconds. When a new `coupons.db` is detected, a fresh `Store` is loaded and swapped in via `sync/atomic.Pointer` — **zero downtime, no read locks on the hot path**.

---

## API Reference

Base URL (local): `http://localhost:8080`

### Authentication

Order endpoints require an API key passed as a header:

```
X-Api-Key: <your-api-key>
```

API keys are set via the `API_KEYS` environment variable (comma-separated).

### Endpoints

| Method | Path                  | Auth | Description              |
|--------|-----------------------|------|--------------------------|
| GET    | `/health`             | No   | Health check             |
| GET    | `/product`            | No   | List all products        |
| GET    | `/product/{productId}`| No   | Get a single product     |
| POST   | `/order`              | Yes  | Place an order           |

#### POST /order — Request Body

```json
{
  "items": [
    { "productId": "p01", "quantity": 2 }
  ],
  "couponCode": "HAPPYHRS"
}
```

#### POST /order — Response

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "items": [
    { "productId": "p01", "quantity": 2 }
  ],
  "products": [ ... ],
  "couponCode": "HAPPYHRS",
  "subtotal": 100.00,
  "discount": 10.00,
  "total": 90.00,
  "createdAt": "2024-01-15T10:30:00Z"
}
```

Full spec: [openapi.yaml](./openapi.yaml)

---

## Local Setup with Docker

### Prerequisites

- [Docker](https://docs.docker.com/get-docker/) and Docker Compose v2
- [Python 3.8+](https://www.python.org/downloads/) — required to run the data-download script (no third-party packages needed; uses only the standard library)
- Coupon data files present in `data/` — download them with the script described below

### Downloading the coupon data files

The three coupon `.gz` source files are **not** committed to the repository (they are large).
Download them once before starting the application:

```bash
# From the repository root
python3 scripts/download_data.py
```

The script downloads `couponbase1.gz`, `couponbase2.gz`, and `couponbase3.gz` into `data/`.
It skips any file that is already present, so it is safe to re-run.

### 1. Clone and navigate

```bash
git clone <repo-url>
cd oolio-kart-challenge
```

### 2. Create your `.env` file

```bash
cp .env.example .env
```

Edit `.env` and set your values:

```env
DB_PASSWORD=supersecret        # PostgreSQL password
API_KEYS=local-dev-key         # Comma-separated API keys for /order
```

### 3. Start the full stack

```bash
docker compose up --build
```

This will:
1. Start **PostgreSQL**
2. Run **DB migrations** (one-shot, exits on success)
3. Run **coupon-loader** — processes `.gz` files and writes `data/coupons.db` (one-shot, exits on success)
4. Start the **API server** on port `8080`

> The `api` service waits for migrations and coupon loading to complete before starting.

### 4. Verify it's running

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

### Useful Docker commands

```bash
# Start in background
docker compose up --build -d

# View logs
docker compose logs -f api

# View logs for all services
docker compose logs -f

# Stop all services
docker compose down

# Stop and remove volumes (wipes DB data)
docker compose down -v

# Rebuild a single service
docker compose build api
docker compose up -d api

# Re-run migrations manually
docker compose run --rm migrate

# Re-build coupons.db from source files
docker compose run --rm coupon-loader
```

---

## Database Migrations

Migrations live in [`migrations/`](./migrations/) and follow the `golang-migrate` naming convention:

```
000001_init.up.sql       — creates products, orders, order_items tables
000001_init.down.sql     — drops those tables
000002_seed_products.up.sql   — seeds initial product data
000002_seed_products.down.sql — removes seeded products
```

Run migrations manually (outside Docker):

```bash
go run ./cmd/migrate -config config.yaml -migrations ./migrations
```

Migrations are idempotent — safe to run multiple times.

---

## Running Without Docker

Requires Go 1.25+, Python 3.8+, and a running PostgreSQL instance.
Download the coupon data files first if you have not done so already (see [Downloading the coupon data files](#downloading-the-coupon-data-files)).

```bash
# 1. Set environment variables
export DB_HOST=localhost DB_PORT=5432 DB_NAME=foodorder \
       DB_USER=postgres DB_PASSWORD=secret \
       API_KEYS=dev-key

# 2. Run migrations
go run ./cmd/migrate -config config.yaml -migrations ./migrations

# 3. Build coupons.db from source files
go run ./cmd/coupon-loader -config config.yaml

# 4. Start the server
go run ./cmd/server -config config.yaml
```

---

## Design & Trade-offs

### Current approach

Coupons are validated entirely in-process:

1. The `coupon-loader` batch job intersects up to N gzip source files and produces a compact binary `coupons.db` — a sorted array of `uint64` tokens (8 bytes each), written atomically via `os.Rename`.
2. At startup the API reads `coupons.db` into a `store.Store` (a sorted `[]uint64` slice held in memory).
3. Every `Validate(code)` call encodes the code to a `uint64` and does a single binary search — **~300–400 ns, zero allocations, no I/O**.
4. A background goroutine hot-swaps the store every 30 s when `coupons.db` changes, using `sync/atomic.Pointer` — **no read locks, no downtime**.

### Why Redis was removed

The original design stored coupons in Redis (HSET per code) and invalidated in-memory caches via pub/sub. This was replaced for several reasons:

- **Operational simplicity** — Redis is an additional service to provision, monitor, back up, and secure. For data that changes at most once per batch run (hours apart), it adds complexity with no benefit.
- **Latency** — Even a local Redis round-trip is ~50–200 µs. The file-based binary search is 3–4× faster and uses no network at all.
- **Reliability** — If Redis is unavailable, every coupon validation would fail or degrade. With the in-memory store, already-loaded data survives Redis outages entirely.
- **Data volume** — Coupon codes are fixed-length alphanumeric strings. There is no value in a key-value store; a sorted integer array is strictly more compact and faster to search.

### Trade-offs in a distributed system

The file-based design works perfectly for a single node or for stateless replicas that all share a volume. In a horizontally scaled deployment, consider:

| Concern | Current behaviour | Mitigation |
|---|---|---|
| Shared store | All replicas must see the same `coupons.db` | Mount a shared volume (EFS/NFS) or store the file in object storage (S3/GCS) and download on startup |
| Reload lag | Up to 30 s between file change and all replicas picking it up | Reduce poll interval, or push reload signals via a lightweight pub/sub (SNS, GCP Pub/Sub) |
| Memory pressure | Entire coupon set lives in each replica's heap | Acceptable for tens of millions of entries (~80 MB for 10 M codes); re-evaluate if the set grows to billions |

### Potential improvements

- **Bloom filter pre-check** — a Bloom filter in front of the binary search can reject definitely-invalid codes in one memory op, reducing average lookup cost significantly for high-miss workloads.
- **Per-coupon metadata** — extend the binary format to include expiry timestamps or per-code discount values, enabling richer promotions without schema changes.
- **Object storage distribution** — store `coupons.db` in S3/GCS; each pod downloads it at startup and watches for a new generation tag, eliminating the need for a shared volume.
- **Metrics** — add Prometheus counters for validation hits/misses and reload latency to make the coupon pipeline observable in production.
- **Loader scheduling** — replace the manual one-shot container with a Kubernetes `CronJob` that re-runs whenever source files are updated.
