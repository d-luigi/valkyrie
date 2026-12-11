import type {
  AlertItem,
  CorridorSummary,
  CreateFieldReportPayload,
  FieldReport,
  HazardMode,
  HealthResponse,
  HistoricalEvent,
  HistoryReplayResponse,
  HighwayWatchlistItem,
  ModelMetricsResponse,
  ScoredZoneView,
} from "./types";

export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_BASE_URL?.replace(/\/$/, "") || "http://localhost:8080";

async function fetchJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    cache: "no-store",
  });
  if (!res.ok) {
    const body = await res.text();
    throw new Error(`API ${res.status}: ${body || res.statusText}`);
  }
  return res.json() as Promise<T>;
}

export function getHealth(): Promise<HealthResponse> {
  return fetchJSON<HealthResponse>("/health");
}

export async function getCorridors(
  hazard: HazardMode,
  timeOffset: number
): Promise<CorridorSummary[]> {
  const data = await fetchJSON<{ corridors: CorridorSummary[] }>(
    `/api/v1/corridors?hazard=${encodeURIComponent(hazard)}&time_offset=${timeOffset}`
  );
  return data.corridors ?? [];
}

export async function getZones(
  corridorId: string,
  hazard: HazardMode,
  timeOffset: number
): Promise<ScoredZoneView[]> {
  const data = await fetchJSON<{ zones: ScoredZoneView[] }>(
    `/api/v1/zones?corridor=${encodeURIComponent(corridorId)}&hazard=${encodeURIComponent(
      hazard
    )}&time_offset=${timeOffset}`
  );
  return data.zones ?? [];
}

export function getZoneDetail(
  h3Index: string,
  hazard: HazardMode,
  timeOffset: number
): Promise<ScoredZoneView> {
  return fetchJSON<ScoredZoneView>(
    `/api/v1/zones/${encodeURIComponent(h3Index)}?hazard=${encodeURIComponent(
      hazard
    )}&time_offset=${timeOffset}`
  );
}

export async function getAlerts(
  corridorId: string,
  hazard: HazardMode,
  timeOffset: number
): Promise<AlertItem[]> {
  const data = await fetchJSON<{ alerts: AlertItem[] }>(
    `/api/v1/alerts?corridor=${encodeURIComponent(corridorId)}&hazard=${encodeURIComponent(
      hazard
    )}&time_offset=${timeOffset}`
  );
  return data.alerts ?? [];
}

export async function getReports(corridorId = "all"): Promise<FieldReport[]> {
  const data = await fetchJSON<{ reports: FieldReport[] }>(
    `/api/v1/reports?corridor=${encodeURIComponent(corridorId)}`
  );
  return data.reports ?? [];
}

export function createReport(payload: CreateFieldReportPayload): Promise<FieldReport> {
  return fetchJSON<FieldReport>("/api/v1/reports", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}

export function getMvtTileUrl(hazard: HazardMode, timeOffset: number): string {
  return `${API_BASE_URL}/tiles/risk/{z}/{x}/{y}.mvt?hazard=${encodeURIComponent(
    hazard
  )}&time_offset=${timeOffset}`;
}

export function getAlertsWsUrl(
  corridorId: string,
  hazard: HazardMode,
  timeOffset: number
): string {
  const base = API_BASE_URL.replace(/^http/, "ws");
  return `${base}/ws/alerts?corridor=${encodeURIComponent(corridorId)}&hazard=${encodeURIComponent(
    hazard
  )}&time_offset=${timeOffset}`;
}

export async function getWatchlists(
  hazard: HazardMode,
  timeOffset: number
): Promise<HighwayWatchlistItem[]> {
  const data = await fetchJSON<{ watchlists: HighwayWatchlistItem[] }>(
    `/api/v1/watchlists?hazard=${encodeURIComponent(hazard)}&time_offset=${timeOffset}`
  );
  return data.watchlists ?? [];
}

export function getModelMetrics(): Promise<ModelMetricsResponse> {
  return fetchJSON<ModelMetricsResponse>("/api/v1/models/metrics");
}

export async function getHistoricalEvents(
  corridorId: string,
  hazard: HazardMode
): Promise<HistoricalEvent[]> {
  const data = await fetchJSON<{ events: HistoricalEvent[] }>(
    `/api/v1/history/events?corridor=${encodeURIComponent(corridorId)}&hazard=${encodeURIComponent(hazard)}`
  );
  return data.events ?? [];
}

export function getHistoryReplay(
  event: HistoricalEvent,
  hazard: HazardMode
): Promise<HistoryReplayResponse> {
  const params = new URLSearchParams({
    event_id: event.id,
    corridor: event.corridor_id,
    hazard,
    latitude: String(event.latitude),
    longitude: String(event.longitude),
    event_date: event.start_date,
  });
  return fetchJSON<HistoryReplayResponse>(`/api/v1/history/replay?${params.toString()}`);
}

export function getCapXmlUrl(hazard: HazardMode, timeOffset: number): string {
  return `${API_BASE_URL}/api/v1/alerts/cap.xml?hazard=${encodeURIComponent(
    hazard
  )}&time_offset=${timeOffset}`;
}
