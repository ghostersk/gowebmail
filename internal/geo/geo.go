// Package geo provides IP geolocation. When a local ipinfo Lite mmdb database
// is loaded (LoadDB) lookups are answered offline from it; otherwise the free
// ip-api.com service is used (no key, 45 requests/minute). Results are cached
// in memory either way.
package geo

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

type GeoResult struct {
	CountryCode string
	Country     string
	Cached      bool
}

type cacheEntry struct {
	result    GeoResult
	fetchedAt time.Time
}

var (
	mu    sync.Mutex
	cache = make(map[string]*cacheEntry)
)

const cacheTTL = 24 * time.Hour

// Test seams.
var (
	ipAPIURL    = "http://ip-api.com/json"
	downloadURL = "https://ipinfo.io/data/ipinfo_lite.mmdb?token=%s"
	dbMu        sync.RWMutex
	mmdb        *maxminddb.Reader
)

// LoadDB opens (or, with an empty path, clears) the local geo database.
func LoadDB(path string) error {
	dbMu.Lock()
	defer dbMu.Unlock()
	if mmdb != nil {
		mmdb.Close()
		mmdb = nil
	}
	if path == "" {
		return nil
	}
	r, err := maxminddb.Open(path)
	if err != nil {
		return err
	}
	mmdb = r
	return nil
}

// Refresh downloads the ipinfo Lite database with the admin's token and
// reloads it. Called at boot when the file is stale/missing and weekly.
func Refresh(token, path string) error {
	resp, err := http.Get(fmt.Sprintf(downloadURL, token))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("geo db download: %s", resp.Status)
	}
	tmp := path + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return LoadDB(path)
}

// Lookup returns the country for an IP address.
// Returns empty strings on failure (private IPs, rate limit, etc.).
func Lookup(ip string) GeoResult {
	// Skip private / loopback
	parsed := net.ParseIP(ip)
	if parsed == nil || isPrivate(parsed) {
		return GeoResult{}
	}

	mu.Lock()
	if e, ok := cache[ip]; ok && time.Since(e.fetchedAt) < cacheTTL {
		mu.Unlock()
		r := e.result
		r.Cached = true
		return r
	}
	mu.Unlock()

	var result GeoResult
	dbMu.RLock()
	db := mmdb
	dbMu.RUnlock()
	if db != nil {
		var rec struct {
			Country     string `maxminddb:"country"`
			CountryCode string `maxminddb:"country_code"`
		}
		if err := db.Lookup(parsed, &rec); err == nil && rec.Country != "" {
			result = GeoResult{Country: rec.Country, CountryCode: strings.ToUpper(rec.CountryCode)}
		}
	} else {
		result = fetchFromAPI(ip)
	}

	mu.Lock()
	cache[ip] = &cacheEntry{result: result, fetchedAt: time.Now()}
	mu.Unlock()
	return result
}

func fetchFromAPI(ip string) GeoResult {
	url := fmt.Sprintf("%s/%s?fields=status,country,countryCode", ipAPIURL, ip)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Printf("geo lookup failed for %s: %v", ip, err)
		return GeoResult{}
	}
	defer resp.Body.Close()

	var data struct {
		Status      string `json:"status"`
		Country     string `json:"country"`
		CountryCode string `json:"countryCode"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.Status != "success" {
		return GeoResult{}
	}
	return GeoResult{
		CountryCode: strings.ToUpper(data.CountryCode),
		Country:     data.Country,
	}
}

func isPrivate(ip net.IP) bool {
	privateRanges := []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
		"127.0.0.0/8", "::1/128", "fc00::/7",
	}
	for _, cidr := range privateRanges {
		_, network, _ := net.ParseCIDR(cidr)
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}
