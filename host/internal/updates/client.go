package updates

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

const (
	repository   = "/lucideproxy/opendesk"
	manifestURL  = "https://opendesk.rip/" + manifest.FileName
	downloads    = repository + "/releases/download/v"
	maxRedirects = 5
)

var client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	},
	CheckRedirect: checkRedirect,
}

func checkRedirect(next *http.Request, previous []*http.Request) error {
	if len(previous) > maxRedirects {
		return errors.New("GitHub redirected too many times")
	}
	if !allowed(next.URL) {
		return errors.New("GitHub redirected somewhere unexpected")
	}
	return nil
}

func allowed(target *url.URL) bool {
	if target.Scheme != "https" || target.User != nil {
		return false
	}
	switch target.Host {
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	case "github.com":
		tagged, isDownload := strings.CutPrefix(target.EscapedPath(), downloads)
		version, isManifest := strings.CutSuffix(tagged, "/"+manifest.FileName)
		return isDownload && isManifest && manifest.CheckVersion(version) == nil
	default:
		return false
	}
}

func fetch(ctx context.Context, address string, limit int64, destination io.Writer) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("prepare request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err
		}
		return fmt.Errorf("reach the update service: %w", err)
	}
	return errors.Join(receive(response, limit, destination), response.Body.Close())
}

func receive(response *http.Response, limit int64, destination io.Writer) error {
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the update service answered with status %d", response.StatusCode)
	}
	if response.ContentLength > limit {
		return errors.New("the update service sent more than expected")
	}
	written, err := io.Copy(destination, io.LimitReader(response.Body, limit+1))
	if err != nil {
		return fmt.Errorf("read the update response: %w", err)
	}
	if written > limit {
		return errors.New("the update service sent more than expected")
	}
	return nil
}
