package callsigns

import (
	"strings"
	"time"
)

const fieldCount = 18

type Record struct {
	Callsign       string `json:"callsign"`
	FirstName      string `json:"first_name"`
	Surname        string `json:"surname"`
	AddressLine    string `json:"address_line,omitempty"`
	City           string `json:"city,omitempty"`
	Province       string `json:"province,omitempty"`
	PostalCode     string `json:"postal_code,omitempty"`
	QualA          string `json:"qual_a,omitempty"`
	QualB          string `json:"qual_b,omitempty"`
	QualC          string `json:"qual_c,omitempty"`
	QualD          string `json:"qual_d,omitempty"`
	QualE          string `json:"qual_e,omitempty"`
	ClubName       string `json:"club_name,omitempty"`
	ClubName2      string `json:"club_name_2,omitempty"`
	ClubAddress    string `json:"club_address,omitempty"`
	ClubCity       string `json:"club_city,omitempty"`
	ClubProvince   string `json:"club_province,omitempty"`
	ClubPostalCode string `json:"club_postal_code,omitempty"`
}

type Metadata struct {
	RecordCount       int            `json:"record_count"`
	ProvinceCounts    map[string]int `json:"province_counts"`
	SourceURL         string         `json:"source_url"`
	LoadedAt          time.Time      `json:"loaded_at"`
	DataUpdatedAt     *time.Time     `json:"data_updated_at,omitempty"`
	LastRefreshAt     time.Time      `json:"last_refresh_at"`
	LastRefreshError  string         `json:"last_refresh_error,omitempty"`
	RefreshInProgress bool           `json:"refresh_in_progress"`
}

func normalized(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func searchable(value string) string {
	return strings.ToUpper(value)
}
