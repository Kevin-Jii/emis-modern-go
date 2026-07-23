package main

import (
	"log"
	"net/http"
	"time"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/httpapi"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	dataStore, err := store.Open(cfg)
	if err != nil {
		log.Fatalf("open data store: %v", err)
	}
	adapters := integration.NewDisabledAdapters()
	if cfg.Integrations.Print.Enabled {
		printService, printErr := integration.NewChromePrintService(
			cfg.Integrations.Print.ChromePath,
			time.Duration(cfg.Integrations.Print.TimeoutSeconds)*time.Second,
		)
		if printErr != nil {
			log.Printf("document PDF renderer unavailable: %v", printErr)
		} else {
			adapters.Print = printService
			log.Printf("document PDF renderer enabled")
		}
	}

	log.Printf("manager API listening on %s", cfg.Address())
	log.Printf("Swagger UI: http://%s/swagger/", cfg.Address())
	log.Printf("OpenAPI document: http://%s/docs/openapi.yaml", cfg.Address())
	if err := http.ListenAndServe(cfg.Address(), httpapi.NewWithAdapters(cfg, dataStore, adapters)); err != nil {
		log.Fatal(err)
	}
}
