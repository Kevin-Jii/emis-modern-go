package main

import (
	"os"

	"emis-unified-go/internal/httpapi"
	"emis-unified-go/internal/servicehost"
)

func main() { os.Exit(servicehost.Run(httpapi.ProfileFirstAid, "firstaid", 8923)) }
