# Tunisian Municipality API — Go Edition

A high-performance Go API for accessing Tunisian municipality data with powerful filtering, caching, and geolocation capabilities. Built for developers who need reliable, fast access to Tunisian administrative data.

> **🙏 Credits**: This project is a Go reimplementation of the original [tn-municipality-api](https://github.com/mn-youssef/tn-municipality-api) by [@mn-youssef](https://github.com/mn-youssef), built with Next.js. Huge thanks to the original author for the dataset, API design, and inspiration. This Go version mirrors the original API's behavior and adds a few new routes.

## 🌟 Features

- **📊 Rich Data**: Complete municipality data with 24 governorates and 264+ delegations
- **🔍 Powerful Filtering**: Filter by governorate name, delegation, postal code, and sort results
- **📍 Geolocation**: Find localities within a radius of any coordinates (Haversine distance)
- **⚡ Smart Caching**: In-memory data cache (reloads on file change) + TTL response cache
- **🚀 Fast & Reliable**: Lightning-fast responses with a single static binary
- **🐳 Docker Ready**: One-command deployment with Docker Compose
- **🎯 Zero Dependencies**: Pure Go standard library — no external packages
- **📖 Comprehensive Docs**: Detailed API documentation with practical examples

## 🏗️ Built With

- **Go 1.22** - Standard library only, no external dependencies
- **`net/http`** - Built-in HTTP server with Go 1.22 route patterns
- **`encoding/json`** - JSON marshalling/unmarshalling
- **Docker & Docker Compose** - Containerized deployment

## 📂 Project Structure

```
tn-municipality-api/
├── main.go                  # Server init + route declarations
├── routes.go                # All 4 route handlers
├── cache.go                 # Data cache + response cache
├── helpers.go               # Search/filter/sort/geo/query/response helpers
├── models.go                # Shared types (Municipality, Delegation)
├── tn_municipalities.json   # The dataset (mounted at runtime)
├── Dockerfile
└── docker-compose.yml
```

## 🚀 Quick Start

### 1. Clone the repository

```bash
git clone https://github.com/your-username/tn-municipality-api-go.git
cd tn-municipality-api-go
```

### 2. Run locally with Go

```bash
# Make sure tn_municipalities.json is in the project root
go run .
```

The server starts on `http://localhost:8080` by default.

### 3. Or run with Docker Compose

See the [🐳 Running with Docker](#-running-with-docker) section below.

### 4. Open your browser

```
http://localhost:8080/api/municipalities
```

## 🐳 Running with Docker

### Prerequisites

- Docker Engine 20+
- Docker Compose v2 (`docker compose` command)

### Start the API

```bash
docker compose up --build
```

The API will be available at `http://localhost:8080`.

### Run in the background

```bash
docker compose up --build -d
docker compose logs -f api
```

### Stop

```bash
docker compose down
```

### Configuration

The `docker-compose.yml` mounts `tn_municipalities.json` read-only at `/data/tn_municipalities.json`. Because the server reads the file on every request (via the data cache), **edits on the host are picked up on the next request** — no rebuild needed.

| Environment Variable          | Default                    | Description                                   |
| ----------------------------- | -------------------------- | --------------------------------------------- |
| `PORT`                        | `8080`                     | HTTP server port                              |
| `MUNICIPALITIES_DATA_FILE`    | `tn_municipalities.json`   | Path to the JSON dataset (inside container)   |
| `RESPONSE_CACHE_TTL_SECONDS`  | `60`                       | Response cache TTL in seconds (0 disables)    |
| `RESPONSE_CACHE_MAX_ENTRIES`  | `256`                      | Maximum response cache entries                |

Override at runtime:

```bash
RESPONSE_CACHE_TTL_SECONDS=300 docker compose up
```

### Dockerfile

Multi-stage build — compiles a static binary, copies it into a minimal Alpine image:

```dockerfile
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server .

FROM alpine:3.20
RUN adduser -D -H -u 10001 app
USER app
WORKDIR /app
COPY --from=build /out/server /app/server
ENV PORT=8080
ENV MUNICIPALITIES_DATA_FILE=/data/tn_municipalities.json
EXPOSE 8080
ENTRYPOINT ["/app/server"]
```

## 📚 API Usage

### Base URL

```
http://localhost:8080
```

> 💡 **Note**: This API does **not** send CORS headers (matching the reference API). Call it from server-side code — an API route, server action, or backend — not directly from browser code on another domain.

---

### 🔎 `GET /api/municipalities`

Returns governorates with their localities. All query parameters are optional and can be combined.

#### Query Parameters

| Parameter    | Type   | Description                                                                 | Example             |
| ------------ | ------ | --------------------------------------------------------------------------- | ------------------- |
| `search`     | string | Searches governorates first, then delegations if nothing matches (EN or AR) | `?search=ariana`    |
| `name`       | string | Governorate name (falls back to delegation search)                          | `?name=ariana`      |
| `delegation` | string | Delegation name (falls back to governorate search)                          | `?delegation=ville` |
| `postalCode` | string | Exact 4-digit postal code                                                   | `?postalCode=2058`  |
| `sort`       | string | Sort by `name` or `nameAr`                                                  | `?sort=name`        |
| `order`      | string | Sort order: `asc` (default) or `desc`                                       | `?order=desc`       |

#### Example Requests

```bash
# Get all municipalities
curl http://localhost:8080/api/municipalities

# Search by governorate (falls back to delegations)
curl 'http://localhost:8080/api/municipalities?search=ariana'

# Search by delegation
curl 'http://localhost:8080/api/municipalities?delegation=ville'

# Filter by postal code
curl 'http://localhost:8080/api/municipalities?postalCode=2058'

# Combine multiple filters + sort
curl 'http://localhost:8080/api/municipalities?search=ariana&postalCode=2080&sort=name&order=desc'
```

---

### 📍 `GET /api/municipalities/near`

Returns only the localities within a given radius (in km) of a coordinate, grouped by governorate. Uses the Haversine formula with an Earth radius of 6371 km.

#### Query Parameters

| Parameter | Type   | Required | Description                    | Example   |
| --------- | ------ | -------- | ------------------------------ | --------- |
| `lat`     | number | ✅        | User latitude                  | `36.8660` |
| `lng`     | number | ✅        | User longitude                 | `10.1939` |
| `radius`  | number | ✅        | Radius in kilometers           | `3`       |

> If any of `lat`, `lng`, or `radius` is missing or zero, the **full dataset** is returned (same behavior as the reference API).

#### Example Requests

```bash
# Localities within 3 km of Ariana city centre
curl 'http://localhost:8080/api/municipalities/near?lat=36.866011&lng=10.193923&radius=3'

# Within 10 km of Tunis
curl 'http://localhost:8080/api/municipalities/near?lat=36.8065&lng=10.1815&radius=10'
```

---

### 📝 `GET /api/municipalities/names`

Returns every governorate as a lightweight `{ "Name", "NameAr" }` object — useful for building dropdowns, autocomplete lists, and navigation menus without loading the full dataset.

#### Example Request

```bash
curl http://localhost:8080/api/municipalities/names
```

#### Response

```json
[
  { "Name": "ARIANA", "NameAr": "أريانة" },
  { "Name": "BEJA",   "NameAr": "باجة" }
]
```

---

### 🗂️ `GET /api/municipalities/{name}/delegations`

Returns the **unique** `Value` strings of all delegations belonging to a municipality. The `{name}` segment is matched (case-insensitive) against `Name`, `NameAr`, or `Value` — so `ariana`, `ARIANA`, and `أريانة` all resolve to the same governorate.

#### Example Requests

```bash
# By English name / value
curl http://localhost:8080/api/municipalities/ariana/delegations

# By Arabic name (URL-encoded)
curl 'http://localhost:8080/api/municipalities/%D8%A3%D8%B1%D9%8A%D8%A7%D9%86%D8%A9/delegations'
```

#### Response

```json
[
  "ARIANA VILLE",
  "ETTADHAMEN",
  "KALAAT LANDLOUS",
  "LA SOUKRA",
  "MNIHLA",
  "RAOUED",
  "SIDI THABET"
]
```

Returns `404` with `{"error":"Not found","message":"Municipality not found"}` if the municipality is unknown.

---

### Response Format

All list endpoints return an array of governorates:

```json
[
  {
    "Name": "ARIANA",
    "NameAr": "أريانة",
    "Value": "ARIANA",
    "Delegations": [
      {
        "Name": "ARIANA VILLE (Residence Kortoba)",
        "NameAr": "أريانة المدينة (إقامة قرطبة)",
        "Value": "ARIANA VILLE",
        "PostalCode": "2058",
        "Latitude": 36.866011,
        "Longitude": 10.193923
      }
    ]
  }
]
```

### ⚡ Caching

Every response includes an `X-Cache` header:

- `X-Cache: MISS` — response was computed and stored in the response cache
- `X-Cache: HIT` — response was served from the cache

| Layer           | Key                                               | Invalidation                                       |
| --------------- | ------------------------------------------------- | -------------------------------------------------- |
| **Data cache**  | Single entry (the whole dataset)                  | Reloads when `tn_municipalities.json` mtime/size changes |
| **Response cache** | `path + canonical query` (query order doesn't matter) | TTL (`RESPONSE_CACHE_TTL_SECONDS`) or data version bump |

Both layers are bounded (max 256 response entries) and concurrency-safe.

```bash
# First call → MISS
curl -s -D - -o /dev/null 'http://localhost:8080/api/municipalities?search=ariana' | grep -i x-cache

# Second call → HIT
curl -s -D - -o /dev/null 'http://localhost:8080/api/municipalities?search=ariana' | grep -i x-cache
```

## 🎯 Data Coverage

- **24 Governorates** - Complete coverage of all Tunisian administrative regions
- **264+ Delegations** - Detailed district-level data
- **GPS Coordinates** - Latitude and longitude for mapping applications
- **Bilingual Support** - Names in both English and Arabic
- **Postal Codes** - Complete postal code database

## 🤝 Contributing

We welcome contributions from the community! Whether you're a developer, designer, or just someone who wants to help improve this project, we'd love to have you on board.

### 🎉 Welcome Contributors!

This project is open to everyone who wants to contribute. No matter your experience level, there's always something you can help with:

- **🐛 Bug Reports** - Found an issue? Let us know!
- **💡 Feature Requests** - Have an idea? Share it!
- **📝 Documentation** - Help improve our docs
- **🚀 Performance** - Help make it faster
- **🧪 Tests** - Add unit/integration tests
- **📊 Data** - Help improve our data quality

### How to Contribute

1. **Fork the repository**

   ```bash
   git clone https://github.com/your-username/tn-municipality-api-go.git
   ```

2. **Create a feature branch**

   ```bash
   git checkout -b feature/your-amazing-feature
   ```

3. **Make your changes**
   - Write clean, idiomatic Go
   - Run `gofmt -l .` and `go vet ./...` before committing
   - Add tests if applicable

4. **Commit your changes**

   ```bash
   git commit -m "feat: add your amazing feature"
   ```

5. **Push to your branch**

   ```bash
   git push origin feature/your-amazing-feature
   ```

6. **Open a Pull Request**
   - Provide a clear description of your changes
   - Link any related issues

### 🎯 Areas We'd Love Help With

- **🧪 Test Coverage** - Unit tests with `httptest`, benchmark tests for the caches
- **📊 Data Visualization** - Charts and graphs
- **🗺️ Mapping Features** - Interactive maps
- **📈 Analytics** - Usage statistics
- **🔒 Security** - Rate limiting, request size limits
- **⚡ Performance** - LRU response cache, benchmark tuning
- **🌐 Additional Languages** - Arabic documentation

### 📋 Code of Conduct

We're committed to providing a welcoming and inspiring community for all. Please be respectful and inclusive in all interactions.

### 🏷️ Issue Labels

- `good first issue` - Perfect for newcomers
- `bug` - Something isn't working
- `enhancement` - New feature or request
- `documentation` - Improvements to docs
- `help wanted` - Extra attention needed

### 🎁 Recognition

Contributors will be recognized in our README and project documentation. We appreciate every contribution, no matter how small!

---

## 🙏 Credits & Acknowledgements

This Go implementation would not exist without the original project:

- **Original project**: [tn-municipality-api](https://github.com/mn-youssef/tn-municipality-api) by [@mn-youssef](https://github.com/mn-youssef)
- **Original stack**: Next.js 14, TypeScript, Framer Motion, shadcn/ui
- **Original live site**: [https://tn-municipality-api.vercel.app](https://tn-municipality-api.vercel.app)

The **dataset** (`tn_municipalities.json`), API design, response shape, and search semantics are all preserved from the original. This Go version is a faithful port with additional features:

- 🆕 `/api/municipalities/near` — geolocation filtering
- 🆕 `/api/municipalities/names` — lightweight governorate list
- 🆕 `/api/municipalities/{name}/delegations` — unique delegation values
- 🆕 In-memory data + response caching with `X-Cache` headers
- 🆕 Single static binary, Docker-ready

---

**Built with ❤️ for the Tunisian developer community**