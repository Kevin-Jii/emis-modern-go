package main

import (
	"log"
	"net/http"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/httpapi"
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

	log.Printf("manager API listening on %s", cfg.Address())
	log.Printf("Swagger UI: http://%s/swagger/", cfg.Address())
	log.Printf("OpenAPI document: http://%s/docs/openapi.yaml", cfg.Address())
	if err := http.ListenAndServe(cfg.Address(), httpapi.New(cfg, dataStore)); err != nil {
		log.Fatal(err)
	}
}
