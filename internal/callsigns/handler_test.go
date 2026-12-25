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
	wantQualifications := []Qualification{
		{Code: "A", Name: "Basic Qualification"},
		{Code: "C", Name: "12 WPM Qualification"},
		{Code: "D", Name: "Advanced Qualification"},
	}
	if len(record.Qualifications) != len(wantQualifications) {
		t.Fatalf("qualifications = %+v, want %+v", record.Qualifications, wantQualifications)
	}
	for index, qualification := range wantQualifications {
		if record.Qualifications[index] != qualification {
			t.Errorf("qualification %d = %+v, want %+v", index, record.Qualifications[index], qualification)
		}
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

func TestMetadataEndpointReportsDataUpdateTime(t *testing.T) {
	updatedAt := time.Date(2026, time.December, 20, 9, 30, 0, 0, time.UTC)
	store := populatedStore(t)
	metadata := store.Metadata()
	store.Replace(populatedRecords(t), metadata.LoadedAt, updatedAt)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/metadata", nil)
	response := httptest.NewRecorder()
	Handler{Store: store}.Routes().ServeHTTP(response, request)

	var body struct {
		DataUpdatedAt time.Time `json:"data_updated_at"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.DataUpdatedAt.Equal(updatedAt) {
		t.Errorf("data_updated_at = %v, want %v", body.DataUpdatedAt, updatedAt)
	}
}

func populatedRecords(t *testing.T) []Record {
	t.Helper()
	records, err := parseRecords(strings.NewReader(sampleData))
	if err != nil {
		t.Fatal(err)
	}
	return records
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
