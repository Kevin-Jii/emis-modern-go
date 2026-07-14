package frontend

import "embed"

// Assets are served by the Go process so the UI and API share one deployment.
//
//go:embed static/*
var Assets embed.FS
