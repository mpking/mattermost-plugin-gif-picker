package main

import "net/http"

func (p *Plugin) handleHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/config":
		p.handleConfig(w, r)
	case "/api/action":
		p.handleAction(w, r)
	default:
		http.NotFound(w, r)
	}
}
