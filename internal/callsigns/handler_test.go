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

func TestOpenAPIEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	response := httptest.NewRecorder()
	Handler{Store: NewStore("https://example.test/data.zip")}.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("OpenAPI response does not allow public cross-origin access")
	}
	var document struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Description string `json:"description"`
		} `json:"info"`
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatalf("decode OpenAPI document: %v", err)
	}
	if document.OpenAPI != "3.1.0" {
		t.Errorf("OpenAPI version = %q, want 3.1.0", document.OpenAPI)
	}
	for _, attribution := range []string{
		"Open Government Licence – Canada",
		"open.canada.ca/en/open-government-licence-canada",
		"Innovation, Science and Economic Development Canada (ISED)",
		"amateur-radio-operator-certificate-services",
	} {
		if !strings.Contains(document.Info.Description, attribution) {
			t.Errorf("OpenAPI description missing attribution %q", attribution)
		}
	}
	for _, path := range []string{"/api/v1/callsigns", "/api/v1/callsigns/{callsign}", "/openapi.json"} {
		if _, ok := document.Paths[path]; !ok {
			t.Errorf("OpenAPI document missing path %q", path)
		}
	}
}

func TestDocsEndpoint(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/docs", nil)
	response := httptest.NewRecorder()
	Handler{Store: NewStore("https://example.test/data.zip")}.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", contentType)
	}
	if !strings.Contains(response.Body.String(), "/openapi.json") {
		t.Error("documentation page does not link to the OpenAPI document")
	}
	for _, attribution := range []string{
		"Open Government Licence – Canada",
		"open.canada.ca/en/open-government-licence-canada",
		"Innovation, Science and Economic Development Canada (ISED)",
		"amateur-radio-operator-certificate-services",
	} {
		if !strings.Contains(response.Body.String(), attribution) {
			t.Errorf("documentation page missing attribution %q", attribution)
		}
	}
}
