package callsigns

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoaderRefresh(t *testing.T) {
	archive := sampleArchive(t, sampleData)
	updatedAt := time.Date(2026, time.December, 20, 9, 30, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Last-Modified", updatedAt.Format(http.TimeFormat))
		_, _ = writer.Write(archive)
	}))
	defer server.Close()

	store := NewStore(server.URL)
	loader := Loader{Client: server.Client(), SourceURL: server.URL, Store: store}
	if err := loader.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if store.Metadata().RecordCount != 2 {
		t.Fatalf("record count = %d, want 2", store.Metadata().RecordCount)
	}
	if dataUpdatedAt := store.Metadata().DataUpdatedAt; dataUpdatedAt == nil || !dataUpdatedAt.Equal(updatedAt) {
		t.Fatalf("data updated at = %v, want %v", dataUpdatedAt, updatedAt)
	}
}

func TestLoaderUsesArchiveTimestampWithoutLastModifiedHeader(t *testing.T) {
	updatedAt := time.Date(2026, time.December, 18, 7, 0, 0, 0, time.UTC)
	archive := sampleArchiveAt(t, sampleData, updatedAt)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write(archive)
	}))
	defer server.Close()

	store := NewStore(server.URL)
	loader := Loader{Client: server.Client(), SourceURL: server.URL, Store: store}
	if err := loader.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	dataUpdatedAt := store.Metadata().DataUpdatedAt
	if dataUpdatedAt == nil || !dataUpdatedAt.Equal(updatedAt) {
		t.Fatalf("data updated at = %v, want %v", dataUpdatedAt, updatedAt)
	}
}

func TestLoaderOmitsUnknownDataUpdateTime(t *testing.T) {
	archive := sampleArchive(t, sampleData)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write(archive)
	}))
	defer server.Close()

	store := NewStore(server.URL)
	loader := Loader{Client: server.Client(), SourceURL: server.URL, Store: store}
	if err := loader.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if dataUpdatedAt := store.Metadata().DataUpdatedAt; dataUpdatedAt != nil {
		t.Fatalf("data updated at = %v, want omitted", dataUpdatedAt)
	}
}

func TestLoaderFailureRetainsPreviousSnapshot(t *testing.T) {
	records, err := parseRecords(strings.NewReader(sampleData))
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore("https://example.test/data.zip")
	store.Replace(records, time.Now())

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	loader := Loader{Client: server.Client(), SourceURL: server.URL, Store: store, RetryAttempts: 1}

	if err := loader.Refresh(context.Background()); err == nil {
		t.Fatal("Refresh() error = nil, want HTTP status error")
	}
	metadata := store.Metadata()
	if metadata.RecordCount != 2 {
		t.Fatalf("record count = %d, want retained count 2", metadata.RecordCount)
	}
	if metadata.LastRefreshError == "" {
		t.Fatal("last refresh error is empty")
	}
}

func TestLoaderRetriesTransientFailure(t *testing.T) {
	archive := sampleArchive(t, sampleData)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests++
		if requests == 1 {
			http.Error(writer, "try again", http.StatusServiceUnavailable)
			return
		}
		_, _ = writer.Write(archive)
	}))
	defer server.Close()

	store := NewStore(server.URL)
	loader := Loader{
		Client:        server.Client(),
		SourceURL:     server.URL,
		Store:         store,
		RetryAttempts: 2,
	}
	if err := loader.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if requests != 2 {
		t.Fatalf("request count = %d, want 2", requests)
	}
	if store.Metadata().RecordCount != 2 {
		t.Fatalf("record count = %d, want 2", store.Metadata().RecordCount)
	}
}

func sampleArchive(t *testing.T, contents string) []byte {
	return sampleArchiveAt(t, contents, time.Time{})
}

func sampleArchiveAt(t *testing.T, contents string, updatedAt time.Time) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	header := &zip.FileHeader{Name: "amateur_delim.txt", Method: zip.Deflate}
	if !updatedAt.IsZero() {
		header.SetModTime(updatedAt)
	}
	file, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
