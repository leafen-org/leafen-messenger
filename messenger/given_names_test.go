package messenger

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"leafen.org/leafen/internal/outbound"
)

// Someone who takes a link to another server, or makes an app, hears of a name
// that leads into the server's network as of one that is no one's: that nothing
// public is there, and no sooner. An administrator taking a link is told at once.
func TestANameInsideIsNotTold(t *testing.T) {
	_, service := serverWith(t)
	w := service.web
	w.appClient, w.tailnetClient = newAppClient(outbound.Public), newAppClient(outbound.Public)
	for what, asks := range map[string]func() error{
		"a link's server": func() error {
			_, err := w.fetchIdentity(t.Context(), "https://localhost:9")
			return err
		},
		"an app's address": func() error {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://localhost:9/", nil)
			if err != nil {
				return err
			}
			_, err = w.outsideClient(t.Context()).Do(request)
			return err
		},
	} {
		if began, err := time.Now(), asks(); !errors.Is(err, errNowhere) || errors.Is(err, errNotPublic) || time.Since(began) < 500*time.Millisecond {
			t.Errorf("%s: %v after %s", what, err, time.Since(began))
		}
	}
	began := time.Now()
	if _, err := w.fetchIdentity(withTailnet(t.Context(), true), "https://localhost:9"); !errors.Is(err, errNotPublic) || time.Since(began) > 500*time.Millisecond {
		t.Errorf("an administrator's link: %v after %s", err, time.Since(began))
	}
}
