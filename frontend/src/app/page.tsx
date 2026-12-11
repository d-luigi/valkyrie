"use client";

import dynamic from "next/dynamic";
import { useCallback, useEffect, useMemo, useState } from "react";
import { AlertsAndReportsDrawer } from "@/components/AlertsAndReportsDrawer";
import { HistoricalReplayDrawer } from "@/components/HistoricalReplayDrawer";
import { ReplayTimeline } from "@/components/ReplayTimeline";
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
  getHistoricalEvents,
  getHistoryReplay,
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
  HistoricalEvent,
  HistoryReplayResponse,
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
  const [replayMode, setReplayMode] = useState(false);
  const [replayPlaying, setReplayPlaying] = useState(false);
  const [replayOffset, setReplayOffset] = useState(0);
  const [historicalEvents, setHistoricalEvents] = useState<HistoricalEvent[]>([]);
  const [selectedEvent, setSelectedEvent] = useState<HistoricalEvent | null>(null);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [replayLoading, setReplayLoading] = useState(false);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const [replayData, setReplayData] = useState<HistoryReplayResponse | null>(null);

  useEffect(() => {
    getModelMetrics()
      .then(setModelMetrics)
      .catch(() => setModelMetrics(null));
  }, []);

  useEffect(() => {
    if (!replayMode) return;
    let active = true;
    setHistoryLoading(true);
    setHistoryError(null);
    getHistoricalEvents(selectedCorridor, hazard)
      .then((items) => {
        if (active) setHistoricalEvents(items);
      })
      .catch((err) => {
        if (active) setHistoryError(err instanceof Error ? err.message : "Unable to fetch historical events");
      })
      .finally(() => {
        if (active) setHistoryLoading(false);
      });
    return () => { active = false; };
  }, [replayMode, selectedCorridor, hazard]);

  useEffect(() => {
    if (!replayMode || !selectedEvent) {
      setReplayData(null);
      return;
    }
    let active = true;
    setReplayLoading(true);
    setHistoryError(null);
    getHistoryReplay(selectedEvent, hazard)
      .then((data) => {
        if (!active) return;
        setReplayData(data);
        const eventZone = data.steps.find((step) => step.offset_hours === 0)?.event_zone;
        if (data.event_zone_covered && eventZone) setSelectedH3(eventZone.h3_index);
      })
      .catch((err) => {
        if (active) setHistoryError(err instanceof Error ? err.message : "Unable to load event replay");
      })
      .finally(() => {
        if (active) setReplayLoading(false);
      });
    return () => { active = false; };
  }, [replayMode, selectedEvent, hazard]);

  useEffect(() => {
    if (!replayMode || !replayPlaying || !replayData?.steps.length) return;
    const timer = window.setInterval(() => {
      setReplayOffset((current) => {
        const index = replayData.steps.findIndex((step) => step.offset_hours === current);
        return replayData.steps[(index + 1) % replayData.steps.length].offset_hours;
      });
    }, 1500);
    return () => window.clearInterval(timer);
  }, [replayMode, replayPlaying, replayData]);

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

  const replayStep = replayData?.steps.find((step) => step.offset_hours === replayOffset) ?? null;
  const replayEventZone = replayStep?.event_zone ?? null;
  const displayZones = useMemo(
    () => replayMode ? replayStep?.zones ?? (selectedEvent ? [] : zones) : zones,
    [replayMode, replayStep, selectedEvent, zones]
  );

  const selectedZone = useMemo(
    () => displayZones.find((z) => z.h3_index === selectedH3) ?? null,
    [displayZones, selectedH3]
  );

  const highRiskCount = useMemo(() => {
    let high = 0;
    for (const z of displayZones) {
      if (z.risk_tier === "HIGH_RISK") high++;
    }
    return high;
  }, [displayZones]);

  function toggleReplay() {
    setDrawerOpen(false);
    setReplayPlaying(false);
    if (replayMode) {
      setReplayMode(false);
      setSelectedEvent(null);
      setReplayData(null);
      setReplayOffset(0);
    } else {
      setReplayMode(true);
      setReplayOffset(0);
    }
  }

  function selectHistoricalEvent(event: HistoricalEvent) {
    setSelectedEvent(event);
    setReplayData(null);
    setReplayOffset(0);
    setReplayPlaying(false);
    setSelectedCorridor(event.corridor_id);
    setHazard(event.hazard);
  }

  async function handleSubmitReport(payload: CreateFieldReportPayload) {
    const created = await createReport(payload);
    setReports((prev) => [created, ...prev]);
  }

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-[#fafafa] text-neutral-900">
      <TopCommandBar
        hazard={hazard}
        onHazardChange={(next) => {
          setHazard(next);
          if (replayMode) {
            setSelectedEvent(null);
            setReplayData(null);
          }
        }}
        corridors={corridors}
        selectedCorridor={selectedCorridor}
        onCorridorChange={(next) => {
          setSelectedCorridor(next);
          if (replayMode) {
            setSelectedEvent(null);
            setReplayData(null);
          }
        }}
        highRiskCount={highRiskCount}
        drawerOpen={drawerOpen}
        replayMode={replayMode}
        onToggleReplay={toggleReplay}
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
            zones={displayZones}
            selectedCorridor={selectedCorridor}
            selectedH3={selectedH3}
            hazard={hazard}
            timeOffset={replayMode ? replayOffset : timeOffset}
            replayEvent={replayMode ? selectedEvent : null}
            replayEventZone={replayMode ? replayEventZone : null}
            onSelectZone={(z) => setSelectedH3(z.h3_index)}
            onSelectReplayEvent={selectHistoricalEvent}
          />
        </div>

        <div className="h-[360px] lg:h-auto lg:w-[380px] shrink-0 min-h-0">
          <ZoneInspector
            zone={selectedZone}
            showReport={!replayMode}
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

      <HistoricalReplayDrawer
        open={replayMode}
        loading={historyLoading || replayLoading}
        error={historyError}
        events={historicalEvents}
        selectedEvent={selectedEvent}
        replay={replayData}
        onClose={toggleReplay}
        onSelectEvent={selectHistoricalEvent}
      />

      {replayMode ? (
        <ReplayTimeline
          steps={replayData?.steps ?? []}
          offset={replayOffset}
          onOffsetChange={(offset) => { setReplayPlaying(false); setReplayOffset(offset); }}
          playing={replayPlaying}
          onTogglePlay={() => setReplayPlaying((p) => !p)}
        />
      ) : (
        <TimeTravelSlider
          timeOffset={timeOffset}
          onTimeOffsetChange={(offset) => {
            setPlaying(false);
            setTimeOffset(offset);
          }}
          playing={playing}
          onTogglePlay={() => setPlaying((p) => !p)}
        />
      )}
    </div>
  );
}
