package main

import (
	"log"
	"os"
	"strings"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	baseURL := strings.TrimSpace(os.Getenv("EMIS_PLATFORM_URL"))
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8921"
	}
	client, err := api.NewClient(baseURL, nil)
	if err != nil {
		log.Fatal(err)
	}
	a := newApp(client, mygoSecretStore{}, loadPreferences())
	mygo.App.WhenReady(func() {
		var window *mygo.Window
		window = mygo.NewWindow(mygo.WindowOptions{
			Title: "EMIS 主身份认证平台", Width: 1280, Height: 800,
			MinWidth: 720, MinHeight: 640, StateKey: "main",
			BackgroundColor: "#0c1b32", Content: ui.View(a.view),
		})
		a.update = window.Update
		a.watch = func(fn func()) { go fn() }
		window.OnClosed(a.stopNotificationStream)
		a.restoreSession()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
