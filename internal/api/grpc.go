// Package api exposes the site QA checker over gRPC and HTTP.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Nodesfornoses/site-qa-monitor/internal/checker"
	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding"
)

// JSONCodec lets gRPC carry plain JSON structs without generated protobuf
// stubs (the service descriptor below is written by hand).
type JSONCodec struct{}

func (JSONCodec) Marshal(v any) ([]byte, error)      { return json.Marshal(v) }
func (JSONCodec) Unmarshal(data []byte, v any) error  { return json.Unmarshal(data, v) }
func (JSONCodec) Name() string                        { return "json" }

func init() { encoding.RegisterCodec(JSONCodec{}) }

// CheckRequest is the gRPC request for a single site check.
type CheckRequest struct {
	URL string `json:"url"`
}

// CheckResponse wraps the report returned over gRPC.
type CheckResponse struct {
	Report checker.SiteReport `json:"report"`
}

// BatchCheckRequest checks several urls with a bounded worker pool.
type BatchCheckRequest struct {
	URLs    []string `json:"urls"`
	Workers int      `json:"workers"`
}

// BatchCheckResponse carries the per-site reports.
type BatchCheckResponse struct {
	Reports []checker.SiteReport `json:"reports"`
}

// SiteQAService is the gRPC service interface.
type SiteQAService interface {
	Check(ctx context.Context, req *CheckRequest) (*CheckResponse, error)
	CheckBatch(ctx context.Context, req *BatchCheckRequest) (*BatchCheckResponse, error)
}

// SiteQAServer implements SiteQAService with real HTTP checks.
type SiteQAServer struct {
	Client  *http.Client
	Timeout time.Duration
}

func (s *SiteQAServer) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (s *SiteQAServer) Check(ctx context.Context, req *CheckRequest) (*CheckResponse, error) {
	return &CheckResponse{Report: checker.CheckSite(ctx, s.client(), req.URL)}, nil
}

func (s *SiteQAServer) CheckBatch(ctx context.Context, req *BatchCheckRequest) (*BatchCheckResponse, error) {
	workers := req.Workers
	if workers < 1 {
		workers = 4
	}
	return &BatchCheckResponse{Reports: checker.CheckSites(ctx, s.client(), req.URLs, workers)}, nil
}

// SiteQAServiceDesc is a hand-written grpc.ServiceDesc for SiteQAService.
var SiteQAServiceDesc = grpc.ServiceDesc{
	ServiceName: "siteqamonitor.v1.SiteQAService",
	HandlerType: (*SiteQAService)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "Check", Handler: checkHandler},
		{MethodName: "CheckBatch", Handler: checkBatchHandler},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "site_qa_monitor.proto",
}

func checkHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(CheckRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(SiteQAService).Check(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/siteqamonitor.v1.SiteQAService/Check"}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(SiteQAService).Check(ctx, req.(*CheckRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func checkBatchHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(BatchCheckRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(SiteQAService).CheckBatch(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/siteqamonitor.v1.SiteQAService/CheckBatch"}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(SiteQAService).CheckBatch(ctx, req.(*BatchCheckRequest))
	}
	return interceptor(ctx, in, info, handler)
}

// NewGRPCServer builds a grpc.Server with the JSON codec registered.
func NewGRPCServer(svc SiteQAService) *grpc.Server {
	s := grpc.NewServer(grpc.ForceServerCodec(JSONCodec{}))
	s.RegisterService(&SiteQAServiceDesc, svc)
	return s
}

// CheckViaGRPC calls the Check method over a client connection.
func CheckViaGRPC(ctx context.Context, conn *grpc.ClientConn, url string) (*CheckResponse, error) {
	var out CheckResponse
	err := conn.Invoke(ctx, "/siteqamonitor.v1.SiteQAService/Check", &CheckRequest{URL: url}, &out,
		grpc.ForceCodec(JSONCodec{}))
	if err != nil {
		return nil, err
	}
	return &out, nil
}
