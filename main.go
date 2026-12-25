// infergate-chat is a very small chat UI for an OpenAI-compatible gateway
// such as infergate-lite. It serves one HTML page, reverse-proxies /v1/agent/*
// to the orchestrator and the rest of /v1/* to the gateway (so the browser
// needs no CORS setup) and stores saved conversations
// as one JSON file each in a history directory, with their generated images in
// a directory beside it.
//
// Incognito chats are never sent to the history API: they live only in the
// page's memory and vanish when the tab closes.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:3000", "address to serve the UI on")
	gateway := flag.String("gateway", "http://localhost:8080", "base URL of the OpenAI-compatible gateway")
	orchestrator := flag.String("orchestrator", "http://localhost:8090", "base URL of the orchestrator serving /v1/agent/")
	hist := flag.String("history", "", "history directory (default ~/.infergate-chat/history)")
	uiDir := flag.String("ui-dir", "", "serve a built web UI (with its index.html) from this directory instead of the embedded page")
	flag.Parse()

	dir := *hist
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		dir = filepath.Join(home, ".infergate-chat", "history")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	st := store{dir: dir}

	target, err := url.Parse(*gateway)
	if err != nil {
		log.Fatal(err)
	}
	agent, err := url.Parse(*orchestrator)
	if err != nil {
		log.Fatal(err)
	}
	page := embeddedPage()
	if *uiDir != "" {
		if page, err = uiDirPage(*uiDir); err != nil {
			log.Fatalf("-ui-dir: %v", err)
		}
	}
	log.Printf("infergate-chat: http://%s  gateway=%s  orchestrator=%s  history=%s", *listen, *gateway, *orchestrator, dir)
	log.Fatal(http.ListenAndServe(*listen, newHandler(st, target, agent, page)))
}
