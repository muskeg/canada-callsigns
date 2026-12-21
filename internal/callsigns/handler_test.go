package callsigns

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func populatedStore(t *testing.T) *Store {
	t.Helper()
	records, err := parseRecords(strings.NewReader(sampleData))
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore("https://example.test/data.zip")
	store.Replace(records, time.Now())
	return store
}

func TestLookupEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/callsigns/va1aa", nil)
	response := httptest.NewRecorder()
	Handler{Store: populatedStore(t)}.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var record Record
	if err := json.NewDecoder(response.Body).Decode(&record); err != nil {
		t.Fatal(err)
	}
	if record.Callsign != "VA1AA" {
		t.Errorf("callsign = %q, want VA1AA", record.Callsign)
	}
}

func TestListEndpointValidatesParameters(t *testing.T) {
	for _, qualification := range []string{"ZZ", "AB"} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/callsigns?qualification="+qualification, nil)
		response := httptest.NewRecorder()
		Handler{Store: populatedStore(t)}.Routes().ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("qualification %q: status = %d, want 400", qualification, response.Code)
		}
	}
}

func TestHealthEndpointWhenNotLoaded(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	Handler{Store: NewStore("https://example.test/data.zip")}.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.Code)
	}
}
