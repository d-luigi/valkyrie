package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/strata-ner/backend/internal/models"
)

const (
	nasaCoolrURL = "https://gis.earthdata.nasa.gov/portal/rest/services/Landslides/COOLR_Reports_Points/FeatureServer/0/query"
	gdacsSearch  = "https://www.gdacs.org/gdacsapi/api/events/geteventlist/SEARCH"
)

var historyBounds = [4]float64{88.0, 20.0, 98.0, 30.0}

var historyCache struct {
	sync.Mutex
	expires time.Time
	events  []models.HistoricalEvent
}

type geoJSONCollection struct {
	Features []struct {
		ID         any             `json:"id"`
		Geometry   json.RawMessage `json:"geometry"`
		Properties map[string]any  `json:"properties"`
	} `json:"features"`
}

// FetchHistoricalEvents merges NASA COOLR landslide reports with GDACS flood events.
// Both feeds are limited to the Northeast India pilot bounding box and cached briefly.
func FetchHistoricalEvents(ctx context.Context) ([]models.HistoricalEvent, error) {
	historyCache.Lock()
	if time.Now().Before(historyCache.expires) && len(historyCache.events) > 0 {
		out := append([]models.HistoricalEvent(nil), historyCache.events...)
		historyCache.Unlock()
		return out, nil
	}
	historyCache.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	type result struct {
		events []models.HistoricalEvent
		err    error
	}
	results := make(chan result, 2)
	go func() { events, err := fetchCoolrEvents(ctx); results <- result{events, err} }()
	go func() { events, err := fetchGdacsFloods(ctx); results <- result{events, err} }()

	var all []models.HistoricalEvent
	var errs []string
	for range 2 {
		res := <-results
		all = append(all, res.events...)
		if res.err != nil {
			errs = append(errs, res.err.Error())
		}
	}
	if len(all) == 0 && len(errs) == 2 {
		return nil, fmt.Errorf("historical event sources unavailable: %s", strings.Join(errs, "; "))
	}

	seen := make(map[string]bool, len(all))
	unique := all[:0]
	for _, event := range all {
		if event.ID == "" || seen[event.ID] {
			continue
		}
		seen[event.ID] = true
		unique = append(unique, event)
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i].StartDate.After(unique[j].StartDate) })

	historyCache.Lock()
	historyCache.events = append([]models.HistoricalEvent(nil), unique...)
	historyCache.expires = time.Now().Add(20 * time.Minute)
	historyCache.Unlock()
	return unique, nil
}

func fetchCoolrEvents(ctx context.Context) ([]models.HistoricalEvent, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "source_name,source_link,event_id,event_date,event_title,event_description,location_description,landslide_category,landslide_trigger,landslide_size,fatality_count,country_name,admin_division_name,latitude,longitude,event_import_source")
	params.Set("returnGeometry", "true")
	params.Set("geometry", fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", historyBounds[0], historyBounds[1], historyBounds[2], historyBounds[3]))
	params.Set("geometryType", "esriGeometryEnvelope")
	params.Set("spatialRel", "esriSpatialRelIntersects")
	params.Set("inSR", "4326")
	params.Set("outSR", "4326")
	params.Set("resultRecordCount", "2000")
	params.Set("f", "geojson")
	var collection geoJSONCollection
	if err := fetchJSON(ctx, nasaCoolrURL+"?"+params.Encode(), &collection); err != nil {
		return nil, fmt.Errorf("NASA COOLR: %w", err)
	}

	out := make([]models.HistoricalEvent, 0, len(collection.Features))
	for _, feature := range collection.Features {
		p := feature.Properties
		lon, lat, ok := geometryCenter(feature.Geometry)
		if !ok {
			lon, _ = propertyFloat(p, "longitude")
			lat, _ = propertyFloat(p, "latitude")
		}
		if !insideHistoryBounds(lon, lat) {
			continue
		}
		eventMillis, _ := propertyFloat(p, "event_date")
		if eventMillis <= 0 {
			continue
		}
		eventDate := time.UnixMilli(int64(eventMillis)).UTC()
		id := propertyString(p, "event_id")
		if id == "" {
			id = fmt.Sprint(feature.ID)
		}
		title := propertyString(p, "event_title")
		if title == "" {
			title = propertyString(p, "landslide_category")
		}
		out = append(out, models.HistoricalEvent{
			ID:          "nasa-coolr-" + id,
			Hazard:      models.HazardLandslide,
			Title:       title,
			Location:    joinNonEmpty(propertyString(p, "location_description"), propertyString(p, "admin_division_name")),
			Description: firstNonEmpty(propertyString(p, "event_description"), propertyString(p, "landslide_trigger")),
			Source:      firstNonEmpty(propertyString(p, "source_name"), "NASA COOLR"),
			SourceURL:   propertyString(p, "source_link"),
			StartDate:   eventDate,
			Longitude:   lon,
			Latitude:    lat,
			Severity:    firstNonEmpty(propertyString(p, "landslide_size"), propertyString(p, "fatality_count")),
		})
	}
	return out, nil
}

