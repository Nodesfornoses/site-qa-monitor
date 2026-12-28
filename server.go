package main

import (
	"log"
	"net"
	"net/http"

	"github.com/Nodesfornoses/site-qa-monitor/internal/api"
)

// runServers starts the gRPC server and the Gin HTTP API and blocks.
func runServers(httpAddr, grpcAddr string, client *http.Client) {
	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Fatalf("grpc listen %s: %v", grpcAddr, err)
	}
	grpcServer := api.NewGRPCServer(&api.SiteQAServer{Client: client})
	go func() {
		log.Printf("gRPC listening on %s", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			log.Printf("grpc serve: %v", err)
		}
	}()

	router := api.NewRouter(api.NewStore(), client)
	log.Printf("HTTP listening on %s", httpAddr)
	if err := http.ListenAndServe(httpAddr, router); err != nil {
		log.Fatalf("http listen %s: %v", httpAddr, err)
	}
}
