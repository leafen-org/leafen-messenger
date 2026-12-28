package slackapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"

	"leafen.org/leafen/leafen-messenger/messenger/trial"
)

// Would is what a call would be answered where it does nothing: refused, or
// with nothing to do. Its method is run as for the call itself, but stopped as
// it comes to doing something (trial), and nil is answered then.
func (api *API) Would(ctx context.Context, call *Call) (map[string]any, error) {
	method, ok := api.methods[call.Method]
	if !ok {
		return nil, nil
	}
	held, tried := trial.Of(ctx)
	one := *call
	one.Request, one.Args, one.Changes = call.Request.WithContext(held), maps.Clone(call.Args), method.Effect == Changing
	result, err := method.Run(held, &one)
	if tried.Came() {
		return nil, nil
	}
	if refusal := (*Error)(nil); err != nil && !errors.As(err, &refusal) {
		return nil, err
	}
	if err == nil {
		if _, file := result[FileKey].(File); file {
			return nil, nil
		}
		result, err = api.whole(&one, result)
	}
	said, err := api.said(ctx, &one, result, err)
	if err != nil {
		return nil, err
	}
	answer, numbers := map[string]any{}, json.NewDecoder(bytes.NewReader(said))
	numbers.UseNumber()
	return answer, numbers.Decode(&answer)
}
