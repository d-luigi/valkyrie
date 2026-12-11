package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/strata-ner/backend/internal/ingestion"
	"github.com/strata-ner/backend/internal/models"
	"github.com/strata-ner/backend/internal/scoring"
	"github.com/strata-ner/backend/internal/store"
)

// Server wires HTTP REST, MVT vector tile, and WebSocket alert handlers.
type Server struct {
	store      store.Store
	modelsDir  string
	mu         sync.RWMutex
	thresholds scoring.ThresholdConfig
	upgrader   websocket.Upgrader
}

// NewServer constructs a VALKRYE API server instance.
func NewServer(st store.Store, modelsDir string) *Server {
	return &Server{
		store:      st,
		modelsDir:  modelsDir,
		thresholds: scoring.DefaultThresholds(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(_ *http.Request) bool { return true },
		},
	}
}

// RegisterRoutes mounts all REST, tile, and WebSocket routes on a Gin engine.
func (s *Server) RegisterRoutes(r *gin.Engine, corsOrigins []string) {
	r.Use(corsMiddleware(corsOrigins))

	r.GET("/health", s.handleHealth)
	r.GET("/tiles/risk/:z/:x/:y", s.handleRiskTile)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/corridors", s.handleListCorridors)
		v1.GET("/zones", s.handleListZones)
		v1.GET("/zones/:h3_index", s.handleGetZone)
		v1.GET("/alerts", s.handleListAlerts)
		v1.GET("/alerts/cap.xml", s.handleAlertsCAP)
		v1.GET("/watchlists", s.handleWatchlists)
		v1.GET("/models/metrics", s.handleModelMetrics)
		v1.GET("/history/events", s.handleHistoryEvents)
		v1.GET("/history/replay", s.handleHistoryReplay)
		v1.GET("/ingestion/rainfall", s.handleLiveRainfall)
		v1.GET("/reports", s.handleListReports)
		v1.POST("/reports", s.handleCreateReport)
		v1.GET("/config/thresholds", s.handleGetThresholds)
		v1.PUT("/config/thresholds", s.handleUpdateThresholds)
	}

	r.GET("/ws/alerts", s.handleAlertsWS)
}

type historyReplayStep struct {
	OffsetHours         int                     `json:"offset_hours"`
	ObservedAt          time.Time               `json:"observed_at"`
	Rain24hMM           float64                 `json:"rain_24h_mm"`
	Rain72hMM           float64                 `json:"rain_72h_mm"`
	Rain7dMM            float64                 `json:"rain_7d_mm"`
	Rain15dMM           float64                 `json:"rain_15d_mm"`
	HighRiskZones       int                     `json:"high_risk_zones"`
	CautionZones        int                     `json:"caution_zones"`
	Zones               []models.ScoredZoneView `json:"zones"`
	EventZone           *models.ScoredZoneView  `json:"event_zone"`
	EventZoneDistanceKM float64                 `json:"event_zone_distance_km"`
}

