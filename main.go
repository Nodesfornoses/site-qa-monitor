// site-qa-monitor checks live websites for uptime, affiliate-link hygiene
// (rel="sponsored nofollow"), UTM tags and app-ads.txt presence.
//
// One-shot use:
//
//	go run . -sites-file sites.txt -json
//
// Server mode (HTTP :8080 + gRPC :50051):
//
//	go run . -serve
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Nodesfornoses/site-qa-monitor/internal/checker"
)

func main() {
	sitesFlag := flag.String("sites", "", "comma separated list of URLs to check")
	sitesFile := flag.String("sites-file", "", "file with one URL per line")
	timeout := flag.Duration("timeout", 15*time.Second, "per-site HTTP timeout")
	workers := flag.Int("workers", 4, "number of concurrent workers")
	serve := flag.Bool("serve", false, "run the HTTP + gRPC servers")
	grpcAddr := flag.String("grpc-addr", ":50051", "gRPC listen address")
	httpAddr := flag.String("http-addr", ":8080", "HTTP listen address")
	flag.Parse()

	client := &http.Client{Timeout: *timeout}

	if *serve {
		runServers(*httpAddr, *grpcAddr, client)
		return
	}

	sites := collectSites(*sitesFlag, *sitesFile)
	if len(sites) == 0 {
		fmt.Fprintln(os.Stderr, "no sites given: pass -sites or -sites-file")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	reports := checker.CheckSites(ctx, client, sites, *workers)
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(reports); err != nil {
		fmt.Fprintln(os.Stderr, "encode:", err)
		os.Exit(1)
	}
	bad := 0
	for _, r := range reports {
		if !r.OK {
			bad++
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}

func collectSites(csv, file string) []string {
	var sites []string
	if csv != "" {
		for _, s := range strings.Split(csv, ",") {
			if s = strings.TrimSpace(s); s != "" {
				sites = append(sites, s)
			}
		}
	}
	if file != "" {
		f, err := os.Open(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "open sites file:", err)
			os.Exit(2)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			sites = append(sites, line)
		}
	}
	return sites
}
