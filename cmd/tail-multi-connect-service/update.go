package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"golang.org/x/mod/semver"
)

// Set by build.ps1. Unversioned development builds skip the network check.
var releaseVersion string

func (m *manager) watchUpdates(ctx context.Context) {
	if !semver.IsValid(releaseVersion) {
		return
	}
	for {
		delay := time.Hour
		if tag, ok := checkRelease(ctx, "https://api.github.com/repos/bayufanani/tail-multi-connect-go/releases/latest", releaseVersion); ok {
			m.update.Store(tag)
			delay = 24 * time.Hour
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func checkRelease(ctx context.Context, url, current string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var release struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release) != nil {
		return "", false
	}
	tag := release.Tag
	if release.Draft || release.Prerelease || len(tag) > 32 || tag == "" || semver.Canonical(tag) != tag || semver.Prerelease(tag) != "" {
		return "", false
	}
	if semver.Compare(tag, current) <= 0 {
		return "", true
	}
	return tag, true
}
