"use client";

import dynamic from "next/dynamic";
import { useCallback, useEffect, useMemo, useState } from "react";
import { AlertsAndReportsDrawer } from "@/components/AlertsAndReportsDrawer";
import { TIME_STEPS, TimeTravelSlider } from "@/components/TimeTravelSlider";
import { TopCommandBar } from "@/components/TopCommandBar";
import { ZoneInspector } from "@/components/ZoneInspector";
import {
  createReport,
  getAlerts,
  getAlertsWsUrl,
  getCapXmlUrl,
  getCorridors,
  getModelMetrics,
  getReports,
  getWatchlists,
  getZones,
} from "@/lib/api";
import type {
  AlertItem,
  CorridorSummary,
  CreateFieldReportPayload,
  FieldReport,
  HazardMode,
  HighwayWatchlistItem,
  ModelMetricsResponse,
  ScoredZoneView,
} from "@/lib/types";

const TerrainMap3D = dynamic(
  () => import("@/components/TerrainMap3D").then((m) => m.TerrainMap3D),
  {
    ssr: false,
    loading: () => (
      <div className="flex h-full w-full items-center justify-center bg-[#f4f4f5] text-xs font-medium text-neutral-500">
        Loading map canvas...
      </div>
    ),
  }
);

export default function StrataCommandCenterPage() {
  const [hazard, setHazard] = useState<HazardMode>("both");
  const [selectedCorridor, setSelectedCorridor] = useState<string>("all");
  const [timeOffset, setTimeOffset] = useState<number>(0);
  const [playing, setPlaying] = useState<boolean>(false);

  const [corridors, setCorridors] = useState<CorridorSummary[]>([]);
  const [zones, setZones] = useState<ScoredZoneView[]>([]);
  const [alerts, setAlerts] = useState<AlertItem[]>([]);
  const [reports, setReports] = useState<FieldReport[]>([]);
  const [watchlists, setWatchlists] = useState<HighwayWatchlistItem[]>([]);
  const [modelMetrics, setModelMetrics] = useState<ModelMetricsResponse | null>(null);
  const [selectedH3, setSelectedH3] = useState<string | null>(null);

  const [drawerOpen, setDrawerOpen] = useState<boolean>(false);
  const [drawerTab, setDrawerTab] = useState<"alerts" | "reports" | "watchlists" | "models">("alerts");
  const [apiError, setApiError] = useState<string | null>(null);

  useEffect(() => {
    getModelMetrics()
      .then(setModelMetrics)
      .catch(() => setModelMetrics(null));
  }, []);

  const refreshData = useCallback(async () => {
    try {
      const [corrData, zoneData, alertData, reportData, watchlistData] = await Promise.all([
        getCorridors(hazard, timeOffset),
        getZones(selectedCorridor, hazard, timeOffset),
        getAlerts(selectedCorridor, hazard, timeOffset),
        getReports(selectedCorridor),
        getWatchlists(hazard, timeOffset),
      ]);
      setCorridors(corrData);
      setZones(zoneData);
      setAlerts(alertData);
      setReports(reportData);
      setWatchlists(watchlistData);
      setApiError(null);

      setSelectedH3((prev) => {
        if (prev && zoneData.some((z) => z.h3_index === prev)) {
          return prev;
        }
        const highest = [...zoneData].sort((a, b) => b.risk_score - a.risk_score)[0];
        return highest?.h3_index ?? null;
      });
    } catch (err) {
      setApiError(err instanceof Error ? err.message : "Unable to reach VALKRYE API");
    }
  }, [hazard, selectedCorridor, timeOffset]);

  useEffect(() => {
    void refreshData();
  }, [refreshData]);

  useEffect(() => {
    const ws = new WebSocket(getAlertsWsUrl(selectedCorridor, hazard, timeOffset));
    ws.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data) as { type?: string; alerts?: AlertItem[] };
        if (msg.type === "alerts_snapshot" && Array.isArray(msg.alerts)) {
          setAlerts(msg.alerts);
        }
      } catch {
        // Ignore malformed socket frames
      }
    };
    return () => {
      ws.close();
    };
  }, [selectedCorridor, hazard, timeOffset]);

  useEffect(() => {
    if (!playing) return;
    const timer = window.setInterval(() => {
      setTimeOffset((prev) => {
        const idx = TIME_STEPS.findIndex((s) => s.offset === prev);
        const nextIdx = idx >= 0 ? (idx + 1) % TIME_STEPS.length : 0;
        return TIME_STEPS[nextIdx].offset;
      });
    }, 1500);
    return () => window.clearInterval(timer);
  }, [playing]);

  const selectedZone = useMemo(
    () => zones.find((z) => z.h3_index === selectedH3) ?? null,
    [zones, selectedH3]
  );

  const highRiskCount = useMemo(() => {
    let high = 0;
    for (const z of zones) {
      if (z.risk_tier === "HIGH_RISK") high++;
    }
    return high;
  }, [zones]);

  async function handleSubmitReport(payload: CreateFieldReportPayload) {
    const created = await createReport(payload);
    setReports((prev) => [created, ...prev]);
  }

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-[#fafafa] text-neutral-900">
      <TopCommandBar
        hazard={hazard}
        onHazardChange={setHazard}
        corridors={corridors}
        selectedCorridor={selectedCorridor}
        onCorridorChange={setSelectedCorridor}
        highRiskCount={highRiskCount}
        drawerOpen={drawerOpen}
        onToggleDrawer={() => {
          setDrawerTab("alerts");
          setDrawerOpen((o) => !o);
        }}
      />

      {apiError && (
        <div className="flex items-center justify-between border-b border-red-200 bg-red-50 px-4 py-1.5 text-xs text-red-700">
          <span>API disconnected: {apiError}</span>
          <button
            type="button"
            onClick={() => void refreshData()}
            className="rounded border border-red-300 bg-white px-2 py-0.5 text-[11px] font-medium text-red-700 hover:bg-red-50"
          >
            Retry
          </button>
        </div>
      )}

      <main className="relative flex flex-1 min-h-0 flex-col lg:flex-row">
        <div className="relative flex-1 min-h-[340px]">
          <TerrainMap3D
            corridors={corridors}
            zones={zones}
            selectedCorridor={selectedCorridor}
            selectedH3={selectedH3}
            hazard={hazard}
            timeOffset={timeOffset}
            onSelectZone={(z) => setSelectedH3(z.h3_index)}
          />
        </div>

        <div className="h-[360px] lg:h-auto lg:w-[380px] shrink-0 min-h-0">
          <ZoneInspector
            zone={selectedZone}
            onReportZone={(z) => {
              setSelectedH3(z.h3_index);
              setDrawerTab("reports");
              setDrawerOpen(true);
            }}
          />
        </div>
      </main>

      <AlertsAndReportsDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        alerts={alerts}
        reports={reports}
        watchlists={watchlists}
        modelMetrics={modelMetrics}
        capXmlUrl={getCapXmlUrl(hazard, timeOffset)}
        selectedZone={selectedZone}
        initialTab={drawerTab}
        onSelectAlert={(a) => {
          setSelectedH3(a.h3_index);
        }}
        onSelectCorridor={(cid) => {
          setSelectedCorridor(cid);
        }}
        onSubmitReport={handleSubmitReport}
      />

      <TimeTravelSlider
        timeOffset={timeOffset}
        onTimeOffsetChange={(offset) => {
          setPlaying(false);
          setTimeOffset(offset);
        }}
        playing={playing}
        onTogglePlay={() => setPlaying((p) => !p)}
      />
    </div>
  );
}
