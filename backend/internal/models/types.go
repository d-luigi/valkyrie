package models

import "time"

// HazardMode selects which hazard dimension to score and display.
type HazardMode string

const (
	HazardLandslide HazardMode = "landslide"
	HazardFlood     HazardMode = "flood"
	HazardBoth      HazardMode = "both"
)

// RiskTier classifies zone severity while keeping data-missing terrain separate from Safe.
type RiskTier string

const (
	TierSafe     RiskTier = "SAFE"
	TierCaution  RiskTier = "CAUTION"
	TierHighRisk RiskTier = "HIGH_RISK"
	TierUnknown  RiskTier = "UNKNOWN"
)

// DriverAttribution explains a top factor contributing to a zone's risk score.
type DriverAttribution struct {
	Factor string  `json:"factor"`
	Detail string  `json:"detail"`
	Impact float64 `json:"impact"`
}

// Corridor represents a monitored North East India pilot corridor or basin.
type Corridor struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	StateRegion   string       `json:"state_region"`
	PrimaryHazard HazardMode   `json:"primary_hazard"`
	CenterLon     float64      `json:"center_lon"`
	CenterLat     float64      `json:"center_lat"`
	Zoom          float64      `json:"zoom"`
	BBox          [4]float64   `json:"bbox"`
	Description   string       `json:"description"`
	RoadPolyline  [][2]float64 `json:"road_polyline"`
	RiverPolyline [][2]float64 `json:"river_polyline"`
	FaultPolyline [][2]float64 `json:"fault_polyline"`
}

// CorridorSummary attaches live counts to corridor metadata.
type CorridorSummary struct {
	Corridor
	TotalZones       int     `json:"total_zones"`
	HighRiskZones    int     `json:"high_risk_zones"`
	CautionZones     int     `json:"caution_zones"`
	SafeZones        int     `json:"safe_zones"`
	UnknownZones     int     `json:"unknown_zones"`
	ExposedBridges   int     `json:"exposed_bridges"`
	ExposedClinics   int     `json:"exposed_clinics"`
	ExposedHighwayKm float64 `json:"exposed_hwy_km"`
}

// ZoneSnapshot holds hydrometeorological and SAR readings at a time offset.
type ZoneSnapshot struct {
	ObservedAt       time.Time           `json:"observed_at"`
	TimeOffsetHours  int                 `json:"time_offset_hours"`
	Rain1hMM         float64             `json:"rain_1h_mm"`
	Rain3hMM         float64             `json:"rain_3h_mm"`
	Rain24hMM        float64             `json:"rain_24h_mm"`
	Rain72hMM        float64             `json:"rain_72h_mm"`
	Rain7dMM         float64             `json:"rain_7d_mm"`
	Rain15dMM        float64             `json:"rain_15d_mm"`
	APIIndex         float64             `json:"api_index"`
	UpstreamRainMM   float64             `json:"upstream_rain_mm"`
	SARWaterFraction float64             `json:"sar_water_fraction"`
	SARCoherenceDrop float64             `json:"sar_coherence_drop"`
	SAROccluded      bool                `json:"sar_occluded"`
	LandslideScore   float64             `json:"landslide_score"`
	FloodScore       float64             `json:"flood_score"`
	CombinedScore    float64             `json:"combined_score"`
	RiskTier         RiskTier            `json:"risk_tier"`
	TopDrivers       []DriverAttribution `json:"top_drivers"`
}

// H3Zone represents a single H3 hexagon cell with static terrain & dynamic snapshots.
type H3Zone struct {
	H3Index          string         `json:"h3_index"`
	CorridorID       string         `json:"corridor_id"`
	Resolution       int            `json:"resolution"`
	CentroidLon      float64        `json:"centroid_lon"`
	CentroidLat      float64        `json:"centroid_lat"`
	Polygon          [][2]float64   `json:"polygon"`
	ElevationM       float64        `json:"elevation_m"`
	SlopeDeg         float64        `json:"slope_deg"`
	MaxSlopeDeg      float64        `json:"max_slope_deg"`
	AspectDeg        float64        `json:"aspect_deg"`
	Curvature        float64        `json:"curvature"`
	TWI              float64        `json:"twi"`
	DistToRoadM      float64        `json:"dist_to_road_m"`
	DistToFaultM     float64        `json:"dist_to_fault_m"`
	NDVI             float64        `json:"ndvi"`
	HandM            float64        `json:"hand_m"`
	FlowAccumulation float64        `json:"flow_accumulation"`
	DrainageDensity  float64        `json:"drainage_density"`
	DistToRiverM     float64        `json:"dist_to_river_m"`
	ExposedBridges   int            `json:"exposed_bridges"`
	ExposedClinics   int            `json:"exposed_clinics"`
	ExposedHwyKm     float64        `json:"exposed_hwy_km"`
	HighwayName      string         `json:"highway_name"`
	LocalityName     string         `json:"locality_name"`
	DataQualityOK    bool           `json:"data_quality_ok"`
	Snapshots        []ZoneSnapshot `json:"snapshots,omitempty"`
}

