"use client";

import { Compass, MapPin } from "lucide-react";
import type { RiskTier, ScoredZoneView } from "@/lib/types";

interface ZoneInspectorProps {
  zone: ScoredZoneView | null;
  onReportZone: (zone: ScoredZoneView) => void;
  showReport?: boolean;
}

function tierStyles(tier: RiskTier): { badge: string; label: string; bar: string } {
  switch (tier) {
    case "HIGH_RISK":
      return {
        badge: "border-red-200 bg-red-50 text-red-700",
        label: "High Risk",
        bar: "bg-red-600",
      };
    case "CAUTION":
      return {
        badge: "border-amber-200 bg-amber-50 text-amber-700",
        label: "Caution",
        bar: "bg-amber-500",
      };
    case "UNKNOWN":
      return {
        badge: "border-neutral-200 bg-neutral-100 text-neutral-600",
        label: "Unknown",
        bar: "bg-neutral-400",
      };
    default:
      return {
        badge: "border-emerald-200 bg-emerald-50 text-emerald-700",
        label: "Safe",
        bar: "bg-emerald-600",
      };
  }
}

export function ZoneInspector({ zone, onReportZone, showReport = true }: ZoneInspectorProps) {
  if (!zone) {
    return (
      <aside className="flex h-full w-full flex-col items-center justify-center border-l border-neutral-200 bg-white p-8 text-center">
        <Compass className="h-6 w-6 text-neutral-300" />
        <p className="mt-2 text-xs font-medium text-neutral-600">
          Click any hexagon to inspect
        </p>
      </aside>
    );
  }

  const styles = tierStyles(zone.risk_tier);

  return (
    <aside className="flex h-full w-full flex-col overflow-y-auto border-l border-neutral-200 bg-white">
      <div className="border-b border-neutral-200 p-4">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <h2 className="truncate text-sm font-semibold text-neutral-900">
              {zone.locality_name}
            </h2>
            <p className="mt-0.5 text-xs text-neutral-500">
              {zone.highway_name} · <span className="font-mono text-[11px]">{zone.h3_index}</span>
            </p>
          </div>
          <span
            className={`shrink-0 rounded-full border px-2 py-0.5 text-[11px] font-medium ${styles.badge}`}
          >
            {styles.label}
          </span>
        </div>

        <div className="mt-3.5">
          <div className="flex items-baseline justify-between">
            <span className="text-xs text-neutral-500">{showReport ? "Risk Score" : "Replay model score"}</span>
            <span className="text-xl font-semibold text-neutral-900 tabular-nums">
              {zone.risk_tier === "UNKNOWN" ? "—" : zone.risk_score.toFixed(0)}
              <span className="text-xs font-normal text-neutral-400"> / 100</span>
            </span>
          </div>
          <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-neutral-100">
            <div
              className={`h-full rounded-full transition-all duration-300 ${styles.bar}`}
              style={{
                width: `${zone.risk_tier === "UNKNOWN" ? 100 : Math.min(100, zone.risk_score)}%`,
              }}
            />
          </div>
          <div className="mt-2 flex justify-between text-[11px] text-neutral-500 tabular-nums">
            <span>Landslide {zone.landslide_score.toFixed(0)}</span>
            <span>Flood {zone.flood_score.toFixed(0)}</span>
          </div>
        </div>
      </div>

      <div className="border-b border-neutral-200 p-4 space-y-2.5">
        <h3 className="text-xs font-semibold text-neutral-900">Drivers</h3>
        {zone.top_drivers.map((driver) => (
          <div key={driver.factor} className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium text-neutral-800">{driver.factor}</span>
              <span className="font-mono text-[11px] text-neutral-500 tabular-nums">
                {driver.impact.toFixed(0)}%
              </span>
            </div>
            <div className="h-1 w-full overflow-hidden rounded-full bg-neutral-100">
              <div
                className={`h-full rounded-full ${
                  driver.impact >= 70
                    ? "bg-red-600"
                    : driver.impact >= 45
                    ? "bg-amber-500"
                    : "bg-blue-600"
                }`}
                style={{ width: `${Math.min(100, driver.impact)}%` }}
              />
            </div>
            <p className="text-[11px] text-neutral-500">{driver.detail}</p>
          </div>
        ))}
      </div>

      <div className="border-b border-neutral-200 p-4">
        <h3 className="mb-2 text-xs font-semibold text-neutral-900">Exposed Assets</h3>
        <div className="grid grid-cols-3 divide-x divide-neutral-200 rounded-lg border border-neutral-200 text-center">
          <div className="py-2">
            <p className="text-base font-semibold text-neutral-900 tabular-nums">
              {zone.exposed_bridges}
            </p>
            <p className="text-[11px] text-neutral-500">Bridges</p>
          </div>
          <div className="py-2">
            <p className="text-base font-semibold text-neutral-900 tabular-nums">
              {zone.exposed_clinics}
            </p>
            <p className="text-[11px] text-neutral-500">Clinics</p>
          </div>
          <div className="py-2">
            <p className="text-base font-semibold text-neutral-900 tabular-nums">
              {zone.exposed_hwy_km.toFixed(1)}
            </p>
            <p className="text-[11px] text-neutral-500">Hwy km</p>
          </div>
        </div>
      </div>

      <div className="p-4 space-y-3">
        <div className="grid grid-cols-2 gap-2 text-xs">
          <div className="rounded-md border border-neutral-200 p-2.5">
            <span className="block text-[11px] text-neutral-500">Elev / Slope</span>
            <span className="font-mono font-medium text-neutral-900 tabular-nums">
              {zone.elevation_m.toFixed(0)}m · {zone.slope_deg.toFixed(1)}°
            </span>
          </div>
          <div className="rounded-md border border-neutral-200 p-2.5">
            <span className="block text-[11px] text-neutral-500">HAND / TWI</span>
            <span className="font-mono font-medium text-neutral-900 tabular-nums">
              {zone.hand_m.toFixed(1)}m · {zone.twi.toFixed(1)}
            </span>
          </div>
          <div className="rounded-md border border-neutral-200 p-2.5">
            <span className="block text-[11px] text-neutral-500">72h / 15d Rain</span>
            <span className="font-mono font-medium text-neutral-900 tabular-nums">
              {zone.rain_72h_mm.toFixed(0)} / {zone.rain_15d_mm.toFixed(0)}mm
            </span>
          </div>
          <div className="rounded-md border border-neutral-200 p-2.5">
            <span className="block text-[11px] text-neutral-500">SAR Water</span>
            <span className="font-mono font-medium text-neutral-900 tabular-nums">
              {zone.sar_occluded ? "Occluded" : `${(zone.sar_water_fraction * 100).toFixed(0)}%`}
            </span>
          </div>
        </div>

        {showReport && (
          <button
            type="button"
            onClick={() => onReportZone(zone)}
            className="flex w-full items-center justify-center gap-1.5 rounded-md bg-neutral-900 px-3 py-2 text-xs font-medium text-white transition hover:bg-neutral-800"
          >
            <MapPin className="h-3.5 w-3.5" />
            Log Field Report
          </button>
        )}
      </div>
    </aside>
  );
}
