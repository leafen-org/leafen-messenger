// Package trial has something done up to where it would do anything: what is
// called on a trial's context looks at all it looks at, and is stopped (Held)
// as it comes to writing the file, asking somewhere outside or ending a
// sign-in. That it came so far is the answer: nothing refuses it. An agent's
// person is asked for no yes that leads nowhere by it (slackapi.API.Would).
//
// Whatever does something a refusal couldn't take back asks Acts right before:
// the file's writes, which are then put back (store.Store.Write), what asks
// another server, what the server does for the messenger (heldChecks), and what
// is kept in memory alone. What isn't only tried is noted there as done by the
// request it is for (nothingdone): one that then finds the file held isn't told
// that it may be sent again.
package trial

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"

	"leafen.org/leafen/internal/nothingdone"
)

// Held is where what is only tried stops.
var Held = errors.New("messenger: only tried")

type key struct{}

// Trial is one trying.
type Trial struct{ came atomic.Bool }

// Of is a context what is called on it only tries on.
func Of(ctx context.Context) (context.Context, *Trial) {
	one := &Trial{}
	return context.WithValue(ctx, key{}, one), one
}

// Came says whether it came to doing something, whatever was answered of it.
func (one *Trial) Came() bool { return one.came.Load() }

// Acts is asked right before something is done, and is Held where it is only
// tried.
func Acts(ctx context.Context) error {
	one, tried := ctx.Value(key{}).(*Trial)
	if !tried {
		nothingdone.Did(ctx)
		return nil
	}
	one.came.Store(true)
	return Held
}

// Only says whether something is only tried, for whatever tells people of what
// is about to be done.
func Only(ctx context.Context) bool {
	_, tried := ctx.Value(key{}).(*Trial)
	return tried
}

// Nowhere is a client that reaches nothing, which who would ask another server
// is given on a trial's context.
var Nowhere = &http.Client{Transport: held{}}

type held struct{}

func (held) RoundTrip(*http.Request) (*http.Response, error) { return nil, Held }
