package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultDataFile = "tn_municipalities.json"
	earthRadiusKm   = 6371.0
)

type Delegation struct {
	Name       string  `json:"Name"`
	NameAr     string  `json:"NameAr"`
	Value      string  `json:"Value"`
	PostalCode string  `json:"PostalCode"`
	Latitude   float64 `json:"Latitude"`
	Longitude  float64 `json:"Longitude"`
}

type Municipality struct {
	Name        string       `json:"Name"`
	NameAr      string       `json:"NameAr"`
	Value       string       `json:"Value"`
	Delegations []Delegation `json:"Delegations"`
}

func dataFilePath() string {
	if p := os.Getenv("MUNICIPALITIES_DATA_FILE"); p != "" {
		return p
	}
	return defaultDataFile
}

// loadData reads and parses the JSON file on every call (no caching).
func loadData() ([]Municipality, error) {
	raw, err := os.ReadFile(dataFilePath())
	if err != nil {
		return nil, err
	}
	var data []Municipality
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return data, nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode response error: %v", err)
	}
}

func writeError(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":   "Internal server error",
		"message": "Failed to process request",
	})
}

// ---------- Search helpers (mirrors the TS logic) ----------

func searchByGovernorate(term string, data []Municipality) []Municipality {
	lower := strings.ToLower(term)
	var out []Municipality
	for _, m := range data {
		if strings.Contains(strings.ToLower(m.Name), lower) ||
			strings.Contains(strings.ToLower(m.NameAr), lower) {
			out = append(out, m)
		}
	}
	return out
}

func searchByDelegation(term string, data []Municipality) []Municipality {
	lower := strings.ToLower(term)
	var out []Municipality
	for _, m := range data {
		var dels []Delegation
		for _, d := range m.Delegations {
			if strings.Contains(strings.ToLower(d.Name), lower) ||
				strings.Contains(strings.ToLower(d.NameAr), lower) {
				dels = append(dels, d)
			}
		}
		if len(dels) > 0 {
			m.Delegations = dels
			out = append(out, m)
		}
	}
	return out
}

// enhancedSearch: primary search, with fallback to the other type when empty.
func enhancedSearch(term, searchType string, data []Municipality) []Municipality {
	if searchType == "governorate" {
		if r := searchByGovernorate(term, data); len(r) > 0 {
			return r
		}
		return searchByDelegation(term, data)
	}
	if r := searchByDelegation(term, data); len(r) > 0 {
		return r
	}
	return searchByGovernorate(term, data)
}

func filterByPostalCode(pc string, data []Municipality) []Municipality {
	var out []Municipality
	for _, m := range data {
		var dels []Delegation
		for _, d := range m.Delegations {
			if d.PostalCode == pc {
				dels = append(dels, d)
			}
		}
		if len(dels) > 0 {
			m.Delegations = dels
			out = append(out, m)
		}
	}
	return out
}

func sortMunicipalities(data []Municipality, field, order string) {
	sort.SliceStable(data, func(i, j int) bool {
		var a, b string
		if field == "nameAr" {
			a = strings.ToLower(data[i].NameAr)
			b = strings.ToLower(data[j].NameAr)
		} else {
			a = strings.ToLower(data[i].Name)
			b = strings.ToLower(data[j].Name)
		}
		if order == "desc" {
			return a > b
		}
		return a < b
	})
}

// ---------- Geo helpers ----------

func toRad(deg float64) float64 { return deg * math.Pi / 180 }

func haversineDistance(lat1, lng1, lat2, lng2 float64) float64 {
	dLat := toRad(lat2 - lat1)
	dLng := toRad(lng2 - lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

// ---------- Handlers ----------

// GET /api/municipalities
// Query params (all optional, combinable):
//   search, name, delegation, postalCode, sort=name|nameAr, order=asc|desc
func municipalitiesHandler(w http.ResponseWriter, r *http.Request) {
	data, err := loadData()
	if err != nil {
		log.Printf("municipalities loadData error: %v", err)
		writeError(w, http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	results := data

	// Unified `search` takes precedence, then `name`, then `delegation`.
	if s := q.Get("search"); s != "" {
		results = enhancedSearch(s, "governorate", results)
	} else if n := q.Get("name"); n != "" {
		results = enhancedSearch(n, "governorate", results)
	} else if d := q.Get("delegation"); d != "" {
		results = enhancedSearch(d, "delegation", results)
	}

	if pc := q.Get("postalCode"); pc != "" {
		results = filterByPostalCode(pc, results)
	}

	if sf := q.Get("sort"); sf == "name" || sf == "nameAr" {
		order := q.Get("order")
		if order != "desc" {
			order = "asc"
		}
		sortMunicipalities(results, sf, order)
	}

	writeJSON(w, results)
}

// GET /api/municipalities/near?lat=...&lng=...&radius=...
// Returns only localities within radius (km), grouped by governorate.
// Without a valid non-zero lat/lng/radius, the full dataset is returned.
func nearHandler(w http.ResponseWriter, r *http.Request) {
	data, err := loadData()
	if err != nil {
		log.Printf("near loadData error: %v", err)
		writeError(w, http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	userLat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
	userLng, errLng := strconv.ParseFloat(q.Get("lng"), 64)
	radius, errRad := strconv.ParseFloat(q.Get("radius"), 64)

	// Mirrors the JS truthiness check: filter only when all three are valid
	// and non-zero. Otherwise the full dataset is returned.
	if errLat == nil && errLng == nil && errRad == nil &&
		userLat != 0 && userLng != 0 && radius != 0 {

		filtered := make([]Municipality, 0)
		for _, m := range data {
			var dels []Delegation
			for _, d := range m.Delegations {
				if haversineDistance(userLat, userLng, d.Latitude, d.Longitude) <= radius {
					dels = append(dels, d)
				}
			}
			if len(dels) > 0 {
				m.Delegations = dels
				filtered = append(filtered, m)
			}
		}
		data = filtered
	}

	writeJSON(w, data)
}

func main() {
	mux := http.NewServeMux()
	// Register the more specific route first (also safe in Go < 1.22,
	// since "/api/municipalities" is an exact match, not a prefix).
	mux.HandleFunc("/api/municipalities/near", nearHandler)
	mux.HandleFunc("/api/municipalities", municipalitiesHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("tn-municipality-api listening on :%s (data: %s)", port, dataFilePath())
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}