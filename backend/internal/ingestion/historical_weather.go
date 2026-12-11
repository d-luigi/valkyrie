package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/strata-ner/backend/internal/models"
)

const historicalWeatherURL = "https://archive-api.open-meteo.com/v1/archive"

type historicalHourly struct {
	Hourly struct {
		Time          []string  `json:"time"`
		Precipitation []float64 `json:"precipitation"`
	} `json:"hourly"`
}

// FetchHistoricalRainSnapshots builds rainfall features at each requested offset
// from hourly Open-Meteo reanalysis at the recorded event location.
func FetchHistoricalRainSnapshots(
	ctx context.Context,
	latitude, longitude float64,
	eventDate time.Time,
	offsets []int,
) (map[int]models.ZoneSnapshot, error) {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		location = time.FixedZone("IST", 5*60*60+30*60)
	}
	anchor := eventDate.In(location)
	anchor = time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 12, 0, 0, 0, location)
	start := anchor.Add(-15 * 24 * time.Hour)
	end := anchor.Add(48 * time.Hour)

	params := url.Values{}
	params.Set("latitude", fmt.Sprintf("%.5f", latitude))
	params.Set("longitude", fmt.Sprintf("%.5f", longitude))
	params.Set("start_date", start.Format("2006-01-02"))
	params.Set("end_date", end.Format("2006-01-02"))
	params.Set("hourly", "precipitation")
	params.Set("timezone", "Asia/Kolkata")
	params.Set("models", "best_match")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, historicalWeatherURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "VALKRYE-HistoryReplay/1.0")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("historical weather request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&apiErr)
		if apiErr.Reason != "" {
			return nil, fmt.Errorf("historical weather: %s", apiErr.Reason)
		}
		return nil, fmt.Errorf("historical weather source returned HTTP %d", resp.StatusCode)
	}
	var data historicalHourly
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode historical weather: %w", err)
	}
	if len(data.Hourly.Time) == 0 || len(data.Hourly.Time) != len(data.Hourly.Precipitation) {
		return nil, fmt.Errorf("historical weather source returned no hourly precipitation")
	}

	series := make([]struct {
		at   time.Time
		rain float64
	}, 0, len(data.Hourly.Time))
	for i, stamp := range data.Hourly.Time {
		at, parseErr := time.ParseInLocation("2006-01-02T15:04", stamp, location)
		if parseErr != nil {
			continue
		}
		series = append(series, struct {
			at   time.Time
			rain float64
		}{at: at, rain: data.Hourly.Precipitation[i]})
	}
	if len(series) == 0 {
		return nil, fmt.Errorf("historical weather source returned unreadable timestamps")
	}

	out := make(map[int]models.ZoneSnapshot, len(offsets))
	for _, offset := range offsets {
		target := anchor.Add(time.Duration(offset) * time.Hour)
		r24 := rainfallSum(series, target, 24*time.Hour)
		r72 := rainfallSum(series, target, 72*time.Hour)
		r7d := rainfallSum(series, target, 7*24*time.Hour)
		r15d := rainfallSum(series, target, 15*24*time.Hour)
		r1 := rainfallSum(series, target, time.Hour)
		r3 := rainfallSum(series, target, 3*time.Hour)
		out[offset] = models.ZoneSnapshot{
			ObservedAt:       target.UTC(),
			TimeOffsetHours:  offset,
			Rain1hMM:         r1,
			Rain3hMM:         r3,
			Rain24hMM:        r24,
			Rain72hMM:        r72,
			Rain7dMM:         r7d,
			Rain15dMM:        r15d,
			APIIndex:         r24*0.55 + r7d*0.18 + r15d*0.07,
			UpstreamRainMM:   r72,
			SARWaterFraction: 0,
			SARCoherenceDrop: 0,
			SAROccluded:      false,
		}
	}
	return out, nil
}

func rainfallSum(series []struct {
	at   time.Time
	rain float64
}, target time.Time, window time.Duration) float64 {
	start := target.Add(-window)
	total := 0.0
	for _, sample := range series {
		if sample.at.After(target) || !sample.at.After(start) {
			continue
		}
		total += sample.rain
	}
	return total
}
