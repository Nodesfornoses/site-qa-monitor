package checker

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SiteReport is the result of checking one live website.
type SiteReport struct {
	URL            string   `json:"url"`
	OK             bool     `json:"ok"`
	StatusCode     int      `json:"status_code"`
	LatencyMs      int64    `json:"latency_ms"`
	OutboundLinks  int      `json:"outbound_links"`
	AffiliateLinks int      `json:"affiliate_links"`
	MissingRel     int      `json:"missing_rel"`
	UTMLinks       int      `json:"utm_links"`
	AppAdsTxt      string   `json:"app_ads_txt"`
	Errors         []string `json:"errors,omitempty"`
	CheckedAt      string   `json:"checked_at"`
}

var (
	anchorTagRe = regexp.MustCompile(`(?is)<a\s[^>]*>`)
	hrefRe      = regexp.MustCompile(`(?is)href\s*=\s*["']([^"']+)["']`)
	relRe       = regexp.MustCompile(`(?is)rel\s*=\s*["']([^"']*)["']`)
	utmRe       = regexp.MustCompile(`(?i)(utm_[a-z]+=|ref=|via=|aff=|affiliate=|promo=)`)
)

// CheckSite fetches the site, inspects its links and looks for app-ads.txt.
func CheckSite(ctx context.Context, client *http.Client, site string) SiteReport {
	if client == nil {
		client = http.DefaultClient
	}
	rep := SiteReport{URL: site, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	base, err := url.Parse(site)
	if err != nil || base.Host == "" {
		rep.Errors = append(rep.Errors, "invalid url")
		return rep
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site, nil)
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}
	req.Header.Set("User-Agent", "site-qa-monitor/1.0 (+https://github.com/Nodesfornoses/site-qa-monitor)")
	resp, err := client.Do(req)
	rep.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}
	defer resp.Body.Close()

	rep.StatusCode = resp.StatusCode
	rep.OK = resp.StatusCode >= 200 && resp.StatusCode < 400

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}

	inspectLinks(&rep, string(body), base.Host)
	rep.AppAdsTxt = checkAppAdsTxt(ctx, client, base)
	return rep
}

// inspectLinks counts outbound/affiliate links and flags affiliate links that
// are missing rel="sponsored" or rel="nofollow".
func inspectLinks(rep *SiteReport, html string, siteHost string) {
	siteHost = strings.ToLower(strings.TrimPrefix(siteHost, "www."))
	for _, tag := range anchorTagRe.FindAllString(html, -1) {
		hm := hrefRe.FindStringSubmatch(tag)
		if len(hm) < 2 {
			continue
		}
		href := strings.TrimSpace(hm[1])
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") ||
			strings.HasPrefix(href, "tel:") || strings.HasPrefix(href, "javascript:") {
			continue
		}
		u, err := url.Parse(href)
		if err != nil {
			continue
		}
		if u.Host == "" {
			continue // internal relative link
		}
		host := strings.ToLower(strings.TrimPrefix(u.Host, "www."))
		if host == siteHost {
			continue
		}
		rep.OutboundLinks++
		affiliate := utmRe.MatchString(href)
		if affiliate {
			rep.AffiliateLinks++
			rep.UTMLinks++
		}
		if affiliate || rep.AffiliateLinks > 0 {
			rel := ""
			if rm := relRe.FindStringSubmatch(tag); len(rm) > 1 {
				rel = strings.ToLower(rm[1])
			}
			if !strings.Contains(rel, "nofollow") && !strings.Contains(rel, "sponsored") {
				rep.MissingRel++
			}
		}
	}
}

func checkAppAdsTxt(ctx context.Context, client *http.Client, base *url.URL) string {
	target := *base
	target.Path = "/app-ads.txt"
	target.RawQuery = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "error"
	}
	req.Header.Set("User-Agent", "site-qa-monitor/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "error"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if len(strings.TrimSpace(string(b))) > 0 {
			return "present"
		}
		return "empty"
	}
	return "missing"
}

// CheckSites runs CheckSite over all sites with a bounded worker pool.
func CheckSites(ctx context.Context, client *http.Client, sites []string, workers int) []SiteReport {
	if workers < 1 {
		workers = 1
	}
	if workers > len(sites) && len(sites) > 0 {
		workers = len(sites)
	}
	out := make([]SiteReport, len(sites))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					out[i] = SiteReport{URL: sites[i], Errors: []string{ctx.Err().Error()}}
					continue
				}
				out[i] = CheckSite(ctx, client, sites[i])
			}
		}()
	}
	for i := range sites {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}
