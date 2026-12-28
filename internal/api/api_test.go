package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestGRPCCheck(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app-ads.txt" {
			_, _ = w.Write([]byte("google.com, pub-0000000000000000, DIRECT, f08c47fec0942fa0\n"))
			return
		}
		_, _ = w.Write([]byte(`<html><body><a href="https://partner.example.com/?utm_source=x">p</a></body></html>`))
	}))
	defer target.Close()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := NewGRPCServer(&SiteQAServer{Client: target.Client()})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	resp, err := CheckViaGRPC(ctx, conn, target.URL)
	if err != nil {
		t.Fatalf("CheckViaGRPC: %v", err)
	}
	if !resp.Report.OK || resp.Report.StatusCode != 200 {
		t.Fatalf("unexpected report: %+v", resp.Report)
	}
	if resp.Report.AffiliateLinks != 1 || resp.Report.MissingRel != 1 {
		t.Errorf("links=%d missingRel=%d, want 1/1", resp.Report.AffiliateLinks, resp.Report.MissingRel)
	}
	if resp.Report.AppAdsTxt != "present" {
		t.Errorf("app-ads.txt = %q", resp.Report.AppAdsTxt)
	}
}

func TestHTTPRoutes(t *testing.T) {
	router := NewRouter(NewStore(), http.DefaultClient)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", w.Code)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/check", nil)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("check without body status = %d, want 400", w.Code)
	}
}
