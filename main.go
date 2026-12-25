package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultDataFile         = "tn_municipalities.json"
	earthRadiusKm           = 6371.0
	defaultResponseCacheTTL = 60 * time.Second
	defaultResponseCacheMax = 256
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

// ---------------------------------------------------------------------------
// Data cache: parses the JSON file, reloads only when mtime/size changes.
// ---------------------------------------------------------------------------

type dataCache struct {
	mu       sync.RWMutex
	filePath string
	loaded   bool
	modTime  time.Time
	size     int64
	data     []Municipality
	version  uint64
}

func (c *dataCache) get() ([]Municipality, uint64, error) {
	fi, err := os.Stat(c.filePath)
	if err != nil {
		return nil, 0, err
	}
	mod := fi.ModTime()
	sz := fi.Size()

	c.mu.RLock()
	if c.loaded && c.modTime.Equal(mod) && c.size == sz {
		d, v := c.data, c.version
		c.mu.RUnlock()
		return d, v, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded && c.modTime.Equal(mod) && c.size == sz {
		return c.data, c.version, nil
	}

	raw, err := os.ReadFile(c.filePath)
	if err != nil {
		return nil, 0, err
	}
	var data []Municipality
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, 0, err
	}
	c.data = data
	c.modTime = mod
	c.size = sz
	c.version++
	c.loaded = true
	return data, c.version, nil
}

// ---------------------------------------------------------------------------
// Response cache: keyed by path + canonical query, TTL + max entries.
// ---------------------------------------------------------------------------

type respEntry struct {
	body    []byte
	expires time.Time
	version uint64
}

type responseCache struct {
	mu      sync.RWMutex
	entries map[string]respEntry
	max     int
	ttl     time.Duration
}

func newResponseCache(max int, ttl time.Duration) *responseCache {
	return &responseCache{entries: make(map[string]respEntry), max: max, ttl: ttl}
}

func (c *responseCache) enabled() bool { return c.ttl > 0 && c.max > 0 }

func (c *responseCache) get(key string, ver uint64) ([]byte, bool) {
	if !c.enabled() {
		return nil, false
	}
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || e.version != ver || time.Now().After(e.expires) {
		return nil, false
	}
	return e.body, true
}

func (c *responseCache) set(key string, body []byte, ver uint64) {
	if !c.enabled() {
		return
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		for len(c.entries) >= c.max {
			for k := range c.entries {
				delete(c.entries, k)
				break
			}
		}
	}
	c.entries[key] = respEntry{body: body, expires: now.Add(c.ttl), version: ver}
}

// ---------------------------------------------------------------------------
// Search / filter / sort helpers (unchanged semantics from the TS port).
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
// HTTP plumbing
// ---------------------------------------------------------------------------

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

type server struct {
	dataCache *dataCache
	respCache *responseCache
}

