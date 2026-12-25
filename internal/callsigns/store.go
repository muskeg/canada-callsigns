package callsigns

import (
	"strings"
	"sync/atomic"
	"time"
)

type Search struct {
	Query         string
	Callsign      string
	Name          string
	City          string
	Province      string
	PostalCode    string
	Club          string
	Qualification string
	Offset        int
	Limit         int
}

type SearchResult struct {
	Records []Record `json:"records"`
	Total   int      `json:"total"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
}

type snapshot struct {
	records        []Record
	byCallsign     map[string]int
	provinceCounts map[string]int
	loadedAt       time.Time
	dataUpdatedAt  *time.Time
}

type Store struct {
	sourceURL string
	current   atomic.Pointer[snapshot]
	refreshMu atomic.Bool
	refreshAt atomic.Int64
	errorMu   atomic.Pointer[refreshError]
}

type refreshError struct {
	message string
}

func NewStore(sourceURL string) *Store {
	return &Store{sourceURL: sourceURL}
}

func (s *Store) Replace(records []Record, loadedAt time.Time, dataUpdatedAt ...time.Time) {
	byCallsign := make(map[string]int, len(records))
	provinceCounts := make(map[string]int)
	for index := range records {
		records[index].Qualifications = qualificationsFor(records[index])
		byCallsign[records[index].Callsign] = index
		if records[index].Province != "" {
			provinceCounts[records[index].Province]++
		}
	}
	data := &snapshot{
		records:        records,
		byCallsign:     byCallsign,
		provinceCounts: provinceCounts,
		loadedAt:       loadedAt,
	}
	if len(dataUpdatedAt) > 0 && !dataUpdatedAt[0].IsZero() {
		updatedAt := dataUpdatedAt[0].UTC()
		data.dataUpdatedAt = &updatedAt
	}
	s.current.Store(data)
	s.refreshAt.Store(loadedAt.UnixNano())
	s.errorMu.Store(nil)
}

func (s *Store) BeginRefresh() bool {
	return s.refreshMu.CompareAndSwap(false, true)
}

func (s *Store) EndRefresh(err error) {
	s.refreshMu.Store(false)
	now := time.Now().UTC()
	s.refreshAt.Store(now.UnixNano())
	if err != nil {
		s.errorMu.Store(&refreshError{message: err.Error()})
	}
}

func (s *Store) Lookup(callsign string) (Record, bool) {
	data := s.current.Load()
	if data == nil {
		return Record{}, false
	}
	index, ok := data.byCallsign[normalized(callsign)]
	if !ok {
		return Record{}, false
	}
	return data.records[index], true
}

func (s *Store) Search(search Search) SearchResult {
	data := s.current.Load()
	result := SearchResult{Limit: search.Limit, Offset: search.Offset, Records: []Record{}}
	if data == nil {
		return result
	}

	query := searchable(strings.TrimSpace(search.Query))
	callsign := normalized(search.Callsign)
	name := searchable(strings.TrimSpace(search.Name))
	city := searchable(strings.TrimSpace(search.City))
	province := normalized(search.Province)
	postalCode := normalized(search.PostalCode)
	club := searchable(strings.TrimSpace(search.Club))
	qualification := normalized(search.Qualification)

	for _, record := range data.records {
		if callsign != "" && !strings.Contains(record.Callsign, callsign) {
			continue
		}
		if name != "" && !containsAny(name, record.FirstName, record.Surname) {
			continue
		}
		if city != "" && !strings.Contains(searchable(record.City), city) {
			continue
		}
		if province != "" && record.Province != province {
			continue
		}
		if postalCode != "" && !strings.HasPrefix(record.PostalCode, postalCode) {
			continue
		}
		if club != "" && !containsAny(club, record.ClubName, record.ClubName2) {
			continue
		}
		if qualification != "" && !hasQualification(record, qualification) {
			continue
		}
		if query != "" && !containsAny(query,
			record.Callsign, record.FirstName, record.Surname, record.AddressLine,
			record.City, record.Province, record.PostalCode, record.ClubName,
			record.ClubName2, record.ClubAddress, record.ClubCity,
			record.ClubProvince, record.ClubPostalCode,
		) {
			continue
		}

		if result.Total >= search.Offset && len(result.Records) < search.Limit {
			result.Records = append(result.Records, record)
		}
		result.Total++
	}
	return result
}

func (s *Store) Metadata() Metadata {
	data := s.current.Load()
	metadata := Metadata{
		SourceURL:         s.sourceURL,
		RefreshInProgress: s.refreshMu.Load(),
	}
	if data != nil {
		metadata.RecordCount = len(data.records)
		metadata.ProvinceCounts = data.provinceCounts
		metadata.LoadedAt = data.loadedAt
		metadata.DataUpdatedAt = data.dataUpdatedAt
	}
	if value := s.refreshAt.Load(); value != 0 {
		metadata.LastRefreshAt = time.Unix(0, value).UTC()
	}
	if refreshErr := s.errorMu.Load(); refreshErr != nil {
		metadata.LastRefreshError = refreshErr.message
	}
	return metadata
}

func (s *Store) Ready() bool {
	return s.current.Load() != nil
}

func containsAny(needle string, values ...string) bool {
	for _, value := range values {
		if strings.Contains(searchable(value), needle) {
			return true
		}
	}
	return false
}

func hasQualification(record Record, qualification string) bool {
	switch qualification {
	case "A":
		return record.QualA != ""
	case "B":
		return record.QualB != ""
	case "C":
		return record.QualC != ""
	case "D":
		return record.QualD != ""
	case "E":
		return record.QualE != ""
	default:
		return false
	}
}
