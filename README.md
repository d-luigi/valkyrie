# VALKRYE — AI Landslide & Flood Risk Monitor (North East India)

> Full 4-Phase implementation for [STRATA_Landslide_Flood_Risk_Monitor.md](./STRATA_Landslide_Flood_Risk_Monitor.md).

VALKRYE unites Copernicus DEM elevation models, live 15-day + 48h Open-Meteo rainfall, and Sentinel-1 SAR intelligence onto an **Uber H3** hexagonal grid, served through a **Go (Gin)** LightGBM/MVT engine and visualized in an interactive **Next.js 3D WebGIS** command center.

---

## Repository Structure

```text
VALKRIE/
├── STRATA_Landslide_Flood_Risk_Monitor.md  # Project architecture & full 4-phase plan
├── docker-compose.yml                      # Full stack: PostGIS/Timescale, MinIO, Go API, Next.js UI
├── data/
│   └── seed/                               # Generated H3 corridor pilot dataset (NH-10 Sikkim & Assam)
├── infra/
│   └── postgres/init/01_schema.sql         # PostGIS + TimescaleDB schema & ST_AsMVT function
├── ml-worker/                              # Member 2: Python H3 + DEM terrain pipeline & ML scaffolds
│   ├── src/strata_ml/                      # Corridor grid generator, terrain features, risk baseline
│   └── tests/
├── backend/                                # Member 1: Go (Gin) REST, WebSocket & MVT tile server
│   ├── cmd/api/
│   └── internal/                           # Config, models, risk scorer, PostGIS/seed store, handlers
└── frontend/                               # Member 3: Next.js + MapLibre GL JS + deck.gl 3D WebGIS
    └── src/
```

---

## Phase 1 Pilot Corridors

1. **NH-10 Landslide Corridor (Sikkim / Teesta Valley):** Steep slopes, road-cut proximity, Topographic Wetness Index (TWI), and antecedent rainfall triggers along the Rangpo–Singtam–Gangtok highway corridor.
2. **Assam Sub-Basin Flood Corridor (Morigaon–Kaziranga–Brahmaputra Valley):** Low Height Above Nearest Drainage (HAND), high flow accumulation, river channel proximity, and floodwater inundation modeling.

---

## Quick Start (Local Development — No Docker Required)

The Go backend runs against **PostgreSQL + PostGIS** when `DATABASE_URL` is set, and automatically falls back to the seeded H3 corridor dataset (`data/seed/corridors_h3.json`) when running standalone.

### 1. Generate / Refresh the H3 Corridor Dataset (Python)
```powershell
cd ml-worker
pip install -e ".[dev]"
python -m strata_ml.cli build-pilot --out ../data/seed/corridors_h3.json
pytest
```

### 2. Run the Go (Gin) Backend + MVT Tile Server
```powershell
cd backend
go run ./cmd/api
```
By default the API listens on `http://localhost:8080`:
* `GET /health` — Service health & active storage mode
* `GET /api/v1/corridors` — Pilot corridor metadata & aggregate metrics
* `GET /api/v1/zones?corridor=all&hazard=both&time_offset=0` — H3 zone risk summary
* `GET /api/v1/zones/:h3_index?hazard=both&time_offset=0` — *"Why is it Red?"* driver attribution & exposed assets
* `GET /api/v1/alerts` & `WS /ws/alerts` — Active alerts & real-time stream
* `GET /api/v1/history/events` — Recorded Northeast India landslides and floods
* `GET /api/v1/history/replay` — Re-score a corridor with archived rainfall around an event
* `GET/POST /api/v1/reports` — Human-in-the-loop field verification reports
* `GET /tiles/risk/{z}/{x}/{y}.mvt?hazard=both&time_offset=0` — Mapbox Vector Tiles

### 3. Run the Next.js 3D WebGIS Command Center
```powershell
cd frontend
npm install
npm run dev
```
Open `http://localhost:3000`.

---

## Full Docker Stack (with PostGIS + TimescaleDB + MinIO)

```powershell
docker compose up --build
```
Services:
* **WebGIS Frontend:** `http://localhost:3000`
* **Go API & MVT Tiles:** `http://localhost:8080`
* **PostgreSQL + PostGIS + TimescaleDB:** `localhost:5432` (`strata` / `strata_dev`)
* **MinIO (COG & Model Storage):** `http://localhost:9000` (Console: `http://localhost:9001`)
