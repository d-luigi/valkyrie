"use client";

import { useEffect, useRef, useState } from "react";
import maplibregl, { type StyleSpecification } from "maplibre-gl";
import { MapboxOverlay } from "@deck.gl/mapbox";
import { PathLayer, PolygonLayer, ScatterplotLayer } from "@deck.gl/layers";
import { Mountain, ScanLine } from "lucide-react";
import { getMvtTileUrl } from "@/lib/api";
import type { CorridorSummary, HazardMode, HistoricalEvent, RiskTier, ScoredZoneView } from "@/lib/types";

interface TerrainMap3DProps {
  corridors: CorridorSummary[];
  zones: ScoredZoneView[];
  selectedCorridor: string;
  selectedH3: string | null;
  hazard: HazardMode;
  timeOffset: number;
  onSelectZone: (zone: ScoredZoneView) => void;
  replayEvent: HistoricalEvent | null;
  replayEventZone: ScoredZoneView | null;
  onSelectReplayEvent: (event: HistoricalEvent) => void;
}

function tierFillRgba(tier: RiskTier, selected: boolean): [number, number, number, number] {
  const alpha = selected ? 190 : 120;
  switch (tier) {
    case "HIGH_RISK":
      return [220, 38, 38, alpha];
    case "CAUTION":
      return [217, 119, 6, alpha];
    case "UNKNOWN":
      return [148, 163, 184, selected ? 175 : 100];
    default:
      return [16, 185, 129, selected ? 155 : 65];
  }
}

function createSatelliteStyle(mvtUrl: string): StyleSpecification {
  return {
    version: 8,
    sources: {
      "esri-satellite": {
        type: "raster",
        tiles: [
          "https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}",
        ],
        tileSize: 256,
        maxzoom: 18,
        attribution: "© Esri, Maxar, Earthstar Geographics",
      },
      "esri-labels": {
        type: "raster",
        tiles: [
          "https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}",
        ],
        tileSize: 256,
        maxzoom: 18,
      },
      "terrarium-dem": {
        type: "raster-dem",
        tiles: ["https://s3.amazonaws.com/elevation-tiles-prod/terrarium/{z}/{x}/{y}.png"],
        tileSize: 256,
        encoding: "terrarium",
        maxzoom: 14,
      },
      "strata-mvt": {
        type: "vector",
        tiles: [mvtUrl],
        minzoom: 5,
        maxzoom: 14,
      },
    },
    layers: [
      {
        id: "bg",
        type: "background",
        paint: { "background-color": "#e5e7eb" },
      },
      {
        id: "satellite-imagery",
        type: "raster",
        source: "esri-satellite",
      },
      {
        id: "satellite-labels",
        type: "raster",
        source: "esri-labels",
        paint: { "raster-opacity": 0.85 },
      },
    ],
  };
}

