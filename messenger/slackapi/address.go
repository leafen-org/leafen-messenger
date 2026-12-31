package slackapi

import (
	"context"
	"net/http"
)

// Who a call comes from, by address, as the server decided it for the
// request (its proxies read as the server trusts them): what an app's
// tokens may be kept to. A call the server makes itself — of an app's code
// it runs — comes from no address.

type addressKey struct{}

// addressed is a call's context that says the address it came from.
func (api *API) addressed(request *http.Request) context.Context {
	ctx := request.Context()
	if api.Address == nil {
		return ctx
	}
	return WithAddress(ctx, api.Address(request))
}

// WithAddress is a request's context that says the address it came from.
func WithAddress(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, addressKey{}, address)
}

// AddressOf is the address a call came from, "" where none is known.
func AddressOf(ctx context.Context) string {
	address, _ := ctx.Value(addressKey{}).(string)
	return address
}

// ByToken is who an app's token makes a request that is no method's call — a
// file's address opened — as: whom it would call method as, with args, and what
// would refuse that call; false for a request that carries none.
func (api *API) ByToken(request *http.Request, method string, args map[string]any) (any, bool, error) {
	token := tokenOf(request.Header.Get("Authorization"), nil)
	if token == "" || api.Tokens == nil {
		return nil, false, nil
	}
	found, err := api.Tokens(api.addressed(request), token)
	if err == nil {
		err = found.admit(method, args, throughServer(request.Context()))
	}
	if err != nil {
		return nil, true, err
	}
	return found.As, true, nil
}
