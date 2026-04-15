# Food Order API

A production-ready REST API for the Oolio food ordering challenge, built in Go. Handles product listing, order placement with coupon/discount validation, backed by PostgreSQL and Redis.

---

## Table of Contents


- [Project Structure](#project-structure)
- [Architecture](#architecture)
- [API Reference](#api-reference)
- [Local Setup with Docker](#local-setup-with-docker)
  - [Downloading the coupon data files](#downloading-the-coupon-data-files)
- [Database Migrations](#database-migrations)
- [Running Without Docker](#running-without-docker)

---

## Project Structure

```
.
├── cmd/
│   ├── server/          # Main API server entrypoint
│   ├── migrate/         # Standalone DB migration runner
│   └── coupon-loader/   # One-shot Redis coupon loader
├── internal/
│   ├── domain/          # Core types: Product, Order, Coupon, errors
│   ├── usecase/         # Business logic (product listing, order placement)
│   ├── repository/
│   │   └── postgres/    # PostgreSQL implementations
│   ├── infrastructure/
│   │   ├── config/      # YAML + env config loader
│   │   ├── database/    # Postgres connection pool & migrate runner
│   │   ├── redis/       # Redis client setup
│   │   └── coupon/      # Coupon file loader & validator
│   └── delivery/
│       └── http/        # Chi router, handlers, middleware
│           └── middleware/  # Auth (API key), panic recovery
├── migrations/          # SQL migration files (up/down)
├── data/                # Coupon gz files (couponbase1-3.gz)
├── scripts/             # Utility scripts
│   └── download_data.py # Downloads coupon data files
├── Dockerfile                # Multi-stage build → distroless runtime image (server + migrate)
├── Dockerfile.coupon-loader  # Dedicated image for the coupon-loader batch job
├── docker-compose.yml        # Full local stack
├── config.yaml          # Default server/db/redis/coupon config
└── .env.example         # Environment secrets template
```

---

## Architecture

The project follows a layered / clean architecture pattern:

```
HTTP Handler  →  Usecase  →  Repository  →  PostgreSQL
                    ↓
              Coupon Validator  →  in-memory map (loaded from Redis at startup)
                                        ↑  pub/sub reload
                                      Redis  ←  coupon-loader (batch job)
```

- **Domain** — plain Go structs and error types; zero dependencies.
- **Usecase** — orchestrates business rules (discount logic, order totals).
- **Repository** — SQL queries isolated behind interfaces; swappable.
- **Delivery** — HTTP layer only knows about usecases, never touches SQL.
- **Infrastructure** — wires together real implementations (postgres, redis, config).

Migrations and coupon loading are **separate binaries built into separate images** so the API server never runs schema changes or coupon loads on startup — safe for rolling deploys.

### Coupon loading pipeline

The `coupon-loader` binary is a one-shot batch job that:

1. Streams each `.gz` source file, validates codes (length check), and writes each unique code **once per file** into one of 128 hash-partitioned temp files.
2. Processes all 128 partitions in parallel, counting how many source files each code appeared in.
3. Writes codes that appear in ≥ `min_files` sources into a Redis `HSET` under a staging key, then atomically renames it to the live key.
4. Publishes a `{redis_key}:reload` signal so all running API instances hot-reload their in-memory cache without a restart.

All subsequent coupon validations are O(1) in-process map lookups — zero Redis round-trips on the hot path.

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
REDIS_PASSWORD=                # Leave empty for local dev (no Redis auth)
API_KEYS=local-dev-key         # Comma-separated API keys for /order
```

### 3. Start the full stack

```bash
docker compose up --build
```

This will:
1. Start **PostgreSQL** and **Redis**
2. Run **DB migrations** (one-shot, exits on success)
3. Load **coupon data** into Redis (one-shot, exits on success)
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

# Re-load coupons into Redis (builds from Dockerfile.coupon-loader)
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

Requires Go 1.25+, Python 3.8+, a running PostgreSQL instance, and Redis.
Download the coupon data files first if you have not done so already (see [Downloading the coupon data files](#downloading-the-coupon-data-files)).

```bash
# 1. Set environment variables
export DB_HOST=localhost DB_PORT=5432 DB_NAME=foodorder \
       DB_USER=postgres DB_PASSWORD=secret \
       REDIS_ADDR=localhost:6379 API_KEYS=dev-key

# 2. Run migrations
go run ./cmd/migrate -config config.yaml -migrations ./migrations

# 3. Load coupons into Redis
go run ./cmd/coupon-loader -config config.yaml

# 4. Start the server
go run ./cmd/server -config config.yaml
```
