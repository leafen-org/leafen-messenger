// Package slackapi is the messenger's Web API, the same as Slack's: every
// method is POSTed (or fetched) at /messenger/api/<method> with its arguments
// as a form, a multipart form, a query or a JSON body, and every answer is
// HTTP 200 with a JSON object whose "ok" says whether it worked and whose
// "error" names what went wrong. The messenger's own screens call it the same
// way a bot does, so the two never drift apart.
package slackapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/internal/searchengine"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
)

// maxBody is the most a call's body may carry; files go through their own
// upload address, not a method's arguments.
const maxBody = 1 << 20

// Error is a method's refusal, named by its error string.
type Error struct {
	Code string
	// Detail says what was wrong in words, where Slack's answer has a detail
	// (a canvas's content it can't hold); "" for none.
	Detail string
	// Needed and Provided are the scopes a token lacks and has.
	Needed, Provided string
	// Messages say more of what was wrong, as response_metadata.messages.
	Messages []string
	// Errors are what is wrong where, as blocks.validate answers them.
	Errors []map[string]any
	// why is the failure it stands for, where the file wasn't free (Handle).
	why error
}

func (err *Error) Error() string {
	return err.Code
}

func (err *Error) Unwrap() error { return err.why }

// Refuse is the refusal a method answers with.
func Refuse(code string) error {
	return &Error{Code: code}
}

// Result is what a method answers besides "ok".
type Result map[string]any

// Call is one call of a method.
type Call struct {
	Request *http.Request
	// Answering are the headers the call is answered with, nil for one the
	// messenger makes itself.
	Answering http.Header
	// Person is who the call acts as, when Authed.
	Person account.Identity
	Authed bool
	// Args are the call's arguments: strings from a form or a query, JSON
	// values from a JSON body.
	Args map[string]any
	// As is whom the messenger makes a call as itself — for a workflow's
	// step — instead of Person: the messenger's own word for a caller. Such
	// a call has no Request; Address is the server's, "" while none is known.
	As      any
	Address string
	// Token is the app's token a call came with, nil for a person's own
	// sign-in or key; Method is the method called.
	Token  *Token
	Method string
	// Changes says that method changes something (Effect).
	Changes bool
	// Given is that token as it came, for the method that ends it.
	Given string
}

// Effect says whether a method changes what the messenger keeps. Every
// method says it as it is added (Handle): a server that takes no changes of
// its own answers the ones that read (Changes).
type Effect int

const (
	// Reading is a method that only reads.
	Reading Effect = iota + 1
	// Changing is a method that changes something.
	Changing
)

// Method is one of the Web API's methods.
type Method struct {
	Effect Effect
	// Authed says the method refuses a call that carries no person.
	Authed bool
	// MaxBody is the most a call's body may carry when a method takes more
	// than its arguments (a picture); 0 is maxBody.
	MaxBody int64
	Run     func(ctx context.Context, call *Call) (Result, error)
	// guards are the rules in front of it (Guard).
	guards []func(ctx context.Context, call *Call) error
}

// API answers the Web API's methods.
type API struct {
	checks  account.Checks
	methods map[string]Method
	// Tokens finds who an app's token calls as; a refusal for one that is
	// none ("invalid_auth") or no longer works ("token_revoked"). Without it
	// no app calls.
	Tokens func(ctx context.Context, token string) (*Token, error)
	// Address is who a request comes from, the server's word for it ("" for
	// one the server made itself), which Tokens reads with AddressOf.
	Address func(*http.Request) string
	// Who says more of auth.test's caller than their account does: the
	// workspace they are in, and an app's bot.
	Who func(ctx context.Context, call *Call) (Result, error)
	// Own is what the messenger's own addresses on the server begin with,
	// which an app is given whole (Whole).
	Own string
	// Busy says an error is a write the messenger's file wasn't free for,
	// which kept nothing: answered service_unavailable, it may be asked again.
	Busy func(error) bool
	// Shown is a method's answer, as written, as its caller is given it:
	// every answer passes here last, whichever method gave it. nil gives each
	// as it is.
	Shown func(ctx context.Context, call *Call, said []byte) ([]byte, error)
}

// New is the Web API for one server, given the server's checks about a
// person.
func New(checks account.Checks) *API {
	api := &API{checks: checks, methods: map[string]Method{}}
	api.Handle("api.test", Method{Effect: Reading, Run: apiTest})
	api.Handle("auth.test", Method{Authed: true, Effect: Reading, Run: api.authTest})
	return api
}

