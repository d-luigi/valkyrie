# STRATA: AI Landslide & Flood Risk Monitor (North East India)

> **Alternative Palantir-Inspired Titles:**
> - **STRATA:** Automated Landslide & Flood Risk Intelligence for North East India
> - **TERRA FOUNDRY:** Real-Time Terrain Hazard & Flood Mapping Platform
> - **AEGIS-NE:** AI-Powered Landslide & Flood Early-Warning Command

---

## 1. Executive Summary & Problem Statement

India's North Eastern Region (NER) faces severe monsoon-driven landslides and floods every year. Standard monitoring systems struggle in this region due to four core challenges:
1. **Persistent Monsoon Cloud Cover:** Optical satellites are blocked by clouds from June to September, making cloud-piercing **Sentinel-1 SAR (Radar)** essential.
2. **Dual Flood Regimes:** Slow riverine flooding in the Brahmaputra and Barak valleys vs. rapid flash floods in steep hill states (Sikkim, Arunachal Pradesh, Meghalaya, Nagaland, Manipur, Mizoram, Tripura).
3. **Antecedent Rainfall & Slope Cuts:** Landslides are rarely triggered by a single rain event alone; they result from 3 to 15 days of cumulative soil saturation combined with steep slopes and highway road-cuts (e.g., NH-10, NH-37, NH-44).
4. **Black-Box Alerts:** Disaster managers need to know *why* a zone is flagged and *which* roads, bridges, or clinics are exposed.

**STRATA** solves this by uniting live rainfall feeds, 30m terrain elevation models, and radar satellite imagery into a fast **Golang (Go/Gin)** scoring engine and an interactive **Next.js 3D WebGIS** command center.

---

## 2. Team Roles & Individual Contributions

| Role | Ownership | Core Deliverables |
| :--- | :--- | :--- |
| **Member 1: Team Lead & Backend Architect** | System design & Go/Gin API | Overall architecture, Go (Gin) REST/WebSocket API, rainfall/satellite data ingestion, spatial risk-scoring engine, and alert dispatch. |
| **Member 2: AI & Geospatial Vision Engineer** | PyTorch / OpenCV & ML | Sentinel-1 SAR floodwater and landslide scar segmentation (PyTorch/OpenCV), terrain/rainfall feature engineering, and held-out model evaluation. |
| **Member 3: Frontend & WebGIS Lead** | Next.js / React / TypeScript | Interactive 3D MapLibre + deck.gl dashboard, time-travel risk slider, satellite swipe comparison, and *"Why is it Red?"* driver cards. |

---

## 3. System Architecture

```text
+-------------------------------------------------------------------+
|                        EXTERNAL DATA FEEDS                        |
|  * Rainfall: NASA GPM IMERG (30-min), IMD AWS/Radar, CHIRPS       |
|  * Satellites: Sentinel-1 SAR (Primary), Sentinel-2, 30m DEM      |
|  * Context: GSI Historical Landslides, OpenStreetMap (Assets)     |
+---------------------------------+---------------------------------+
                                  |
                                  v
+-------------------------------------------------------------------+
|               GOLANG (GO/GIN) INGESTION & ENGINE                  |
|  * Polls rainfall feeds & computes rolling 24h to 15d sums        |
|  * Watches STAC catalog for new Sentinel-1/2 passes               |
|  * Maps all inputs onto uniform Uber H3 hexagonal grid            |
|  * Scores Safe / Caution / High-Risk & serves MVT vector tiles    |
+----------------+---------------------------------+----------------+
                 |                                 |
                 v                                 v
+--------------------------------+  +-------------------------------+
|   PYTHON GEO-ML WORKER (ASYNC) |  |       STORAGE LAYER           |
|  * PyTorch/OpenCV SAR flood &  |  |  * PostgreSQL + PostGIS +     |
|    landslide scar segmentation |  |    TimescaleDB (H3 & vectors) |
|  * LightGBM/XGBoost training   |  |  * S3 / MinIO (COGs & models) |
+--------------------------------+  +-------------------------------+
                                  |
                                  v
+-------------------------------------------------------------------+
|               NEXT.JS (REACT/TS) 3D SHINY WEBGIS UI               |
|  * 3D Tilted Terrain Map (MapLibre GL JS + deck.gl)               |
|  * Time-Travel Risk Slider (T-7d -> Live -> +48h Forecast)        |
|  * "Why is it Red?" Explainability Card & Exposed Asset Counts    |
|  * Before/After Satellite Swipe & Live Alert Feed                 |
+-------------------------------------------------------------------+
```

### Architectural Design Choices
* **Why Go (Gin) for the Core Backend:** High concurrency for live weather/satellite ingestion, fast H3 spatial aggregation, low-latency Mapbox Vector Tile (`ST_AsMVT`) serving, and real-time WebSocket/SSE alert streaming.
* **Why Python is Isolated to Async Workers:** PyTorch, OpenCV, and GDAL/Rasterio run asynchronously when new satellite scenes arrive or during training. Production tabular inference can be exported to ONNX for fast execution in Go.
* **Why H3 Hexagons + COGs:** Uber H3 hexagons (Resolution 8/9) unify heterogeneous resolutions (10m radar, 30m DEM, 10km rainfall) into a single queryable grid, while Cloud-Optimized GeoTIFFs (COGs) allow byte-range streaming of raw raster overlays.

---

## 4. Methodology

1. **Data Ingestion & Preprocessing:** Load live rainfall feeds, 30m digital elevation models (DEM), and Sentinel-1 SAR radar imagery with spatial metadata, aligning all layers into a uniform regional grid.
2. **Hazard & Vision Detection:** Run trained PyTorch and OpenCV models to map cloud-piercing SAR floodwater, detect post-storm landslide scars, and score slope instability with confidence values.
3. **Hydro-Terrain & Rainfall Aggregation:** Combine static terrain factors (slope, drainage, and highway proximity) with rolling 24-hour to 15-day cumulative rainfall to measure soil saturation and downstream flood buildup per zone.
4. **Configurable Risk Classification:** Apply adjustable rainfall and terrain thresholds in the Go/Gin backend to classify areas into Safe, Caution, or High-Risk zones, while marking occluded or data-missing terrain as Unknown instead of Safe.
5. **Interactive 3D Inspection & Evaluation:** Display 3D terrain overlays, before-and-after satellite swipes, *"Why is it Red?"* driver breakdowns, and exposed road or bridge alerts in the Next.js viewer, while evaluating model precision, recall, F1-score, and IoU on held-out monsoon events.

---

## 5. Tech Stack & Environment

* **Languages & Frameworks:** Python, Go (Gin), TypeScript, React, Next.js
* **Computer Vision & Visualization:** PyTorch, OpenCV, MapLibre GL JS / deck.gl (3D terrain and hazard overlays), Tailwind CSS
* **Data & Evaluation:** Sentinel-1 SAR & GPM rainfall feeds, 30m DEM & historical landslide logs, held-out monsoon test split (Precision, Recall, F1-score, IoU)
* **Environment:** PostgreSQL + PostGIS, Docker, Linux / Windows development setup, Git / GitHub

---

## 6. Shiny UI & Frontend Specifications (Next.js)

```text
+-----------------------------------------------------------------------------+
|  STRATA: NE-INDIA RISK MONITOR    [Landslides] [Floods] [Both]   4 ALERTS   |
+------------------------------------+----------------------------------------+
|                                    |  ZONE INSPECTOR: NH-10 (Sikkim)        |
|      3D TILTED TERRAIN MAP         |  ------------------------------------  |
|                                    |  Risk Score: [ 89 / 100  HIGH RISK ]   |
|        /\/\/\   [RED] (Highway)    |                                        |
|       / [AMB]\ [RED]               |  Why is this zone red? (AI Drivers)    |
|      / [GRN]  \  [AMB]             |  * 72h Rain (240mm)  [########--] 82%  |
|     ~~~~[BLUE]~~~~ (River Flood)   |  * Steep Slope (38d) [#######---] 71%  |
|                                    |  * Road Cut Nearby   [#####-----] 54%  |
|                                    |                                        |
|  [ Satellite Swipe: ON/OFF ]       |  Exposed Assets:                       |
|                                    |  * 2 Bridges  * 1 Clinic  * 8km Hwy    |
+------------------------------------+----------------------------------------+
|  TIME SLIDER:  (7 Days Ago) --------*-------- (Live Now) -- (+48h Forecast) |
+-----------------------------------------------------------------------------+
```

