package main

import (
	"flag"
	"log"
	"net/http"

	"pathshala/backend/internal/api"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	contractsDir := flag.String("contracts", "../contracts", "directory containing JSON contracts")
	flag.Parse()

	server, err := api.NewServer(*contractsDir)
	if err != nil {
		log.Fatalf("initialise server: %v", err)
	}

	log.Printf("Pathshala backend listening on %s", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
