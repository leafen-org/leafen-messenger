package messenger

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
)

// After the server's address changes, the earlier one sends a browser on to
// the new one for a while. An outside program that calls the messenger there
// is answered there instead: most don't follow a redirect of what they post,
// or leave their token behind on the way, and what they send would be lost
// with nobody told. What a caller holds the address it reached the server by
// against — another server's signature, an OAuth issuer — is said and
// checked as that address (issuerAt).

// postedFromOutside are the first parts of the addresses an outside program
// is handed to post to with no token: an incoming webhook's, a workflow's, a
// response_url and a file's.
var postedFromOutside = map[string]bool{"services": true, "triggers": true, "actions": true, "upload": true, "hosted-uploads": true}

// CalledFromOutside says a request is an outside program's: one with a token
// of the messenger's, one that posts to an address it was handed, a call with
// no sign-in (a token among its arguments, a client's secret), and what
// apps' connections, agents and other servers ask. A person's own screens'
// carry their sign-in, and are sent on, by which they learn the new address.
func CalledFromOutside(request *http.Request) bool {
	authorization := request.Header.Get("Authorization")
	if slackapi.TokenIn(authorization) {
		return true
	}
	first, rest, _ := strings.Cut(strings.TrimPrefix(request.URL.Path, Prefix), "/")
	reads := request.Method == http.MethodGet || request.Method == http.MethodHead
	switch first {
	case "socket", slackMCPPath, strings.TrimSuffix(federationPath, "/"):
		return true
	case ".well-known":
		return rest != ""
	case "api":
		return !reads && !strings.HasPrefix(authorization, "Bearer ")
	}
	return !reads && postedFromOutside[first]
}

// AddressAtOutside says whether outside services have an address of the
// messenger's written at them: an incoming webhook's, or a workflow's a web
// request starts.
func (service *Service) AddressAtOutside(ctx context.Context) (account.AddressAtOutside, error) {
	data := service.Data()
	if data == nil {
		return account.AddressAtOutside{}, errors.New("messenger: not ready")
	}
	webhooks, err := data.HasWebhooks(ctx)
	return account.AddressAtOutside{Webhooks: webhooks}, err
}

// UseEarlierAddress hands the messenger the server's way of telling which of
// its earlier addresses a request came to and is answered at, "" for one that
// came to the address it has now.
func (service *Service) UseEarlierAddress(earlier func(*http.Request) string) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.earlier = earlier
}

// issuerAt is the messenger's address (issuer) as whoever made a request
// reached it: the earlier one it came to, while that forwards here.
func (w *web) issuerAt(request *http.Request) string {
	w.service.mu.RLock()
	earlier := w.service.earlier
	w.service.mu.RUnlock()
	if earlier != nil && request != nil {
		if origin := earlier(request); origin != "" {
			return origin + strings.TrimSuffix(Prefix, "/")
		}
	}
	return w.issuer()
}