// ScoredZoneView is the API representation of an H3 zone at a given hazard mode & time offset.
type ScoredZoneView struct {
	H3Index          string              `json:"h3_index"`
	CorridorID       string              `json:"corridor_id"`
	LocalityName     string              `json:"locality_name"`
	HighwayName      string              `json:"highway_name"`
	CentroidLon      float64             `json:"centroid_lon"`
	CentroidLat      float64             `json:"centroid_lat"`
	Polygon          [][2]float64        `json:"polygon"`
	ElevationM       float64             `json:"elevation_m"`
	SlopeDeg         float64             `json:"slope_deg"`
	MaxSlopeDeg      float64             `json:"max_slope_deg"`
	TWI              float64             `json:"twi"`
	HandM            float64             `json:"hand_m"`
	DistToRoadM      float64             `json:"dist_to_road_m"`
	DistToRiverM     float64             `json:"dist_to_river_m"`
	FlowAccumulation float64             `json:"flow_accumulation"`
	Rain24hMM        float64             `json:"rain_24h_mm"`
	Rain72hMM        float64             `json:"rain_72h_mm"`
	Rain7dMM         float64             `json:"rain_7d_mm"`
	Rain15dMM        float64             `json:"rain_15d_mm"`
	UpstreamRainMM   float64             `json:"upstream_rain_mm"`
	SARWaterFraction float64             `json:"sar_water_fraction"`
	SAROccluded      bool                `json:"sar_occluded"`
	LandslideScore   float64             `json:"landslide_score"`
	FloodScore       float64             `json:"flood_score"`
	RiskScore        float64             `json:"risk_score"`
	RiskTier         RiskTier            `json:"risk_tier"`
	TopDrivers       []DriverAttribution `json:"top_drivers"`
	ExposedBridges   int                 `json:"exposed_bridges"`
	ExposedClinics   int                 `json:"exposed_clinics"`
	ExposedHwyKm     float64             `json:"exposed_hwy_km"`
	TimeOffsetHours  int                 `json:"time_offset_hours"`
	ObservedAt       time.Time           `json:"observed_at"`
}

// AlertItem represents an active corridor warning for high-risk or caution zones.
type AlertItem struct {
	ID             string              `json:"id"`
	H3Index        string              `json:"h3_index"`
	CorridorID     string              `json:"corridor_id"`
	LocalityName   string              `json:"locality_name"`
	HighwayName    string              `json:"highway_name"`
	Hazard         HazardMode          `json:"hazard"`
	RiskScore      float64             `json:"risk_score"`
	RiskTier       RiskTier            `json:"risk_tier"`
	PrimaryDriver  string              `json:"primary_driver"`
	ExposedBridges int                 `json:"exposed_bridges"`
	ExposedClinics int                 `json:"exposed_clinics"`
	ExposedHwyKm   float64             `json:"exposed_hwy_km"`
	CentroidLon    float64             `json:"centroid_lon"`
	CentroidLat    float64             `json:"centroid_lat"`
	IssuedAt       time.Time           `json:"issued_at"`
	Drivers        []DriverAttribution `json:"drivers"`
}

// HistoricalEvent is a recorded landslide or flood used for replay and model review.
type HistoricalEvent struct {
	ID          string     `json:"id"`
	Hazard      HazardMode `json:"hazard"`
	Title       string     `json:"title"`
	Location    string     `json:"location"`
	Description string     `json:"description"`
	Source      string     `json:"source"`
	SourceURL   string     `json:"source_url"`
	StartDate   time.Time  `json:"start_date"`
	Longitude   float64    `json:"longitude"`
	Latitude    float64    `json:"latitude"`
	CorridorID  string     `json:"corridor_id"`
	Severity    string     `json:"severity"`
}

// FieldReport represents human-in-the-loop field verification from officers.
type FieldReport struct {
	ID           int64     `json:"id"`
	H3Index      string    `json:"h3_index" binding:"required"`
	CorridorID   string    `json:"corridor_id" binding:"required"`
	HazardType   string    `json:"hazard_type" binding:"required,oneof=landslide flood road_blockage false_positive"`
	Severity     string    `json:"severity" binding:"required,oneof=low medium high critical"`
	ReporterName string    `json:"reporter_name" binding:"required,min=2,max=80"`
	Notes        string    `json:"notes" binding:"required,min=4,max=500"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	Verified     bool      `json:"verified"`
	CreatedAt    time.Time `json:"created_at"`
}

// PilotDataset matches the JSON structure generated by ml-worker.
type PilotDataset struct {
	SchemaVersion    string     `json:"schema_version"`
	GeneratedAt      string     `json:"generated_at"`
	TimeOffsetsHours []int      `json:"time_offsets_hours"`
	Corridors        []Corridor `json:"corridors"`
	Zones            []H3Zone   `json:"zones"`
}
