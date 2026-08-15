package main

import (
	"os"

	"emis-unified-go/internal/httpapi"
	"emis-unified-go/internal/servicehost"
)

func main() { os.Exit(servicehost.Run(httpapi.ProfilePlatform, "platform", 8921)) }
