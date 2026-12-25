package callsigns

import (
	"strings"
	"testing"
	"time"
)

const sampleData = "callsign;first_name;surname;address_line;city;prov_cd;postal_code;qual_a;qual_b;qual_c;qual_d;qual_e;club_name;club_name_2;club_address;club_city;club_prov_cd;club_postal_code\r\n" +
	"va1aa;Bill;McFadden;188 MILLWOOD DRIVE;MIDDLE SACKVILLE;NS;B4E2X8;A;;C;D;;Some Club;;1 Main St;Halifax;NS;B3H1A1\r\n" +
	"VE3ABC;Jean;Example;;;ON;K1A0B1;;;;;E;;;;;;\r\n"

func TestParseRecords(t *testing.T) {
	records, err := parseRecords(strings.NewReader(sampleData))
	if err != nil {
		t.Fatalf("parseRecords() error = %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("len(records) = %d, want 2", len(records))
	}
	if records[0].Callsign != "VA1AA" {
		t.Errorf("callsign = %q, want VA1AA", records[0].Callsign)
	}
	if records[0].ClubName != "Some Club" || records[0].ClubProvince != "NS" {
		t.Errorf("club fields not parsed: %+v", records[0])
	}
	wantQualifications := []Qualification{
		{Code: "A", Name: "Basic Qualification"},
		{Code: "C", Name: "12 WPM Qualification"},
		{Code: "D", Name: "Advanced Qualification"},
	}
	if len(records[0].Qualifications) != len(wantQualifications) {
		t.Fatalf("qualifications = %+v, want %+v", records[0].Qualifications, wantQualifications)
	}
	for index, qualification := range wantQualifications {
		if records[0].Qualifications[index] != qualification {
			t.Errorf("qualification %d = %+v, want %+v", index, records[0].Qualifications[index], qualification)
		}
	}
}

func TestQualificationsForMapsEveryCode(t *testing.T) {
	record := Record{
		QualA: "A",
		QualB: "B",
		QualC: "C",
		QualD: "D",
		QualE: "E",
	}
	want := []Qualification{
		{Code: "A", Name: "Basic Qualification"},
		{Code: "B", Name: "5 WPM Qualification"},
		{Code: "C", Name: "12 WPM Qualification"},
		{Code: "D", Name: "Advanced Qualification"},
		{Code: "E", Name: "Basic with Honours"},
	}

	got := qualificationsFor(record)
	if len(got) != len(want) {
		t.Fatalf("qualificationsFor() = %+v, want %+v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("qualificationsFor()[%d] = %+v, want %+v", index, got[index], want[index])
		}
	}
}

func TestParseRecordsRejectsInvalidHeader(t *testing.T) {
	_, err := parseRecords(strings.NewReader(strings.Replace(sampleData, "first_name", "given_name", 1)))
	if err == nil {
		t.Fatal("parseRecords() error = nil, want header validation error")
	}
}

func TestParseRecordsAllowsLiteralQuotesInUnquotedFields(t *testing.T) {
	data := strings.Replace(sampleData, "188 MILLWOOD DRIVE", "188 \"MILLWOOD\" DRIVE", 1)
	records, err := parseRecords(strings.NewReader(data))
	if err != nil {
		t.Fatalf("parseRecords() error = %v", err)
	}
	if records[0].AddressLine != "188 \"MILLWOOD\" DRIVE" {
		t.Errorf("address = %q", records[0].AddressLine)
	}
}

func TestStoreLookupAndSearch(t *testing.T) {
	records, err := parseRecords(strings.NewReader(sampleData))
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore("https://example.test/data.zip")
	store.Replace(records, time.Now())

	record, ok := store.Lookup("va1aa")
	if !ok || record.FirstName != "Bill" {
		t.Fatalf("Lookup() = %+v, %v", record, ok)
	}

	result := store.Search(Search{Province: "ns", Qualification: "C", Limit: 10})
	if result.Total != 1 || result.Records[0].Callsign != "VA1AA" {
		t.Fatalf("Search() = %+v", result)
	}

	paged := store.Search(Search{Limit: 1, Offset: 1})
	if paged.Total != 2 || len(paged.Records) != 1 || paged.Records[0].Callsign != "VE3ABC" {
		t.Fatalf("paged Search() = %+v", paged)
	}
}
