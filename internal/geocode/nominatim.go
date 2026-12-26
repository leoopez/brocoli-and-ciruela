// Package geocode turns a typed address into coordinates, for owners who
// don't share their browser's location.
//
// It uses OpenStreetMap's Nominatim. Its usage policy
// (https://operations.osmfoundation.org/policies/nominatim/) asks for at most
// one request a second and a User-Agent that names the application, which
// this client keeps to. Set GEOCODER_URL to use a self-hosted Nominatim.
package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// DefaultURL is the public Nominatim instance.
const DefaultURL = "https://nominatim.openstreetmap.org"

// ErrUnavailable means the geocoder could not answer.
var ErrUnavailable = errors.New("geocoder unavailable")

// Place is one match for an address.
type Place struct {
	Name       string  `json:"name"` // the full address as the geocoder writes it
	City       string  `json:"city"`
	PostalCode string  `json:"postal_code"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
}

// Nominatim is a client for a Nominatim server. It is safe for concurrent use.
type Nominatim struct {
	baseURL   string
	userAgent string
	http      *http.Client
	interval  time.Duration

	mu   sync.Mutex
	next time.Time // the earliest time the next request may start
}

// NewNominatim returns a client. userAgent must name the application.
func NewNominatim(baseURL, userAgent string, client *http.Client) *Nominatim {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Nominatim{baseURL: baseURL, userAgent: userAgent, http: client, interval: time.Second}
}

// Search returns up to limit places matching an address, best first.
func (n *Nominatim) Search(ctx context.Context, address string, limit int) ([]Place, error) {
	if err := n.wait(ctx); err != nil {
		return nil, err
	}
	q := url.Values{
		"q":              {address},
		"format":         {"jsonv2"},
		"addressdetails": {"1"},
		"limit":          {strconv.Itoa(limit)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.baseURL+"/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", n.userAgent)
	req.Header.Set("Accept", "application/json")

	res, err := n.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}

	var found []struct {
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
		DisplayName string `json:"display_name"`
		Address     struct {
			City, Town, Village, Municipality string
			Postcode                          string `json:"postcode"`
		} `json:"address"`
	}
	if err := json.NewDecoder(res.Body).Decode(&found); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	places := make([]Place, 0, len(found))
	for _, f := range found {
		lat, err1 := strconv.ParseFloat(f.Lat, 64)
		lng, err2 := strconv.ParseFloat(f.Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		a := f.Address
		places = append(places, Place{
			Name:       f.DisplayName,
			City:       firstNonEmpty(a.City, a.Town, a.Village, a.Municipality),
			PostalCode: a.Postcode,
			// About 100 m, as for the browser's location: enough to find associations.
			Lat: round(lat),
			Lng: round(lng),
		})
	}
	return places, nil
}

// wait holds the request until a second after the previous one started.
func (n *Nominatim) wait(ctx context.Context) error {
	n.mu.Lock()
	now := time.Now()
	start := now
	if n.next.After(now) {
		start = n.next
	}
	n.next = start.Add(n.interval)
	n.mu.Unlock()

	if delay := start.Sub(now); delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }
