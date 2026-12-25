package main

import (
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
)

const (
	defaultDataFile = "tn_municipalities.json"
	earthRadiusKm   = 6371.0
)

// ---------------------------------------------------------------------------
// Search / filter / sort
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// Geo
// ---------------------------------------------------------------------------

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

// ---------------------------------------------------------------------------
// Query + response helpers
// ---------------------------------------------------------------------------

func dataFilePath() string {
	if p := os.Getenv("MUNICIPALITIES_DATA_FILE"); p != "" {
		return p
	}
	return defaultDataFile
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	cp := url.Values{}
	for k, vs := range q {
		vals := append([]string(nil), vs...)
		sort.Strings(vals)
		cp[k] = vals
	}
	return cp.Encode() // sorts keys
}

func writeRawJSON(w http.ResponseWriter, body []byte, cacheStatus string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if cacheStatus != "" {
		w.Header().Set("X-Cache", cacheStatus)
	}
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(`{"error":"Internal server error","message":"Failed to process request"}`))
}

func writeNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"error":"Not found","message":"Municipality not found"}`))
}