func (s *Server) handleHistoryEvents(c *gin.Context) {
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	corridorFilter := c.DefaultQuery("corridor", "all")
	events, err := ingestion.FetchHistoricalEvents(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	corridors, err := s.store.ListCorridors(c.Request.Context(), models.HazardBoth, 0, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	filtered := make([]models.HistoricalEvent, 0, len(events))
	for _, event := range events {
		if hazard != models.HazardBoth && event.Hazard != hazard {
			continue
		}
		corridor, ok := corridorForPoint(corridors, event.Longitude, event.Latitude)
		if !ok || (corridorFilter != "all" && corridorFilter != corridor.ID) {
			continue
		}
		event.CorridorID = corridor.ID
		filtered = append(filtered, event)
	}
	c.JSON(http.StatusOK, gin.H{
		"events":  filtered,
		"sources": []string{"NASA COOLR", "GDACS"},
	})
}

func (s *Server) handleHistoryReplay(c *gin.Context) {
	corridorID := c.Query("corridor")
	if corridorID == "" || corridorID == "all" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "select a corridor before replaying an event"})
		return
	}
	latitude, err := strconv.ParseFloat(c.Query("latitude"), 64)
	if err != nil || latitude < -90 || latitude > 90 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event latitude"})
		return
	}
	longitude, err := strconv.ParseFloat(c.Query("longitude"), 64)
	if err != nil || longitude < -180 || longitude > 180 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event longitude"})
		return
	}
	eventDate, ok := parseHistoryDate(c.Query("event_date"))
	if !ok || eventDate.After(time.Now().Add(24*time.Hour)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event date"})
		return
	}

	corridors, err := s.store.ListCorridors(c.Request.Context(), models.HazardBoth, 0, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var corridor *models.CorridorSummary
	for i := range corridors {
		if corridors[i].ID == corridorID {
			corridor = &corridors[i]
			break
		}
	}
	if corridor == nil || longitude < corridor.BBox[0] || longitude > corridor.BBox[2] || latitude < corridor.BBox[1] || latitude > corridor.BBox[3] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event does not fall inside the selected pilot corridor"})
		return
	}

	offsets := []int{-168, -120, -72, -48, -24, 0, 24, 48}
	snapshots, err := ingestion.FetchHistoricalRainSnapshots(c.Request.Context(), latitude, longitude, eventDate, offsets)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	hazard := parseHazard(c.DefaultQuery("hazard", string(corridor.PrimaryHazard)))
	steps := make([]historyReplayStep, 0, len(offsets))
	for _, offset := range offsets {
		snapshot := snapshots[offset]
		zones, err := s.store.ListZonesAtSnapshot(c.Request.Context(), corridorID, hazard, snapshot, s.currentThresholds())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		step := historyReplayStep{
			OffsetHours: offset,
			ObservedAt:  snapshot.ObservedAt,
			Rain24hMM:   snapshot.Rain24hMM,
			Rain72hMM:   snapshot.Rain72hMM,
			Rain7dMM:    snapshot.Rain7dMM,
			Rain15dMM:   snapshot.Rain15dMM,
			Zones:       zones,
		}
		bestDistance := math.MaxFloat64
		for i := range zones {
			zone := &zones[i]
			if zone.RiskTier == models.TierHighRisk {
				step.HighRiskZones++
			} else if zone.RiskTier == models.TierCaution {
				step.CautionZones++
			}
			distance := haversineKM(latitude, longitude, zone.CentroidLat, zone.CentroidLon)
			if distance < bestDistance {
				bestDistance = distance
				copy := *zone
				step.EventZone = &copy
			}
		}
		if bestDistance < math.MaxFloat64 {
			step.EventZoneDistanceKM = math.Round(bestDistance*100) / 100
		}
		steps = append(steps, step)
	}

	coverage := false
	if len(steps) > 0 && steps[0].EventZone != nil && steps[0].EventZoneDistanceKM <= 5 {
		coverage = true
	}
	c.JSON(http.StatusOK, gin.H{
		"event_id":           c.Query("event_id"),
		"event_date":         eventDate,
		"corridor_id":        corridorID,
		"rain_source":        "Open-Meteo historical reanalysis",
		"sar_available":      false,
		"event_zone_covered": coverage,
		"steps":              steps,
	})
}

func parseHistoryDate(raw string) (time.Time, bool) {
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, true
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		location = time.FixedZone("IST", 5*60*60+30*60)
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, raw, location); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func corridorForPoint(corridors []models.CorridorSummary, longitude, latitude float64) (models.CorridorSummary, bool) {
	var selected models.CorridorSummary
	bestDistance := math.MaxFloat64
	for _, corridor := range corridors {
		if longitude < corridor.BBox[0] || longitude > corridor.BBox[2] || latitude < corridor.BBox[1] || latitude > corridor.BBox[3] {
			continue
		}
		distance := haversineKM(latitude, longitude, corridor.CenterLat, corridor.CenterLon)
		if distance < bestDistance {
			bestDistance = distance
			selected = corridor
		}
	}
	return selected, bestDistance < math.MaxFloat64
}

func haversineKM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKM = 6371.0088
	toRadians := func(degrees float64) float64 { return degrees * math.Pi / 180 }
	dLat := toRadians(lat2 - lat1)
	dLon := toRadians(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRadians(lat1))*math.Cos(toRadians(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadiusKM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func (s *Server) currentThresholds() scoring.ThresholdConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.thresholds
}

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":       "ok",
		"service":      "valkrye-api",
		"storage_mode": s.store.Mode(),
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleListCorridors(c *gin.Context) {
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	corridors, err := s.store.ListCorridors(c.Request.Context(), hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"hazard":            hazard,
		"time_offset_hours": offset,
		"corridors":         corridors,
	})
}

func (s *Server) handleListZones(c *gin.Context) {
	corridorID := c.DefaultQuery("corridor", "all")
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	zones, err := s.store.ListZones(c.Request.Context(), corridorID, hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"corridor":          corridorID,
		"hazard":            hazard,
		"time_offset_hours": offset,
		"count":             len(zones),
		"zones":             zones,
	})
}

func (s *Server) handleGetZone(c *gin.Context) {
	h3Index := c.Param("h3_index")
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	zone, err := s.store.GetZone(c.Request.Context(), h3Index, hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if zone == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "zone not found"})
		return
	}
	c.JSON(http.StatusOK, zone)
}