// Handle adds a method, which says whether it reads or changes.
func (api *API) Handle(name string, method Method) {
	if method.Effect != Reading && method.Effect != Changing {
		panic("slackapi: " + name + " doesn't say whether it reads or changes")
	}
	effects.Store(name, method.Effect)
	run := method.Run
	deletes := deletesByName(name)
	method.Run = func(ctx context.Context, call *Call) (Result, error) {
		if deletes {
			defer keptroom.MakingRoom()()
		}
		if method.Effect == Changing {
			searchengine.LoadKoreanFor(call.Args)
		}
		result, err := run(ctx, call)
		if err != nil && api.Busy != nil && api.Busy(err) {
			return nil, &Error{Code: "service_unavailable", why: err}
		}
		return result, err
	}
	api.methods[name] = method
}

// deletesByName says whether a method deletes something, as its name's last
// word says (chat.delete, bookmarks.folders.remove, admin.conversations.bulkDelete):
// on a full disk it has the room the server keeps for that (keptroom).
func deletesByName(name string) bool {
	last := name[strings.LastIndexByte(name, '.')+1:]
	return strings.HasPrefix(last, "delete") || strings.HasPrefix(last, "remove") || strings.HasSuffix(last, "Delete")
}

// Around puts before in front of a method already handled: it answers in the
// method's place when it says so.
func (api *API) Around(name string, before func(ctx context.Context, call *Call) (Result, bool, error)) {
	method, ok := api.methods[name]
	if !ok {
		panic("slackapi: " + name + " isn't handled")
	}
	run := method.Run
	method.Run = func(ctx context.Context, call *Call) (Result, error) {
		if answer, done, err := before(ctx, call); done {
			return answer, err
		}
		return run(ctx, call)
	}
	api.methods[name] = method
}

// Guard puts a rule in front of a method: a call it refuses, the method isn't
// asked.
func (api *API) Guard(name string, rule func(ctx context.Context, call *Call) error) {
	api.Around(name, func(ctx context.Context, call *Call) (Result, bool, error) {
		err := rule(ctx, call)
		return nil, err != nil, err
	})
	method := api.methods[name]
	method.guards = append(slices.Clone(method.guards), rule)
	api.methods[name] = method
}

// May is what the rules in front of a method (Guard) refuse of a call, which
// isn't made: for one who does its work another way, or tells beforehand
// whether it would be refused.
func (api *API) May(ctx context.Context, name string, as any, args map[string]any) error {
	method, ok := api.methods[name]
	if !ok {
		return &Error{Code: "unknown_method"}
	}
	call := &Call{Args: args, Authed: true, As: as, Method: name, Changes: method.Effect == Changing}
	for at := len(method.guards) - 1; at >= 0; at-- {
		if err := method.guards[at](ctx, call); err != nil {
			return err
		}
	}
	return nil
}

// Names are the methods there are, in order.
func (api *API) Names() []string { return slices.Sorted(maps.Keys(api.methods)) }

// Effect says whether a method only reads, and whether there is one.
func (api *API) Effect(name string) (reads, there bool) {
	method, ok := api.methods[name]
	return method.Effect == Reading, ok
}

// Personal says whether a method is called as someone (Method.Authed); one
// that isn't is an app's proving itself, as nobody.
func (api *API) Personal(name string) bool { return api.methods[name].Authed }

// Do runs a method from within the messenger, as someone it says itself
// (Call.As), its answer's links beginning with address.
func (api *API) Do(ctx context.Context, name string, as any, address string, args map[string]any) (Result, error) {
	method, ok := api.methods[name]
	if !ok {
		return nil, &Error{Code: "unknown_method"}
	}
	return method.Run(ctx, &Call{Args: args, Authed: true, As: as, Address: address, Method: name, Changes: method.Effect == Changing})
}

// Again runs another method for whoever made a call, as they made it.
func (api *API) Again(ctx context.Context, name string, call *Call, args map[string]any) (Result, error) {
	method, ok := api.methods[name]
	if !ok {
		return nil, &Error{Code: "unknown_method"}
	}
	again := *call
	again.Args, again.Method, again.Changes = args, name, method.Effect == Changing
	return method.Run(ctx, &again)
}

