package callsigns

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

var expectedHeader = []string{
	"callsign", "first_name", "surname", "address_line", "city", "prov_cd",
	"postal_code", "qual_a", "qual_b", "qual_c", "qual_d", "qual_e",
	"club_name", "club_name_2", "club_address", "club_city", "club_prov_cd",
	"club_postal_code",
}

func parseRecords(reader io.Reader) ([]Record, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("read header: %w", err)
		}
		return nil, fmt.Errorf("read header: empty source")
	}
	header := strings.Split(strings.TrimSuffix(scanner.Text(), "\r"), ";")
	if len(header) != fieldCount {
		return nil, fmt.Errorf("unexpected header field count: got %d, want %d", len(header), fieldCount)
	}
	header[0] = strings.TrimPrefix(header[0], "\uFEFF")
	for index := range expectedHeader {
		if strings.TrimSpace(header[index]) != expectedHeader[index] {
			return nil, fmt.Errorf("unexpected header field %d: got %q, want %q", index+1, header[index], expectedHeader[index])
		}
	}

	records := make([]Record, 0, 90_000)
	for line := 2; scanner.Scan(); line++ {
		text := strings.TrimSuffix(scanner.Text(), "\r")
		if text == "" {
			continue
		}
		fields := strings.Split(text, ";")
		if len(fields) != fieldCount {
			return nil, fmt.Errorf("parse line %d: got %d fields, want %d", line, len(fields), fieldCount)
		}

		record := Record{
			Callsign:       normalized(fields[0]),
			FirstName:      strings.TrimSpace(fields[1]),
			Surname:        strings.TrimSpace(fields[2]),
			AddressLine:    strings.TrimSpace(fields[3]),
			City:           strings.TrimSpace(fields[4]),
			Province:       normalized(fields[5]),
			PostalCode:     normalized(fields[6]),
			QualA:          normalized(fields[7]),
			QualB:          normalized(fields[8]),
			QualC:          normalized(fields[9]),
			QualD:          normalized(fields[10]),
			QualE:          normalized(fields[11]),
			ClubName:       strings.TrimSpace(fields[12]),
			ClubName2:      strings.TrimSpace(fields[13]),
			ClubAddress:    strings.TrimSpace(fields[14]),
			ClubCity:       strings.TrimSpace(fields[15]),
			ClubProvince:   normalized(fields[16]),
			ClubPostalCode: normalized(fields[17]),
		}
		if record.Callsign == "" {
			return nil, fmt.Errorf("parse line %d: callsign is empty", line)
		}
		record.Qualifications = qualificationsFor(record)
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read records: %w", err)
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("source contains no callsign records")
	}
	return records, nil
}
