package geo

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testDBPath = "../../tests/ipinfo_lite.mmdb"

func TestGeoMMDbLookup(t *testing.T) {
	if _, err := os.Stat(testDBPath); err != nil {
		t.Skip("tests/ipinfo_lite.mmdb not present")
	}
	if err := LoadDB(testDBPath); err != nil {
		t.Fatalf("LoadDB: %v", err)
	}
	defer LoadDB("")
	r := Lookup("8.8.8.8")
	if r.CountryCode != "US" || r.Country != "United States" {
		t.Fatalf("8.8.8.8 = %+v", r)
	}
	if r := Lookup("127.0.0.1"); r.Country != "" || r.CountryCode != "" {
		t.Fatalf("private IP returned %+v", r)
	}
}

func TestGeoRefreshAndFallback(t *testing.T) {
	src, err := os.Open(testDBPath)
	if err != nil {
		t.Skip("tests/ipinfo_lite.mmdb not present")
	}
	defer src.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "tok" {
			w.WriteHeader(403)
			return
		}
		io.Copy(w, src)
	}))
	defer srv.Close()
	downloadURL = srv.URL + "?token=%s"

	dst := filepath.Join("..", "..", "tests", "refresh_probe.mmdb")
	defer os.Remove(dst)
	if err := Refresh("tok", dst); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if err := LoadDB(dst); err != nil {
		t.Fatalf("LoadDB refreshed: %v", err)
	}
	if r := Lookup("1.1.1.1"); r.CountryCode != "AU" {
		t.Fatalf("refreshed db lookup = %+v", r)
	}
	LoadDB("")

	// No database loaded: falls back to the (unreachable) ip-api URL, empty result.
	ipAPIURL = "http://127.0.0.1:1/json"
	mu.Lock()
	cache = map[string]*cacheEntry{}
	mu.Unlock()
	if r := Lookup("8.8.8.8"); r.Country != "" {
		t.Fatalf("fallback without api returned %+v", r)
	}
}