func (s *Server) handleListAlerts(c *gin.Context) {
	corridorID := c.DefaultQuery("corridor", "all")
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	alerts, err := s.store.ListAlerts(c.Request.Context(), corridorID, hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"corridor":          corridorID,
		"hazard":            hazard,
		"time_offset_hours": offset,
		"count":             len(alerts),
		"alerts":            alerts,
	})
}

func (s *Server) handleListReports(c *gin.Context) {
	corridorID := c.DefaultQuery("corridor", "all")
	reports, err := s.store.ListReports(c.Request.Context(), corridorID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"count":   len(reports),
		"reports": reports,
	})
}

func (s *Server) handleCreateReport(c *gin.Context) {
	var req models.FieldReport
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	created, err := s.store.CreateReport(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (s *Server) handleGetThresholds(c *gin.Context) {
	c.JSON(http.StatusOK, s.currentThresholds())
}

func (s *Server) handleUpdateThresholds(c *gin.Context) {
	var next scoring.ThresholdConfig
	if err := c.ShouldBindJSON(&next); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if next.CautionThreshold <= 0 || next.HighRiskThreshold <= next.CautionThreshold || next.HighRiskThreshold > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid thresholds: require 0 < caution < high_risk <= 100"})
		return
	}
	s.mu.Lock()
	s.thresholds = next
	s.mu.Unlock()
	c.JSON(http.StatusOK, next)
}

func (s *Server) handleRiskTile(c *gin.Context) {
	z, err := strconv.Atoi(c.Param("z"))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	x, err := strconv.Atoi(c.Param("x"))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	yRaw := c.Param("y")
	if len(yRaw) > 4 && yRaw[len(yRaw)-4:] == ".mvt" {
		yRaw = yRaw[:len(yRaw)-4]
	}
	y, err := strconv.Atoi(yRaw)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	tileBytes, err := s.store.GetRiskTileMVT(c.Request.Context(), z, x, y, hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(tileBytes) == 0 {
		c.Status(http.StatusNoContent)
		return
	}
	c.Header("Cache-Control", "public, max-age=15")
	c.Data(http.StatusOK, "application/vnd.mapbox-vector-tile", tileBytes)
}

func (s *Server) handleAlertsWS(c *gin.Context) {
	conn, err := s.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	corridorID := c.DefaultQuery("corridor", "all")
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)

	sendSnapshot := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		alerts, err := s.store.ListAlerts(ctx, corridorID, hazard, offset, s.currentThresholds())
		if err != nil {
			return err
		}
		return conn.WriteJSON(gin.H{
			"type":              "alerts_snapshot",
			"corridor":          corridorID,
			"hazard":            hazard,
			"time_offset_hours": offset,
			"timestamp":         time.Now().UTC().Format(time.RFC3339),
			"alerts":            alerts,
		})
	}

	if err := sendSnapshot(); err != nil {
		return
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := sendSnapshot(); err != nil {
				return
			}
		}
	}
}

func parseHazard(raw string) models.HazardMode {
	switch models.HazardMode(raw) {
	case models.HazardLandslide:
		return models.HazardLandslide
	case models.HazardFlood:
		return models.HazardFlood
	default:
		return models.HazardBoth
	}
}

func parseIntDefault(raw string, fallback int) int {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

type highwayWatchlistItem struct {
	HighwayName    string  `json:"highway_name"`
	CorridorID     string  `json:"corridor_id"`
	TotalZones     int     `json:"total_zones"`
	HighRiskZones  int     `json:"high_risk_zones"`
	CautionZones   int     `json:"caution_zones"`
	MaxRiskScore   float64 `json:"max_risk_score"`
	ExposedBridges int     `json:"exposed_bridges"`
	ExposedHwyKm   float64 `json:"exposed_hwy_km"`
}

func (s *Server) handleWatchlists(c *gin.Context) {
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)
	zones, err := s.store.ListZones(c.Request.Context(), "all", hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	byHwy := make(map[string]*highwayWatchlistItem)
	for _, z := range zones {
		if z.HighwayName == "" {
			continue
		}
		key := z.HighwayName + "|" + z.CorridorID
		item, ok := byHwy[key]
		if !ok {
			item = &highwayWatchlistItem{
				HighwayName: z.HighwayName,
				CorridorID:  z.CorridorID,
			}
			byHwy[key] = item
		}
		item.TotalZones++
		if z.RiskScore > item.MaxRiskScore {
			item.MaxRiskScore = z.RiskScore
		}
		if z.RiskTier == models.TierHighRisk {
			item.HighRiskZones++
			item.ExposedBridges += z.ExposedBridges
			item.ExposedHwyKm += z.ExposedHwyKm
		} else if z.RiskTier == models.TierCaution {
			item.CautionZones++
		}
	}

	out := make([]highwayWatchlistItem, 0, len(byHwy))
	for _, item := range byHwy {
		item.ExposedHwyKm = float64(int(item.ExposedHwyKm*100+0.5)) / 100.0
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HighRiskZones != out[j].HighRiskZones {
			return out[i].HighRiskZones > out[j].HighRiskZones
		}
		return out[i].MaxRiskScore > out[j].MaxRiskScore
	})
	c.JSON(http.StatusOK, gin.H{"watchlists": out})
}

