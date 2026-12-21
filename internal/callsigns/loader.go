package callsigns

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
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
	records, err := parseArchive(archive)
	if err != nil {
		return err
	}
	l.Store.Replace(records, time.Now().UTC())
	return nil
}

func (l *Loader) downloadArchive(ctx context.Context) ([]byte, error) {
	if l.CurlPath != "" {
		return l.downloadArchiveWithCurl(ctx)
	}
	return l.downloadArchiveWithHTTP(ctx)
}

func (l *Loader) downloadArchiveWithHTTP(ctx context.Context) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, l.SourceURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}
	request.Header.Set("User-Agent", "canada-callsigns/1.0")

	response, err := l.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download callsign archive: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("download callsign archive: unexpected HTTP status %s", response.Status)
	}

	archive, err := io.ReadAll(io.LimitReader(response.Body, maxArchiveSize+1))
	if err != nil {
		return nil, fmt.Errorf("read callsign archive: %w", err)
	}
	if len(archive) > maxArchiveSize {
		return nil, fmt.Errorf("callsign archive exceeds %d bytes", maxArchiveSize)
	}
	return archive, nil
}

func (l *Loader) downloadArchiveWithCurl(ctx context.Context) ([]byte, error) {
	timeoutSeconds := 120
	if l.Client != nil && l.Client.Timeout > 0 {
		timeoutSeconds = max(int(l.Client.Timeout.Seconds()), 1)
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
		"--",
		l.SourceURL,
	)
	archive, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("download callsign archive with curl: %w", err)
	}
	if len(archive) > maxArchiveSize {
		return nil, fmt.Errorf("callsign archive exceeds %d bytes", maxArchiveSize)
	}
	return archive, nil
}

func parseArchive(archive []byte) ([]Record, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("open callsign archive: %w", err)
	}

	for _, file := range reader.File {
		if file.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(file.Name), ".txt") {
			continue
		}
		if file.Name != "amateur_delim.txt" {
			continue
		}
		if file.UncompressedSize64 > maxTextSize {
			return nil, fmt.Errorf("callsign text exceeds %d bytes", maxTextSize)
		}
		text, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("open callsign text: %w", err)
		}
		records, parseErr := parseRecords(text)
		closeErr := text.Close()
		if parseErr != nil {
			return nil, parseErr
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close callsign text: %w", closeErr)
		}
		return records, nil
	}
	return nil, fmt.Errorf("archive does not contain amateur_delim.txt")
}
