// Package update finds a newer version of Greenhouse in the GitHub releases of
// its repository, and downloads it. It sends nothing about the user: GitHub
// only sees a request for the latest release. Installing is up to the
// platform (see internal/desktop).
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Repository is where releases are published.
const Repository = "edouardpagnier/greenhouse"

// maxSize bounds a download, in bytes.
const maxSize = 300 << 20

// Release is a version published on GitHub.
type Release struct {
	Version string    `json:"version"` // such as 0.2.0
	Notes   string    `json:"notes"`
	Page    string    `json:"page"` // the release on github.com
	Date    time.Time `json:"date"`
	// Archive and Checksum are the URLs of the zipped app and of its SHA-256.
	Archive  string `json:"-"`
	Checksum string `json:"-"`
}

// Checker asks GitHub for the latest release.
type Checker struct {
	// API is GitHub's API, without a final slash.
	API    string
	Client *http.Client
	// Arch is the processor the app runs on (runtime.GOARCH).
	Arch string
}

// New returns a checker of the real GitHub.
func New(arch string) *Checker {
	return &Checker{API: "https://api.github.com", Arch: arch, Client: &http.Client{
		Timeout: 10 * time.Minute, // a download included
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || !github(r.URL.Host) {
				return errors.New("redirected away from GitHub")
			}
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}}
}

// github tells whether a host is GitHub's: releases are served from another one.
func github(host string) bool {
	return host == "github.com" || host == "api.github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func (c *Checker) get(ctx context.Context, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Greenhouse-updater") // nothing about the user
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub cannot be reached: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, ErrNoRelease
		}
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return resp, nil
}

// ErrNoRelease means that nothing was published yet.
var ErrNoRelease = errors.New("no version is published yet")

// Latest returns the latest release that has an app for this processor.
func (c *Checker) Latest(ctx context.Context) (Release, error) {
	resp, err := c.get(ctx, c.API+"/repos/"+Repository+"/releases/latest")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	var r struct {
		Tag       string    `json:"tag_name"`
		Body      string    `json:"body"`
		Page      string    `json:"html_url"`
		Published time.Time `json:"published_at"`
		Assets    []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return Release{}, fmt.Errorf("GitHub's answer cannot be read: %w", err)
	}
	v := strings.TrimPrefix(r.Tag, "v")
	if _, ok := parse(v); !ok {
		return Release{}, fmt.Errorf("the latest release has no version number: %q", r.Tag)
	}
	rel := Release{Version: v, Notes: cut(r.Body, 4000), Page: r.Page, Date: r.Published}
	urls := map[string]string{}
	for _, a := range r.Assets {
		urls[a.Name] = a.URL
	}
	for _, arch := range []string{c.Arch, "universal"} {
		name := ArchiveName(v, arch)
		if urls[name] != "" && urls[name+".sha256"] != "" {
			rel.Archive, rel.Checksum = urls[name], urls[name+".sha256"]
			break
		}
	}
	if rel.Archive == "" {
		return rel, fmt.Errorf("version %s has no app for this Mac", v)
	}
	return rel, nil
}

// ArchiveName is the name of the zipped app of a release.
func ArchiveName(version, arch string) string {
	return fmt.Sprintf("Greenhouse-%s-%s.zip", version, arch)
}

// Download saves the zipped app in dir, once its SHA-256 matches, and returns
// its path.
func (c *Checker) Download(ctx context.Context, r Release, dir string) (string, error) {
	for _, u := range []string{r.Archive, r.Checksum} {
		if p, err := url.Parse(u); err != nil || p.Scheme != "https" && !strings.HasPrefix(c.API, "http://127.0.0.1") {
			return "", errors.New("the release is not served over HTTPS")
		}
	}
	resp, err := c.get(ctx, r.Checksum)
	if err != nil {
		return "", err
	}
	sum, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(sum))
	if len(fields) == 0 || len(fields[0]) != 64 {
		return "", errors.New("the release has no valid checksum")
	}
	want := strings.ToLower(fields[0])

	resp, err = c.get(ctx, r.Archive)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxSize {
		return "", errors.New("the download is too large")
	}
	path := filepath.Join(dir, ArchiveName(r.Version, "app"))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
	case n > maxSize:
		err = errors.New("the download is too large")
	case hex.EncodeToString(h.Sum(nil)) != want:
		err = errors.New("the download does not match its checksum")
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// Newer reports whether version a comes after b. A version that is not a
// number, such as "dev", is never newer, and anything is newer than it.
func Newer(a, b string) bool {
	x, ok := parse(a)
	if !ok {
		return false
	}
	y, ok := parse(b)
	if !ok {
		return true
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8Start(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }
