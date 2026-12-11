export type HazardMode = "landslide" | "flood" | "both";

export type RiskTier = "SAFE" | "CAUTION" | "HIGH_RISK" | "UNKNOWN";

export interface DriverAttribution {
  factor: string;
  detail: string;
  impact: number;
}

export interface CorridorSummary {
  id: string;
  name: string;
  state_region: string;
  primary_hazard: HazardMode;
  center_lon: number;
  center_lat: number;
  zoom: number;
  bbox: [number, number, number, number];
  description: string;
  road_polyline: [number, number][];
  river_polyline: [number, number][];
  fault_polyline: [number, number][];
  total_zones: number;
  high_risk_zones: number;
  caution_zones: number;
  safe_zones: number;
  unknown_zones: number;
  exposed_bridges: number;
  exposed_clinics: number;
  exposed_hwy_km: number;
}

export interface ScoredZoneView {
  h3_index: string;
  corridor_id: string;
  locality_name: string;
  highway_name: string;
  centroid_lon: number;
  centroid_lat: number;
  polygon: [number, number][];
  elevation_m: number;
  slope_deg: number;
  max_slope_deg: number;
  twi: number;
  hand_m: number;
  dist_to_road_m: number;
  dist_to_river_m: number;
  flow_accumulation: number;
  rain_24h_mm: number;
  rain_72h_mm: number;
  rain_7d_mm: number;
  rain_15d_mm: number;
  upstream_rain_mm: number;
  sar_water_fraction: number;
  sar_occluded: boolean;
  landslide_score: number;
  flood_score: number;
  risk_score: number;
  risk_tier: RiskTier;
  top_drivers: DriverAttribution[];
  exposed_bridges: number;
  exposed_clinics: number;
  exposed_hwy_km: number;
  time_offset_hours: number;
  observed_at: string;
}

export interface AlertItem {
  id: string;
  h3_index: string;
  corridor_id: string;
  locality_name: string;
  highway_name: string;
  hazard: HazardMode;
  risk_score: number;
  risk_tier: RiskTier;
  primary_driver: string;
  exposed_bridges: number;
  exposed_clinics: number;
  exposed_hwy_km: number;
  centroid_lon: number;
  centroid_lat: number;
  issued_at: string;
  drivers: DriverAttribution[];
}

export interface HistoricalEvent {
  id: string;
  hazard: Exclude<HazardMode, "both">;
  title: string;
  location: string;
  description: string;
  source: string;
  source_url: string;
  start_date: string;
  longitude: number;
  latitude: number;
  corridor_id: string;
  severity: string;
}

export interface HistoryReplayStep {
  offset_hours: number;
  observed_at: string;
  rain_24h_mm: number;
  rain_72h_mm: number;
  rain_7d_mm: number;
  rain_15d_mm: number;
  high_risk_zones: number;
  caution_zones: number;
  zones: ScoredZoneView[];
  event_zone: ScoredZoneView | null;
  event_zone_distance_km: number;
}

export interface HistoryReplayResponse {
  event_id: string;
  event_date: string;
  corridor_id: string;
  rain_source: string;
  sar_available: boolean;
  event_zone_covered: boolean;
  steps: HistoryReplayStep[];
}

export interface FieldReport {
  id: number;
  h3_index: string;
  corridor_id: string;
  hazard_type: "landslide" | "flood" | "road_blockage" | "false_positive";
  severity: "low" | "medium" | "high" | "critical";
  reporter_name: string;
  notes: string;
  latitude: number;
  longitude: number;
  verified: boolean;
  created_at: string;
}

export interface CreateFieldReportPayload {
  h3_index: string;
  corridor_id: string;
  hazard_type: "landslide" | "flood" | "road_blockage" | "false_positive";
  severity: "low" | "medium" | "high" | "critical";
  reporter_name: string;
  notes: string;
  latitude?: number;
  longitude?: number;
}

export interface HealthResponse {
  status: string;
  service: string;
  storage_mode: string;
  timestamp: string;
}

export interface HighwayWatchlistItem {
  highway_name: string;
  corridor_id: string;
  total_zones: number;
  high_risk_zones: number;
  caution_zones: number;
  max_risk_score: number;
  exposed_bridges: number;
  exposed_hwy_km: number;
}

export interface TabularSplitMetrics {
  precision: number;
  recall: number;
  f1_score: number;
  roc_auc: number;
  samples: number;
}

export interface SarSplitMetrics {
  precision: number;
  recall: number;
  f1_score: number;
  iou: number;
  dice: number;
}

export interface StacPassItem {
  id: string;
  collection: string;
  datetime: string;
  platform: string;
  source: string;
}

export interface ModelMetricsResponse {
  tabular: {
    validation_strategy: string;
    landslide_lightgbm: TabularSplitMetrics;
    flood_xgboost: TabularSplitMetrics;
  } | null;
  sar_vision: {
    architecture: string;
    epochs: number;
    final_bce_loss: number;
    held_out_flood: SarSplitMetrics;
    held_out_landslide_scar: SarSplitMetrics;
  } | null;
  stac_passes: {
    passes: StacPassItem[];
  } | null;
}
