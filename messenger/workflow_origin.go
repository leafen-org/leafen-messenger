package messenger

import "strings"

// origin is the server's address as links in what a workflow writes carry
// it, "" while none is known.
func (w *web) origin() string {
	for _, origin := range w.origins() {
		return origin
	}
	return ""
}

// origins are the addresses the server is known by, the one links carry first.
func (w *web) origins() []string {
	origins := []string{}
	w.service.mu.RLock()
	server := w.service.notices.server
	w.service.mu.RUnlock()
	if server != nil {
		if origin := server.LinkOrigin(); origin != "" {
			origins = append(origins, strings.TrimRight(origin, "/"))
		}
	}
	if origin, ok := w.seenOrigin.Load().(string); ok {
		origins = append(origins, origin)
	}
	return origins
}