// GET /api/municipalities
func (s *server) municipalitiesHandler(w http.ResponseWriter, r *http.Request) {
	data, ver, err := s.dataCache.get()
	if err != nil {
		log.Printf("municipalities loadData error: %v", err)
		writeError(w)
		return
	}

	q := r.URL.Query()
	key := "muni?" + canonicalQuery(q)

	if body, ok := s.respCache.get(key, ver); ok {
		writeRawJSON(w, body, "HIT")
		return
	}

	// Copy the outer slice so sorting can't mutate the cached data.
	results := make([]Municipality, len(data))
	copy(results, data)

	if searchTerm := q.Get("search"); searchTerm != "" {
		results = enhancedSearch(searchTerm, "governorate", results)
	} else if nameTerm := q.Get("name"); nameTerm != "" {
		results = enhancedSearch(nameTerm, "governorate", results)
	} else if delTerm := q.Get("delegation"); delTerm != "" {
		results = enhancedSearch(delTerm, "delegation", results)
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

	body, err := json.Marshal(results)
	if err != nil {
		log.Printf("municipalities marshal error: %v", err)
		writeError(w)
		return
	}
	s.respCache.set(key, body, ver)
	writeRawJSON(w, body, "MISS")
}

// GET /api/municipalities/near
func (s *server) nearHandler(w http.ResponseWriter, r *http.Request) {
	data, ver, err := s.dataCache.get()
	if err != nil {
		log.Printf("near loadData error: %v", err)
		writeError(w)
		return
	}

	q := r.URL.Query()
	key := "near?" + canonicalQuery(q)

	if body, ok := s.respCache.get(key, ver); ok {
		writeRawJSON(w, body, "HIT")
		return
	}

	userLat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
	userLng, errLng := strconv.ParseFloat(q.Get("lng"), 64)
	radius, errRad := strconv.ParseFloat(q.Get("radius"), 64)

	results := make([]Municipality, len(data))
	copy(results, data)

	if errLat == nil && errLng == nil && errRad == nil &&
		userLat != 0 && userLng != 0 && radius != 0 {

		filtered := make([]Municipality, 0, len(results))
		for _, m := range results {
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
		results = filtered
	}

	body, err := json.Marshal(results)
	if err != nil {
		log.Printf("near marshal error: %v", err)
		writeError(w)
		return
	}
	s.respCache.set(key, body, ver)
	writeRawJSON(w, body, "MISS")
}

// ---------------------------------------------------------------------------
// New routes
// ---------------------------------------------------------------------------

type municipalityName struct {
	Name   string `json:"Name"`
	NameAr string `json:"NameAr"`
}

func writeNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"error":"Not found","message":"Municipality not found"}`))
}

// GET /api/municipalities/names
// Returns every governorate as { "Name", "NameAr" } only.
func (s *server) namesHandler(w http.ResponseWriter, r *http.Request) {
	data, ver, err := s.dataCache.get()
	if err != nil {
		log.Printf("names loadData error: %v", err)
		writeError(w)
		return
	}

	const key = "muni-names"
	if body, ok := s.respCache.get(key, ver); ok {
		writeRawJSON(w, body, "HIT")
		return
	}

	names := make([]municipalityName, len(data))
	for i, m := range data {
		names[i] = municipalityName{Name: m.Name, NameAr: m.NameAr}
	}

	body, err := json.Marshal(names)
	if err != nil {
		log.Printf("names marshal error: %v", err)
		writeError(w)
		return
	}
	s.respCache.set(key, body, ver)
	writeRawJSON(w, body, "MISS")
}

// GET /api/municipalities/{name}/delegations
// Returns the unique Delegations.Value strings for the given municipality.
// {name} is matched (case-insensitive) against Name, NameAr, or Value.
func (s *server) delegationsHandler(w http.ResponseWriter, r *http.Request) {
	data, ver, err := s.dataCache.get()
	if err != nil {
		log.Printf("delegations loadData error: %v", err)
		writeError(w)
		return
	}

	name := strings.ToLower(strings.TrimSpace(r.PathValue("name")))
	if name == "" {
		writeNotFound(w)
		return
	}

	// Find the governorate by Name, NameAr or Value (case-insensitive).
	idx := -1
	for i := range data {
		m := data[i]
		if strings.ToLower(m.Name) == name ||
			strings.ToLower(m.NameAr) == name ||
			strings.ToLower(m.Value) == name {
			idx = i
			break
		}
	}
	if idx == -1 {
		writeNotFound(w)
		return
	}
	m := data[idx]

	// Cache key keyed on the governorate's canonical Value so lookups via
	// English, Arabic, or Value alias all share one entry.
	key := "muni-delegations:" + strings.ToLower(m.Value)
	if body, ok := s.respCache.get(key, ver); ok {
		writeRawJSON(w, body, "HIT")
		return
	}

	seen := make(map[string]struct{}, len(m.Delegations))
	uniq := make([]string, 0, len(m.Delegations))
	for _, d := range m.Delegations {
		if _, ok := seen[d.Value]; !ok {
			seen[d.Value] = struct{}{}
			uniq = append(uniq, d.Value)
		}
	}
	sort.Strings(uniq)

	body, err := json.Marshal(uniq)
	if err != nil {
		log.Printf("delegations marshal error: %v", err)
		writeError(w)
		return
	}
	s.respCache.set(key, body, ver)
	writeRawJSON(w, body, "MISS")
}

func dataFilePath() string {
	if p := os.Getenv("MUNICIPALITIES_DATA_FILE"); p != "" {
		return p
	}
	return defaultDataFile
}

func main() {
	file := dataFilePath()
	dc := &dataCache{filePath: file}

	ttl := defaultResponseCacheTTL
	if v := os.Getenv("RESPONSE_CACHE_TTL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			ttl = time.Duration(n) * time.Second
		}
	}
	maxEntries := defaultResponseCacheMax
	if v := os.Getenv("RESPONSE_CACHE_MAX_ENTRIES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxEntries = n
		}
	}
	rc := newResponseCache(maxEntries, ttl)

	srv := &server{dataCache: dc, respCache: rc}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/municipalities/near", srv.nearHandler)
	mux.HandleFunc("/api/municipalities/names", srv.namesHandler)
	mux.HandleFunc("/api/municipalities/{name}/delegations", srv.delegationsHandler)
	mux.HandleFunc("/api/municipalities", srv.municipalitiesHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	enabled := "disabled"
	if rc.enabled() {
		enabled = "enabled"
	}
	log.Printf("tn-municipality-api listening on :%s (data: %s, data-cache: on, response-cache: %s ttl=%s max=%d)",
		port, file, enabled, ttl, maxEntries)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}