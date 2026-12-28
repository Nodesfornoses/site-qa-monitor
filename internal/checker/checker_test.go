package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckSiteCountsLinksAndRel(t *testing.T) {
	html := `<!doctype html><html><body>
	<a href="/about">About</a>
	<a href="https://partner.example.com/tool?utm_source=site&utm_campaign=x" rel="sponsored nofollow">Partner</a>
	<a href="https://other.example.com/offer?ref=abc">Offer without rel</a>
	<a href="mailto:hi@example.com">mail</a>
	<a href="/page">internal relative</a>
	</body></html>`

	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/app-ads.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("google.com, pub-0000000000000000, DIRECT, f08c47fec0942fa0\n"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(html))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	base = srv.URL

	rep := CheckSite(context.Background(), srv.Client(), base)
	if !rep.OK || rep.StatusCode != 200 {
		t.Fatalf("expected OK 200, got ok=%v status=%d", rep.OK, rep.StatusCode)
	}
	if rep.OutboundLinks != 2 {
		t.Errorf("outbound links = %d, want 2", rep.OutboundLinks)
	}
	if rep.AffiliateLinks != 2 {
		t.Errorf("affiliate links = %d, want 2", rep.AffiliateLinks)
	}
	if rep.MissingRel != 1 {
		t.Errorf("missing rel = %d, want 1", rep.MissingRel)
	}
	if rep.AppAdsTxt != "present" {
		t.Errorf("app-ads.txt = %q, want present", rep.AppAdsTxt)
	}
	if rep.LatencyMs < 0 {
		t.Errorf("latency should be >= 0")
	}
}

func TestCheckSiteMissingAppAds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app-ads.txt" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("<html><body>no links</body></html>"))
	}))
	defer srv.Close()

	rep := CheckSite(context.Background(), srv.Client(), srv.URL)
	if rep.OK != true {
		t.Fatalf("expected ok")
	}
	if rep.AppAdsTxt != "missing" {
		t.Errorf("app-ads.txt = %q, want missing", rep.AppAdsTxt)
	}
	if rep.OutboundLinks != 0 {
		t.Errorf("outbound links = %d, want 0", rep.OutboundLinks)
	}
}

func TestCheckSiteInvalidURL(t *testing.T) {
	rep := CheckSite(context.Background(), http.DefaultClient, "://bad url")
	if rep.OK {
		t.Errorf("expected not ok for invalid url")
	}
	if len(rep.Errors) == 0 || !strings.Contains(rep.Errors[0], "invalid url") {
		t.Errorf("expected invalid url error, got %v", rep.Errors)
	}
}

func TestCheckSitesWorkerPool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app-ads.txt" {
			http.NotFound(w, r)
			return
		}
		time.Sleep(5 * time.Millisecond)
		_, _ = w.Write([]byte("<html><body>ok</body></html>"))
	}))
	defer srv.Close()

	sites := []string{srv.URL, srv.URL, srv.URL, srv.URL, srv.URL}
	reports := CheckSites(context.Background(), srv.Client(), sites, 3)
	if len(reports) != len(sites) {
		t.Fatalf("got %d reports, want %d", len(reports), len(sites))
	}
	for i, r := range reports {
		if !r.OK || r.StatusCode != 200 {
			t.Errorf("report %d not ok: %+v", i, r)
		}
	}
}

func TestCheckSitesRespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reports := CheckSites(ctx, http.DefaultClient, []string{"https://example.com"}, 1)
	if len(reports) != 1 || reports[0].OK {
		t.Fatalf("expected failed report for cancelled context, got %+v", reports)
	}
}