func fetchGdacsFloods(ctx context.Context) ([]models.HistoricalEvent, error) {
	start := time.Now().UTC().AddDate(-10, 0, 0).Format("2006-01-02")
	end := time.Now().UTC().Format("2006-01-02")
	client := &http.Client{Timeout: 10 * time.Second}
	var out []models.HistoricalEvent
	for page := 1; page <= 8; page++ {
		params := url.Values{}
		params.Set("eventlist", "FL")
		params.Set("fromdate", start)
		params.Set("todate", end)
		params.Set("alertlevel", "reg;green;orange;red")
		params.Set("pagenumber", strconv.Itoa(page))
		params.Set("pagesize", "100")
		var collection geoJSONCollection
		if err := fetchJSONWithClient(ctx, client, gdacsSearch+"?"+params.Encode(), &collection); err != nil {
			if page == 1 {
				return nil, fmt.Errorf("GDACS: %w", err)
			}
			break
		}
		if len(collection.Features) == 0 {
			break
		}
		for _, feature := range collection.Features {
			p := feature.Properties
			lon, lat, ok := geometryCenter(feature.Geometry)
			if !ok || !insideHistoryBounds(lon, lat) {
				continue
			}
			startDate, ok := parseEventDate(propertyString(p, "fromdate"))
			if !ok {
				continue
			}
			id := fmt.Sprintf("gdacs-flood-%s-%s", propertyString(p, "eventid"), propertyString(p, "episodeid"))
			urls, _ := p["url"].(map[string]any)
			out = append(out, models.HistoricalEvent{
				ID:          id,
				Hazard:      models.HazardFlood,
				Title:       firstNonEmpty(propertyString(p, "name"), "Flood event"),
				Location:    propertyString(p, "country"),
				Description: firstNonEmpty(propertyString(p, "description"), propertyString(p, "htmldescription")),
				Source:      "GDACS / " + firstNonEmpty(propertyString(p, "source"), "Global Disaster Alert and Coordination System"),
				SourceURL:   propertyString(urls, "report"),
				StartDate:   startDate,
				Longitude:   lon,
				Latitude:    lat,
				Severity:    firstNonEmpty(propertyString(p, "alertlevel"), propertyString(p, "severitytext")),
			})
		}
		if len(collection.Features) < 100 {
			break
		}
	}
	return out, nil
}

func fetchJSON(ctx context.Context, requestURL string, target any) error {
	return fetchJSONWithClient(ctx, &http.Client{Timeout: 12 * time.Second}, requestURL, target)
}

func fetchJSONWithClient(ctx context.Context, client *http.Client, requestURL string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "VALKRYE-HistoryReplay/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("source returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return err
	}
	return nil
}

func geometryCenter(raw json.RawMessage) (float64, float64, bool) {
	var geometry struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	if json.Unmarshal(raw, &geometry) != nil || len(geometry.Coordinates) == 0 {
		return 0, 0, false
	}
	var coordinates any
	if json.Unmarshal(geometry.Coordinates, &coordinates) != nil {
		return 0, 0, false
	}
	var lonSum, latSum float64
	var count int
	var visit func(any)
	visit = func(value any) {
		switch v := value.(type) {
		case []any:
			if len(v) >= 2 {
				lon, lonOK := v[0].(float64)
				lat, latOK := v[1].(float64)
				if lonOK && latOK {
					lonSum += lon
					latSum += lat
					count++
					return
				}
			}
			for _, child := range v {
				visit(child)
			}
		}
	}
	visit(coordinates)
	if count == 0 {
		return 0, 0, false
	}
	return lonSum / float64(count), latSum / float64(count), true
}

func propertyString(properties map[string]any, key string) string {
	if properties == nil || properties[key] == nil {
		return ""
	}
	if number, ok := properties[key].(float64); ok {
		if math.Trunc(number) == number {
			return strconv.FormatInt(int64(number), 10)
		}
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	return strings.TrimSpace(fmt.Sprint(properties[key]))
}

func propertyFloat(properties map[string]any, key string) (float64, bool) {
	if properties == nil || properties[key] == nil {
		return 0, false
	}
	switch value := properties[key].(type) {
	case float64:
		return value, true
	case json.Number:
		parsed, err := value.Float64()
		return parsed, err == nil
	default:
		parsed, err := strconv.ParseFloat(fmt.Sprint(value), 64)
		return parsed, err == nil
	}
}

func parseEventDate(value string) (time.Time, bool) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, true
	}
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		location = time.FixedZone("IST", 5*60*60+30*60)
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func insideHistoryBounds(lon, lat float64) bool {
	return lon >= historyBounds[0] && lon <= historyBounds[2] && lat >= historyBounds[1] && lat <= historyBounds[3]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func joinNonEmpty(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" || strings.Contains(strings.ToLower(a), strings.ToLower(b)) {
		return a
	}
	return a + ", " + b
}
