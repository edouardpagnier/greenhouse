package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.99.99", true},
		{"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false}, {"0.2.0", "dev", true},
		{"dev", "0.1.0", false}, {"0.2", "0.1.0", false}, {"0.02.0", "0.1.0", false}, {"0.2.0-rc", "0.1.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

type fake struct {
	*httptest.Server
	release string
	archive []byte
	sum     string
}

func newFake(t *testing.T) *fake {
	f := &fake{archive: []byte("zipped app")}
	s := sha256.Sum256(f.archive)
	f.sum = hex.EncodeToString(s[:]) + "  Greenhouse-0.2.0-arm64.zip\n"
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "Greenhouse-updater" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected headers", r.Header)
		}
		switch r.URL.Path {
		case "/repos/" + Repository + "/releases/latest":
			if f.release == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, strings.ReplaceAll(f.release, "URL", f.URL))
		case "/a.zip":
			w.Write(f.archive)
		case "/a.zip.sha256":
			fmt.Fprint(w, f.sum)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

const release = `{"tag_name":"v0.2.0","body":"Notes.","html_url":"https://github.com/x","published_at":"2026-12-15T10:00:00Z","assets":[
{"name":"Greenhouse-0.2.0-arm64.zip","browser_download_url":"URL/a.zip"},
{"name":"Greenhouse-0.2.0-arm64.zip.sha256","browser_download_url":"URL/a.zip.sha256"}]}`

func TestLatestAndDownload(t *testing.T) {
	f := newFake(t)
	c := &Checker{API: f.URL, Client: f.Client(), Arch: "arm64"}
	ctx := context.Background()
	if _, err := c.Latest(ctx); err != ErrNoRelease {
		t.Fatal(err)
	}
	f.release = release
	r, err := c.Latest(ctx)
	if err != nil || r.Version != "0.2.0" || r.Notes != "Notes." || r.Archive != f.URL+"/a.zip" {
		t.Fatal(r, err)
	}
	if _, err := (&Checker{API: f.URL, Client: f.Client(), Arch: "amd64"}).Latest(ctx); err == nil || !strings.Contains(err.Error(), "no app for this Mac") {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, err := c.Download(ctx, r, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "zipped app" {
		t.Fatal(string(b))
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
	f.archive = []byte("something else")
	if _, err := c.Download(ctx, r, dir); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("kept a bad download")
	}
	f.release = strings.Replace(release, "v0.2.0", "latest", 1)
	if _, err := c.Latest(ctx); err == nil {
		t.Fatal("accepted a tag without version")
	}
}

func TestRedirectsStayOnGitHub(t *testing.T) {
	c := New("arm64")
	check := c.Client.CheckRedirect
	for host, ok := range map[string]bool{"github.com": true, "objects.githubusercontent.com": true, "evil.com": false, "github.com.evil.com": false} {
		r, _ := http.NewRequest("GET", "https://"+host+"/x", nil)
		if err := check(r, nil); (err == nil) != ok {
			t.Error(host, err)
		}
	}
	r, _ := http.NewRequest("GET", "http://github.com/x", nil)
	if check(r, nil) == nil {
		t.Error("followed plain HTTP")
	}
}
