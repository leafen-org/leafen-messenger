package messenger

import (
	"net/http"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// fromWhere carries where a request came from: the kind of device — a phone's
// on Android or iOS, else a computer's —, to the day's use it writes, as the
// analytics count active days by desktop, Android and iOS; and that with its
// address, to whether files may be downloaded there (files_staying.go).
func (w *web) fromWhere(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		ctx := store.WithClient(request.Context(), deviceOf(request.UserAgent()))
		next.ServeHTTP(response, request.WithContext(slackapi.WithAddress(ctx, w.service.clientAddress(request))))
	})
}

func deviceOf(agent string) int {
	switch {
	case strings.Contains(agent, "Android"):
		return store.ClientAndroid
	case strings.Contains(agent, "iPhone") || strings.Contains(agent, "iPad") || strings.Contains(agent, "iOS"):
		return store.ClientIOS
	}
	return store.ClientDesktop
}