export function TerrainMap3D({
  corridors,
  zones,
  selectedCorridor,
  selectedH3,
  hazard,
  timeOffset,
  onSelectZone,
  replayEvent,
  replayEventZone,
  onSelectReplayEvent,
}: TerrainMap3DProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const sarCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const mapRef = useRef<maplibregl.Map | null>(null);
  const overlayRef = useRef<MapboxOverlay | null>(null);

  const zonesRef = useRef<ScoredZoneView[]>(zones);
  zonesRef.current = zones;

  const onSelectZoneRef = useRef(onSelectZone);
  onSelectZoneRef.current = onSelectZone;
  const onSelectReplayEventRef = useRef(onSelectReplayEvent);
  onSelectReplayEventRef.current = onSelectReplayEvent;

  const [terrain3D, setTerrain3D] = useState(true);
  const [swipeEnabled, setSwipeEnabled] = useState(false);
  const [swipePct, setSwipePct] = useState(52);
  const [hoveredZone, setHoveredZone] = useState<ScoredZoneView | null>(null);
  const draggingSwipeRef = useRef(false);

  useEffect(() => {
    if (!containerRef.current || mapRef.current) return;

    const map = new maplibregl.Map({
      container: containerRef.current,
      style: createSatelliteStyle(getMvtTileUrl(hazard, timeOffset)),
      center: [88.525, 27.145],
      zoom: 10.2,
      pitch: 46,
      bearing: -14,
      maxPitch: 75,
    });

    map.addControl(new maplibregl.NavigationControl({ visualizePitch: true }), "top-left");

    map.on("error", () => {
      // Suppress transient tile fetch warnings
    });

    const overlay = new MapboxOverlay({
      interleaved: false,
      layers: [],
    });
    map.addControl(overlay);

    map.on("load", () => {
      try {
        map.setTerrain({ source: "terrarium-dem", exaggeration: 1.4 });
      } catch {
        // Ignore if DEM source unavailable
      }
    });

    mapRef.current = map;
    overlayRef.current = overlay;

    return () => {
      map.remove();
      mapRef.current = null;
      overlayRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !map.isStyleLoaded()) return;
    try {
      if (terrain3D) {
        map.setTerrain({ source: "terrarium-dem", exaggeration: 1.4 });
        map.easeTo({ pitch: 46, duration: 400 });
      } else {
        map.setTerrain(null);
        map.easeTo({ pitch: 0, duration: 400 });
      }
    } catch {
      // Ignore while style loads
    }
  }, [terrain3D]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    const src = map.getSource("strata-mvt") as maplibregl.VectorTileSource | undefined;
    if (src && typeof src.setTiles === "function") {
      src.setTiles([getMvtTileUrl(hazard, timeOffset)]);
    }
  }, [hazard, timeOffset]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || corridors.length === 0) return;

    if (selectedCorridor === "all") {
      map.flyTo({ center: [91.5, 26.2], zoom: 6.4, pitch: terrain3D ? 40 : 0, duration: 850 });
      return;
    }
    const target = corridors.find((c) => c.id === selectedCorridor);
    if (target) {
      map.flyTo({
        center: [target.center_lon, target.center_lat],
        zoom: target.zoom,
        pitch: terrain3D ? 48 : 0,
        bearing: target.primary_hazard === "landslide" ? -16 : 6,
        duration: 900,
      });
    }
  }, [selectedCorridor, corridors, terrain3D]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !replayEvent) return;
    map.flyTo({
      center: [replayEvent.longitude, replayEvent.latitude],
      zoom: Math.max(10, map.getZoom()),
      pitch: terrain3D ? 46 : 0,
      duration: 800,
    });
  }, [replayEvent, terrain3D]);

  useEffect(() => {
    const overlay = overlayRef.current;
    if (!overlay) return;

    const activeCorridors =
      selectedCorridor === "all"
        ? corridors
        : corridors.filter((c) => c.id === selectedCorridor);

    const roadLayer = new PathLayer<CorridorSummary>({
      id: "valkrye-highways",
      data: activeCorridors,
      getPath: (d) => d.road_polyline,
      getColor: [251, 191, 36, 230],
      getWidth: 140,
      widthMinPixels: 2,
      widthMaxPixels: 4.5,
      pickable: false,
    });

    const riverLayer = new PathLayer<CorridorSummary>({
      id: "valkrye-rivers",
      data: activeCorridors,
      getPath: (d) => d.river_polyline,
      getColor: [56, 189, 248, 210],
      getWidth: 200,
      widthMinPixels: 2,
      widthMaxPixels: 5,
      pickable: false,
    });

    const hexLayer = new PolygonLayer<ScoredZoneView>({
      id: "valkrye-h3-zones",
      data: zones,
      pickable: true,
      extruded: true,
      stroked: true,
      filled: true,
      wireframe: false,
      elevationScale: terrain3D ? 14 : 0,
      getPolygon: (d) => d.polygon,
      getElevation: (d) => (d.risk_tier === "UNKNOWN" ? 25 : 10 + d.risk_score * 1.1),
      getFillColor: (d) => tierFillRgba(d.risk_tier, d.h3_index === selectedH3),
      getLineColor: (d) =>
        d.h3_index === selectedH3 ? [255, 255, 255, 255] : [255, 255, 255, 140],
      getLineWidth: (d) => (d.h3_index === selectedH3 ? 35 : 8),
      lineWidthMinPixels: 1,
      onClick: (info) => {
        if (info.object) {
          onSelectZoneRef.current(info.object);
        }
      },
      onHover: (info) => {
        setHoveredZone(info.object ?? null);
      },
      updateTriggers: {
        getFillColor: [selectedH3, hazard, timeOffset],
        getLineColor: [selectedH3],
        getElevation: [hazard, timeOffset, terrain3D],
      },
    });

    const eventLayer = new ScatterplotLayer<HistoricalEvent>({
      id: "valkrye-history-event",
      data: replayEvent ? [replayEvent] : [],
      pickable: true,
      stroked: true,
      filled: true,
      radiusMinPixels: 7,
      radiusMaxPixels: 14,
      lineWidthMinPixels: 2,
      getPosition: (d) => [d.longitude, d.latitude],
      getRadius: 180,
      getFillColor: (d) => d.hazard === "flood" ? [14, 165, 233, 255] : [220, 38, 38, 255],
      getLineColor: [255, 255, 255, 255],
      onClick: (info) => {
        if (info.object) onSelectReplayEventRef.current(info.object);
      },
      updateTriggers: { getFillColor: [replayEvent?.id] },
    });

    const recordedEventZoneLayer = new PolygonLayer<ScoredZoneView>({
      id: "valkrye-history-event-zone",
      data: replayEventZone ? [replayEventZone] : [],
      pickable: false,
      extruded: true,
      filled: false,
      stroked: true,
      elevationScale: terrain3D ? 14 : 0,
      getPolygon: (d) => d.polygon,
      getElevation: (d) => (d.risk_tier === "UNKNOWN" ? 25 : 10 + d.risk_score * 1.1),
      getLineColor: replayEvent?.hazard === "flood" ? [14, 165, 233, 255] : [220, 38, 38, 255],
      getLineWidth: 5,
      lineWidthMinPixels: 3,
      lineWidthMaxPixels: 5,
      updateTriggers: { getLineColor: [replayEvent?.id], getElevation: [hazard, timeOffset, terrain3D] },
    });

    overlay.setProps({
      layers: [riverLayer, roadLayer, hexLayer, recordedEventZoneLayer, eventLayer],
    });
  }, [zones, corridors, selectedCorridor, selectedH3, hazard, timeOffset, terrain3D, replayEvent, replayEventZone]);

  useEffect(() => {
    const map = mapRef.current;
    const canvas = sarCanvasRef.current;
    if (!map || !canvas || !swipeEnabled) return;

    const drawSarOverlay = () => {
      const parent = canvas.parentElement;
      if (!parent) return;
      const w = parent.clientWidth;
      const h = parent.clientHeight;
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
      const ctx = canvas.getContext("2d");
      if (!ctx) return;

      ctx.clearRect(0, 0, w, h);
      ctx.fillStyle = "rgba(15, 23, 42, 0.52)";
      ctx.fillRect(0, 0, w, h);

      for (const z of zonesRef.current) {
        if (!z.polygon || z.polygon.length < 3) continue;
        ctx.beginPath();
        z.polygon.forEach((pt, idx) => {
          const px = map.project([pt[0], pt[1]]);
          if (idx === 0) ctx.moveTo(px.x, px.y);
          else ctx.lineTo(px.x, px.y);
        });
        ctx.closePath();

        if (z.sar_occluded) {
          ctx.fillStyle = "rgba(148, 163, 184, 0.45)";
          ctx.strokeStyle = "rgba(226, 232, 240, 0.7)";
        } else if (z.sar_water_fraction >= 0.28) {
          const alpha = Math.min(0.8, 0.25 + z.sar_water_fraction * 0.65);
          ctx.fillStyle = `rgba(56, 189, 248, ${alpha.toFixed(2)})`;
          ctx.strokeStyle = "rgba(186, 230, 253, 0.9)";
        } else if (z.landslide_score >= 65) {
          ctx.fillStyle = "rgba(239, 68, 68, 0.42)";
          ctx.strokeStyle = "rgba(252, 165, 165, 0.85)";
        } else {
          ctx.fillStyle = "rgba(15, 23, 42, 0.25)";
          ctx.strokeStyle = "rgba(255, 255, 255, 0.25)";
        }
        ctx.fill();
        ctx.lineWidth = 1;
        ctx.stroke();
      }
    };

    drawSarOverlay();
    map.on("move", drawSarOverlay);
    map.on("resize", drawSarOverlay);
    return () => {
      map.off("move", drawSarOverlay);
      map.off("resize", drawSarOverlay);
    };
  }, [swipeEnabled, zones, hazard, timeOffset]);

  return (
    <div
      className="relative h-full w-full overflow-hidden bg-neutral-200 select-none"
      onPointerMove={(e) => {
        if (!draggingSwipeRef.current || !containerRef.current) return;
        const rect = containerRef.current.getBoundingClientRect();
        const next = ((e.clientX - rect.left) / rect.width) * 100;
        setSwipePct(Math.max(10, Math.min(90, next)));
      }}
      onPointerUp={() => {
        draggingSwipeRef.current = false;
      }}
      onPointerLeave={() => {
        draggingSwipeRef.current = false;
      }}
    >
      <div ref={containerRef} className="h-full w-full" />

      {swipeEnabled && (
        <>
          <canvas
            ref={sarCanvasRef}
            className="pointer-events-none absolute inset-0 z-10 h-full w-full"
            style={{ clipPath: `inset(0 0 0 ${swipePct}%)` }}
          />
          <div
            className="absolute inset-y-0 z-20 w-0.5 bg-white shadow cursor-ew-resize"
            style={{ left: `${swipePct}%` }}
            onPointerDown={() => {
              draggingSwipeRef.current = true;
            }}
          >
            <div className="absolute top-1/2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-neutral-200 bg-white px-2.5 py-1 text-[11px] font-medium text-neutral-900 shadow-md">
              SAR ⇄
            </div>
          </div>
        </>
      )}

      {hoveredZone && (
        <div className="pointer-events-none absolute top-3 left-14 z-20 rounded-md border border-neutral-200 bg-white/95 px-2.5 py-1.5 text-xs shadow-sm">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-neutral-900">{hoveredZone.locality_name}</span>
            <span className="font-mono text-[11px] font-medium text-neutral-600 tabular-nums">
              {hoveredZone.risk_tier === "UNKNOWN"
                ? "Unknown"
                : `${hoveredZone.risk_score.toFixed(0)}/100`}
            </span>
          </div>
          <p className="text-[11px] text-neutral-500 tabular-nums">
            {hoveredZone.highway_name} · {hoveredZone.slope_deg.toFixed(1)}° ·{" "}
            {hoveredZone.rain_72h_mm.toFixed(0)}mm
          </p>
        </div>
      )}

      <div className="absolute bottom-3 left-3 z-20 flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => setSwipeEnabled((v) => !v)}
          className={`inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-xs font-medium shadow-xs transition ${
            swipeEnabled
              ? "border-neutral-900 bg-neutral-900 text-white"
              : "border-neutral-200 bg-white/95 text-neutral-800 hover:bg-neutral-50"
          }`}
        >
          <ScanLine className="h-3.5 w-3.5" />
          SAR Swipe
        </button>

        <button
          type="button"
          onClick={() => setTerrain3D((v) => !v)}
          className="inline-flex items-center gap-1.5 rounded-md border border-neutral-200 bg-white/95 px-2.5 py-1.5 text-xs font-medium text-neutral-800 shadow-xs transition hover:bg-neutral-50"
        >
          <Mountain className="h-3.5 w-3.5" />
          {terrain3D ? "3D" : "2D"}
        </button>

        <div className="hidden sm:flex items-center gap-2.5 rounded-md border border-neutral-200 bg-white/95 px-2.5 py-1.5 text-[11px] font-medium text-neutral-600 shadow-xs">
          <span className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-red-600" /> High
          </span>
          <span className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-amber-500" /> Caution
          </span>
          <span className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-emerald-500" /> Safe
          </span>
          <span className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-neutral-400" /> Unknown
          </span>
        </div>
      </div>
    </div>
  );
}