func (api *API) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	defer func() {
		if recovered := recover(); recovered != nil {
			guard.Panicked("api "+request.PathValue("method"), recovered)
			answer(response, nil, &Error{Code: "internal_error"})
		}
	}()
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		response.Header().Set("Allow", "GET, POST")
		http.Error(response, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	method, ok := api.methods[request.PathValue("method")]
	if !ok {
		answer(response, nil, &Error{Code: "unknown_method"})
		return
	}
	args, err := readArgs(request, max(maxBody, method.MaxBody))
	if request.MultipartForm != nil {
		// The server removes only its own request's parts, not a copy's.
		defer func() { _ = request.MultipartForm.RemoveAll() }()
	}
	var tooLarge *http.MaxBytesError
	if method.MaxBody > 0 && errors.As(err, &tooLarge) {
		answer(response, nil, &Error{Code: "too_large"})
		return
	}
	if err != nil {
		answer(response, nil, &Error{Code: "invalid_form_data"})
		return
	}
	call := &Call{Request: request, Answering: response.Header(), Args: args, Method: request.PathValue("method"), Changes: method.Effect == Changing}
	call.Person, call.Authed = account.FromRequest(request)
	if token := tokenOf(request.Header.Get("Authorization"), args); token != "" && api.Tokens != nil {
		delete(args, "token")
		found, err := api.Tokens(api.addressed(request), token)
		if err == nil {
			err = found.admit(call.Method, args, throughServer(request.Context()))
		}
		if err != nil {
			answer(response, nil, err)
			return
		}
		call.Token, call.As, call.Person, call.Authed, call.Given = found, found.As, account.Identity{}, true, token
	}
	if method.Authed {
		if !call.Authed {
			answer(response, nil, &Error{Code: "not_authed"})
			return
		}
		if api.checks.MayAct != nil && call.Token == nil {
			mayAct, err := api.checks.MayAct(request.Context(), call.Person.UserID)
			if err != nil {
				failed(call.Method, err)
				answer(response, nil, &Error{Code: "internal_error"})
				return
			}
			if !mayAct {
				answer(response, nil, &Error{Code: "account_inactive"})
				return
			}
		}
	}
	if refusal := RefusedFirst(call); refusal != nil {
		answer(response, nil, refusal)
		return
	}
	result, err := method.Run(request.Context(), call)
	err = told(call, err)
	if err == nil {
		result, err = api.whole(call, result)
	}
	failed(call.Method, err)
	api.tell(request.Context(), response, call, result, err)
}

// failed has an error that is no refusal — answered as internal_error, which
// says nothing of it — told in the server's log.
func failed(method string, err error) {
	var refusal *Error
	if err != nil && !errors.As(err, &refusal) {
		guard.Failed("api "+method, err)
	}
}

// Args reads the arguments a request carries, as the methods do.
func Args(request *http.Request) (map[string]any, error) { return readArgs(request, maxBody) }

// readArgs gathers a call's arguments from its query and its body, which may
// carry most bytes.
func readArgs(request *http.Request, most int64) (map[string]any, error) {
	args := map[string]any{}
	for name, values := range request.URL.Query() {
		args[name] = values[len(values)-1]
	}
	if request.Method != http.MethodPost || request.Body == nil {
		return args, nil
	}
	body := http.MaxBytesReader(nil, request.Body, most)
	mediaType, _, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))
	switch mediaType {
	case "application/json":
		data, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			return args, nil
		}
		fields := map[string]any{}
		if err := json.Unmarshal(data, &fields); err != nil {
			return nil, err
		}
		for name, value := range fields {
			args[name] = value
		}
	case "multipart/form-data":
		request.Body = body
		if err := request.ParseMultipartForm(maxBody); err != nil {
			return nil, err
		}
		for name, values := range request.MultipartForm.Value {
			args[name] = values[len(values)-1]
		}
	default:
		request.Body = body
		if err := request.ParseForm(); err != nil {
			return nil, err
		}
		for name, values := range request.PostForm {
			args[name] = values[len(values)-1]
		}
	}
	return args, nil
}

// apiTest echoes its arguments, failing with the error it is asked for.
func apiTest(_ context.Context, call *Call) (Result, error) {
	args := map[string]any{}
	for name, value := range call.Args {
		if name == "token" {
			continue
		}
		args[name] = value
	}
	result := Result{"args": args}
	if code, ok := call.Args["error"].(string); ok && code != "" {
		return result, Refuse(code)
	}
	return result, nil
}
