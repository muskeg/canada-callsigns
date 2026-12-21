package callsigns

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	maxArchiveSize = 20 << 20
	maxTextSize    = 20 << 20
)

type Loader struct {
	Client        *http.Client
	SourceURL     string
	Store         *Store
	RetryAttempts int
	RetryDelay    time.Duration
	CurlPath      string
}

type downloadedArchive struct {
	data      []byte
	updatedAt time.Time
}

func (l *Loader) Refresh(ctx context.Context) error {
	if !l.Store.BeginRefresh() {
		return nil
	}

	attempts := max(l.RetryAttempts, 1)
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		err = l.refresh(ctx)
		if err == nil {
			break
		}
		if attempt == attempts || ctx.Err() != nil {
			break
		}
		timer := time.NewTimer(l.RetryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			err = ctx.Err()
			attempt = attempts
		case <-timer.C:
		}
	}
	l.Store.EndRefresh(err)
	return err
}

func (l *Loader) refresh(ctx context.Context) error {
	archive, err := l.downloadArchive(ctx)
	if err != nil {
		return err
	}
	records, archiveUpdatedAt, err := parseArchiveMetadata(archive.data)
	if err != nil {
		return err
	}
	updatedAt := archive.updatedAt
	if updatedAt.IsZero() {
		updatedAt = archiveUpdatedAt
	}
	l.Store.Replace(records, time.Now().UTC(), updatedAt)
	return nil
}

func (l *Loader) downloadArchive(ctx context.Context) (downloadedArchive, error) {
	if l.CurlPath != "" {
		return l.downloadArchiveWithCurl(ctx)
	}
	return l.downloadArchiveWithHTTP(ctx)
}

func (l *Loader) downloadArchiveWithHTTP(ctx context.Context) (downloadedArchive, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, l.SourceURL, nil)
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("create download request: %w", err)
	}
	request.Header.Set("User-Agent", "canada-callsigns/1.0")

	response, err := l.Client.Do(request)
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("download callsign archive: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return downloadedArchive{}, fmt.Errorf("download callsign archive: unexpected HTTP status %s", response.Status)
	}

	archive, err := io.ReadAll(io.LimitReader(response.Body, maxArchiveSize+1))
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("read callsign archive: %w", err)
	}
	if len(archive) > maxArchiveSize {
		return downloadedArchive{}, fmt.Errorf("callsign archive exceeds %d bytes", maxArchiveSize)
	}
	return downloadedArchive{
		data:      archive,
		updatedAt: parseLastModified(response.Header.Get("Last-Modified")),
	}, nil
}

func (l *Loader) downloadArchiveWithCurl(ctx context.Context) (downloadedArchive, error) {
	timeoutSeconds := 120
	if l.Client != nil && l.Client.Timeout > 0 {
		timeoutSeconds = max(int(l.Client.Timeout.Seconds()), 1)
	}
	headers, err := os.CreateTemp("", "canada-callsigns-headers-*")
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("create curl header file: %w", err)
	}
	headerPath := headers.Name()
	defer os.Remove(headerPath)
	if err := headers.Close(); err != nil {
		return downloadedArchive{}, fmt.Errorf("close curl header file: %w", err)
	}

	command := exec.CommandContext(
		ctx,
		l.CurlPath,
		"--fail",
		"--silent",
		"--show-error",
		"--location",
		"--http1.1",
		"--connect-timeout", "15",
		"--max-time", fmt.Sprint(timeoutSeconds),
		"--max-filesize", fmt.Sprint(maxArchiveSize),
		"--user-agent", "canada-callsigns/1.0",
		"--dump-header", headerPath,
		"--",
		l.SourceURL,
	)
	archive, err := command.Output()
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("download callsign archive with curl: %w", err)
	}
	if len(archive) > maxArchiveSize {
		return downloadedArchive{}, fmt.Errorf("callsign archive exceeds %d bytes", maxArchiveSize)
	}
	headerData, err := os.ReadFile(headerPath)
	if err != nil {
		return downloadedArchive{}, fmt.Errorf("read curl headers: %w", err)
	}
	return downloadedArchive{
		data:      archive,
		updatedAt: lastModifiedFromHeaders(string(headerData)),
	}, nil
}

func parseArchive(archive []byte) ([]Record, error) {
	records, _, err := parseArchiveMetadata(archive)
	return records, err
}

func parseArchiveMetadata(archive []byte) ([]Record, time.Time, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("open callsign archive: %w", err)
	}

	for _, file := range reader.File {
		if file.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(file.Name), ".txt") {
			continue
		}
		if file.Name != "amateur_delim.txt" {
			continue
		}
		if file.UncompressedSize64 > maxTextSize {
			return nil, time.Time{}, fmt.Errorf("callsign text exceeds %d bytes", maxTextSize)
		}
		text, err := file.Open()
		if err != nil {
			return nil, time.Time{}, fmt.Errorf("open callsign text: %w", err)
		}
		records, parseErr := parseRecords(text)
		closeErr := text.Close()
		if parseErr != nil {
			return nil, time.Time{}, parseErr
		}
		if closeErr != nil {
			return nil, time.Time{}, fmt.Errorf("close callsign text: %w", closeErr)
		}
		updatedAt := file.Modified
		if updatedAt.IsZero() || updatedAt.Year() < 1980 {
			updatedAt = time.Time{}
		}
		return records, updatedAt, nil
	}
	return nil, time.Time{}, fmt.Errorf("archive does not contain amateur_delim.txt")
}

func parseLastModified(value string) time.Time {
	updatedAt, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}
	}
	return updatedAt.UTC()
}

func lastModifiedFromHeaders(headers string) time.Time {
	var updatedAt time.Time
	scanner := bufio.NewScanner(strings.NewReader(headers))
	for scanner.Scan() {
		name, value, ok := strings.Cut(scanner.Text(), ":")
		if ok && strings.EqualFold(name, "Last-Modified") {
			updatedAt = parseLastModified(strings.TrimSpace(value))
		}
	}
	return updatedAt
}
