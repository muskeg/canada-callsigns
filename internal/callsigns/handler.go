package callsigns

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

//go:embed openapi.json
var openAPIDocument []byte

//go:embed docs.html
var docsPage []byte

const (
	defaultLimit = 50
	maxLimit     = 500
)

type Handler struct {
	Store *Store
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /docs", h.docs)
	mux.HandleFunc("GET /openapi.json", h.openAPI)
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/v1/callsigns", h.list)
	mux.HandleFunc("GET /api/v1/callsigns/{callsign}", h.lookup)
	mux.HandleFunc("GET /api/v1/metadata", h.metadata)
	return mux
}

func (h Handler) docs(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(docsPage)
}

func (h Handler) openAPI(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Access-Control-Allow-Origin", "*")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(openAPIDocument)
}

func (h Handler) lookup(writer http.ResponseWriter, request *http.Request) {
	callsign, err := url.PathUnescape(request.PathValue("callsign"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "invalid callsign path")
		return
	}
	record, ok := h.Store.Lookup(callsign)
	if !ok {
		writeError(writer, http.StatusNotFound, "callsign not found")
		return
	}
	writeJSON(writer, http.StatusOK, record)
}

func (h Handler) list(writer http.ResponseWriter, request *http.Request) {
	limit, err := positiveInt(request.URL.Query().Get("limit"), defaultLimit, maxLimit)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	offset, err := positiveInt(request.URL.Query().Get("offset"), 0, 1_000_000)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}

	qualification := strings.ToUpper(strings.TrimSpace(request.URL.Query().Get("qualification")))
	if qualification != "" && (len(qualification) != 1 || !strings.ContainsRune("ABCDE", rune(qualification[0]))) {
		writeError(writer, http.StatusBadRequest, "qualification must be one of A, B, C, D, or E")
		return
	}

	query := request.URL.Query()
	result := h.Store.Search(Search{
		Query:         query.Get("q"),
		Callsign:      query.Get("callsign"),
		Name:          query.Get("name"),
		City:          query.Get("city"),
		Province:      query.Get("province"),
		PostalCode:    query.Get("postal_code"),
		Club:          query.Get("club"),
		Qualification: qualification,
		Offset:        offset,
		Limit:         limit,
	})
	writeJSON(writer, http.StatusOK, result)
}

func (h Handler) metadata(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, h.Store.Metadata())
}

func (h Handler) health(writer http.ResponseWriter, _ *http.Request) {
	metadata := h.Store.Metadata()
	if !h.Store.Ready() {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"status": "starting"})
		return
	}
	response := map[string]any{
		"status":         "ok",
		"record_count":   metadata.RecordCount,
		"data_loaded_at": metadata.LoadedAt,
	}
	if metadata.DataUpdatedAt != nil {
		response["data_updated_at"] = metadata.DataUpdatedAt
	}
	writeJSON(writer, http.StatusOK, response)
}

func positiveInt(raw string, defaultValue, maximum int) (int, error) {
	if raw == "" {
		return defaultValue, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("expected a non-negative integer, got %q", raw)
	}
	if value > maximum {
		return 0, fmt.Errorf("value %d exceeds maximum %d", value, maximum)
	}
	return value, nil
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
