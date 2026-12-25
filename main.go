package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

const (
	defaultResponseCacheTTL = 60 * time.Second
	defaultResponseCacheMax = 256
)

type server struct {
	dataCache *dataCache
	respCache *responseCache
}

func (s *server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/municipalities/near", s.nearHandler)
	mux.HandleFunc("/api/municipalities/names", s.namesHandler)
	mux.HandleFunc("/api/municipalities/{name}/delegations", s.delegationsHandler)
	mux.HandleFunc("/api/municipalities", s.municipalitiesHandler)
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
	srv.registerRoutes(mux)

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