### Core Interactive Features
1. **3D Tilted Mountain & Valley View:** Renders Copernicus/Terrarium 3D elevation so users can visually inspect steep slopes, river gorges, and cliffside highways with color-coded H3 risk hexagons.
2. **Time-Travel Slider:** Play/pause scrubber from 7 days prior through live conditions and +24h/+48h forecast scenarios.
3. **"Why is it Red?" Explainability Card:** Displays the top 3 contributing risk factors (feature attribution bars) plus counts of exposed critical infrastructure (bridges, highways, hospitals).
4. **Before / After Satellite Swipe:** Draggable split-screen comparison between baseline terrain and Sentinel-1 SAR floodwater masks.
5. **Human-in-the-Loop Validation:** Mobile-friendly reporting form for field officers to confirm incidents or flag false positives with GPS and photos.

---

## 7. Data & Feature Specifications

### Static Terrain Features (Precomputed per H3 Cell)
* **Landslide Features:** Mean/max slope, elevation, aspect, curvature, Topographic Wetness Index (TWI), distance to roads (road-cut proxy), distance to geological faults, land cover/NDVI.
* **Flood Features:** Height Above Nearest Drainage (HAND), flow accumulation, drainage density, distance to river channels.

### Dynamic Features (Updated Every 30 to 60 Minutes)
* Rolling rainfall totals: `1h`, `3h`, `24h`, `72h`, `7d`, `15d` and Antecedent Precipitation Index (API).
* Upstream sub-basin accumulated rainfall.
* Latest Sentinel-1 SAR water mask fraction and coherence/moisture change.

---

## 8. Evaluation & Validation Strategy

* **Spatial Block Cross-Validation:** Train and test splits are separated by districts/watersheds rather than random pixels to prevent spatial data leakage.
* **Metrics:**
  * **Classification / Detection:** Precision, Recall, F1-Score, ROC-AUC.
  * **SAR Flood & Scar Segmentation:** Intersection over Union (IoU) and Dice coefficient.
  * **System Performance:** Go/Gin API and MVT tile response latency under concurrent load.

---

## 9. Phased Implementation Roadmap

| Phase | Scope | Key Deliverables |
| :--- | :--- | :--- |
| **Phase 1: Corridor Pilot** | 1 landslide corridor (e.g., NH-10 Sikkim) + 1 flood basin (e.g., Assam sub-basin). | Static H3 + DEM pipeline in PostGIS; Go/Gin MVT API + Next.js 3D MapLibre prototype. |
| **Phase 2: Rainfall + ML** | Live GPM/CHIRPS rainfall + historical landslide inventory. | Rolling rainfall aggregation in Go; LightGBM/XGBoost risk scoring + *"Why is it Red?"* cards. |
| **Phase 3: SAR Vision** | Sentinel-1 SAR automation via STAC + PyTorch/OpenCV worker. | Cloud-piercing floodwater masks and post-storm scar detection. |
| **Phase 4: Scale & Alerts** | Full 8-state NER grid + OSM asset exposure + CAP alerts. | Live WebSocket alert feed, highway corridor watchlists, and field validation loop. |

---

## 10. Conclusion

In conclusion, this platform delivers a unified, proactive early-warning system for landslides and floods across India's North Eastern Region by combining live rainfall data, 30m terrain elevation models, and cloud-piercing Sentinel-1 SAR satellite imagery. Powered by a high-concurrency Go (Gin) backend, PyTorch and OpenCV vision pipelines, and an interactive Next.js 3D WebGIS dashboard, the system transforms complex geospatial signals into clear Safe, Caution, and High-Risk zones with transparent risk drivers and exposed infrastructure alerts. By shifting disaster management from reactive recovery to real-time prediction and visual inspection, the platform provides authorities with an actionable, scalable decision-support tool, with future scope to integrate ground IoT sensors and automated district-level alerts across broader Himalayan corridors.