func (s *Server) handleModelMetrics(c *gin.Context) {
	readJSON := func(name string) any {
		p := filepath.Join(s.modelsDir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return nil
		}
		return v
	}
	c.JSON(http.StatusOK, gin.H{
		"tabular":     readJSON("tabular_metrics.json"),
		"sar_vision":  readJSON("sar_metrics.json"),
		"stac_passes": readJSON("stac_passes.json"),
	})
}

func (s *Server) handleLiveRainfall(c *gin.Context) {
	corridors, err := s.store.ListCorridors(c.Request.Context(), models.HazardBoth, 0, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	feeds := ingestion.FetchCorridorRainfall(c.Request.Context(), corridors)
	c.JSON(http.StatusOK, gin.H{"feeds": feeds})
}

type capAlertDoc struct {
	XMLName xml.Name  `xml:"alert"`
	Xmlns   string    `xml:"xmlns,attr"`
	ID      string    `xml:"identifier"`
	Sender  string    `xml:"sender"`
	Sent    string    `xml:"sent"`
	Status  string    `xml:"status"`
	MsgType string    `xml:"msgType"`
	Scope   string    `xml:"scope"`
	Info    []capInfo `xml:"info"`
}

type capInfo struct {
	Category    string `xml:"category"`
	Event       string `xml:"event"`
	Urgency     string `xml:"urgency"`
	Severity    string `xml:"severity"`
	Certainty   string `xml:"certainty"`
	Headline    string `xml:"headline"`
	Description string `xml:"description"`
	Area        struct {
		AreaDesc string `xml:"areaDesc"`
		Circle   string `xml:"circle"`
	} `xml:"area"`
}

func (s *Server) handleAlertsCAP(c *gin.Context) {
	hazard := parseHazard(c.DefaultQuery("hazard", "both"))
	offset := parseIntDefault(c.DefaultQuery("time_offset", "0"), 0)
	alerts, err := s.store.ListAlerts(c.Request.Context(), "all", hazard, offset, s.currentThresholds())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	doc := capAlertDoc{
		Xmlns:   "urn:oasis:names:tc:emergency:cap:1.2",
		ID:      fmt.Sprintf("VALKRYE-NER-%d", time.Now().UTC().Unix()),
		Sender:  "valkrye-ner@earlywarning.gov.in",
		Sent:    time.Now().UTC().Format(time.RFC3339),
		Status:  "Actual",
		MsgType: "Alert",
		Scope:   "Public",
	}

	limit := 20
	if len(alerts) < limit {
		limit = len(alerts)
	}
	for _, a := range alerts[:limit] {
		if a.RiskTier != models.TierHighRisk {
			continue
		}
		info := capInfo{
			Category:  "Geo",
			Event:     fmt.Sprintf("Landslide/Flood High Risk (%s)", a.HighwayName),
			Urgency:   "Immediate",
			Severity:  "Severe",
			Certainty: "Likely",
			Headline:  fmt.Sprintf("%s — Score %.0f/100 (%s)", a.LocalityName, a.RiskScore, a.PrimaryDriver),
			Description: fmt.Sprintf(
				"H3 Zone %s along %s flagged HIGH_RISK. Exposed: %d bridges, %d clinics, %.1f km highway.",
				a.H3Index, a.HighwayName, a.ExposedBridges, a.ExposedClinics, a.ExposedHwyKm,
			),
		}
		info.Area.AreaDesc = fmt.Sprintf("%s (%s)", a.LocalityName, a.CorridorID)
		info.Area.Circle = fmt.Sprintf("%.5f,%.5f 1.5", a.CentroidLat, a.CentroidLon)
		doc.Info = append(doc.Info, info)
	}

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.XML(http.StatusOK, doc)
}

func corsMiddleware(allowed []string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		allowedSet[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := allowedSet[origin]; ok || len(allowedSet) == 0 {
				c.Header("Access-Control-Allow-Origin", origin)
			} else {
				c.Header("Access-Control-Allow-Origin", "*")
			}
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
