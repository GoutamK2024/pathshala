package main

import (
	"flag"
	"log"
	"net/http"

	"pathshala/backend/internal/api"
	"pathshala/backend/internal/lessonv2"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	contractsDir := flag.String("contracts", "../contracts", "directory containing JSON contracts")
	lessonV2Fixture := flag.String("lesson-v2-fixture", lessonv2.LessonFixture, "v2 lesson fixture filename")
	actionSetV2Fixture := flag.String("action-set-v2-fixture", lessonv2.ActionSetFixture, "v2 action set fixture filename")
	flag.Parse()

	server, err := api.NewServer(api.ServerConfig{
		ContractsDir:       *contractsDir,
		LessonV2Fixture:    *lessonV2Fixture,
		ActionSetV2Fixture: *actionSetV2Fixture,
	})
	if err != nil {
		log.Fatalf("initialise server: %v", err)
	}

	log.Printf("Pathshala backend listening on %s", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
