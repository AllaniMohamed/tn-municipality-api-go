package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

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

// GET /api/municipalities/names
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