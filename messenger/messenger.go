// Package messenger is Leafen's messenger: a service of its own beside the
// documents, which people and the bots they have move over to as they are. It
// answers under /messenger/ — its screens, its Slack-compatible Web API at
// /messenger/api/<method>, and later its incoming webhooks, OAuth and
// Slack-compatible MCP — and it reaches nothing of the documents' code: who a
// request is comes from the account package, which the server fills before this
// package's handler runs, and anything of the documents it shows it asks their
// public API for, as any outside client would (scripts/check-service-boundaries
// keeps the line).
//
// Every build mounts it (internal/servicemount); a program that does not
// register it answers nothing under /messenger/.
package messenger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
	messengerweb "leafen.org/leafen/leafen-messenger/messenger-web"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/huddle"
	"leafen.org/leafen/leafen-messenger/messenger/huddle/media"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Prefix is the path the messenger answers under.
const Prefix = "/messenger/"

// Routes is the messenger's handler for its server, given the server's
// checks about a person; what it answers keeps the messenger's data in the
// file the server opened for it (Data). Its handler sees each request's
// whole path.
func (service *Service) Routes(checks account.Checks) http.Handler {
	mux := http.NewServeMux()
	api := slackapi.New(checks)
	api.Own = Prefix
	api.Busy = func(err error) bool { return errors.Is(err, store.ErrBusy) }
	live := realtime.New()
	live.MayAct = checks.MayAct
	live.SessionAlive = checks.SessionAlive
	service.mu.Lock()
	service.live = live
	service.language, service.inviteAddress, service.emailNotices = checks.Language, checks.InviteAddress, checks.EmailNotices
	service.mayAct = checks.MayAct
	service.mu.Unlock()
	methods := &web{service: service, live: live, checks: heldChecks(checks), people: newPeople(service, live), now: time.Now, loops: loops{opening: service.openings.Now()}}
	methods.openRooms()
	methods.blurs = newBlurredPictures()
	methods.people.secondFactor = checks.SecondFactor
	// The server's administrators come into its first workspace by themselves.
	methods.people.joinsByItself = checks.Administrator
	api.Handle("rtm.connect", slackapi.Method{Authed: true, Effect: slackapi.Reading, Run: methods.people.keptToRules(rtmConnect(api, live))})
	methods.canvases = newCanvasRooms(methods)
	methods.lists = &listKeeper{web: methods}
	methods.api = api
	methods.workflows = newWorkflowEngine(methods)
	methods.outbox = newOutbox(methods)
	methods.loops.run("messenger outbox", methods.outbox.run)
	// Apps are reached on plainly public addresses only, by the rule every
	// outside call of the server goes by; servers known, on a tailnet's
	// shared range too.
	methods.apps, methods.appClient, methods.hostedClient = newApps(methods), newAppClient(outbound.Public), newHostedClient(outbound.Public)
	methods.inside = mux
	methods.tailnetClient = newAppClient(func(address netip.Addr) bool { return outbound.Public(address) || outbound.Shared(address) })
	methods.returns = signinreturn.New(func() time.Time { return methods.now() })
	methods.bridges = newBridges(methods)
	live.Received = methods.heardTyping
	// Nobody hears of what they don't see (guests_hidden.go, named_channels.go).
	live.Shown = methods.shownLive
	live.Given = methods.heardAs
	methods.federation, methods.own = newFederation(methods), &ownFiles{web: methods, wake: make(chan struct{}, 1)}
	live.Heard = func(event realtime.Event) {
		methods.apps.hear(event)
		methods.bridges.hear(event)
		methods.federation.hear(event)
	}
	methods.imports = &importer{web: methods}
	methods.huddles = huddle.New()
	methods.media = media.New()
	methods.media.OnlyHere = checks.OnlyHere
	methods.media.Outside = service.callsOutside()
	methods.huddles.Fell = func(id string) { guard.Go("huddle media end", func() { methods.media.End(context.Background(), id) }) }
	methods.huddles.Asked = live.Asked
	methods.media.In = methods.huddles.Has
	methods.huddles.MayStay, methods.huddles.Left = methods.mayBeInHuddle, func(id, person string) {
		guard.Go("huddle left", func() { methods.huddleLeft(id, person) })
	}
	methods.people.joined = func(ctx context.Context, me caller, channel store.Channel) {
		methods.personJoined(ctx, me, me.user.ID, channel)
	}
	methods.people.arrived = func(ctx context.Context, data *store.Store, workspace store.Workspace, user store.User) {
		methods.mayBeBrought(ctx, data, workspace, []store.User{user})
	}
	accounts := &accountsOff{web: methods}
	methods.people.arrives = accounts.arrives
	service.mu.Lock()
	service.canvases, service.web = methods.canvases, methods
	service.mu.Unlock()
	methods.register(api)
	// What a guest may call is decided once, for every method (guests.go).
	methods.guarded(api)
	api.Shown = methods.answered
	methods.frontlineGuarded(api)
	methods.permitting(api)
	methods.guardPictures(api)
	methods.loops.run("messenger schedule", methods.runSchedule)
	methods.companyGroups = &companyGroups{web: methods}
	methods.loops.run("messenger company groups", methods.companyGroups.run)
	methods.loops.run("messenger accounts turned off", accounts.run)
	methods.loops.run("messenger apps", methods.apps.run)
	methods.looks = &fileLooks{web: methods}
	methods.loops.run("messenger files looked over", methods.looks.run)
	methods.loops.once("messenger imports resumed", methods.imports.resume)
	methods.loops.once("messenger huddles ended", methods.endHuddles)
	methods.loops.run("messenger huddles gone over", methods.goOverHuddles)
	methods.loops.once("messenger hosted functions ended", methods.endHostedLeft)
	methods.loops.run("messenger bridges", methods.bridges.run)
	methods.loops.run("shared channels resumed", methods.federation.run)
	methods.loops.run("messenger own files brought", methods.own.run)
	methods.loops.once("messenger calls' settings read", func() { methods.media.Look(methods.loops.ctx()) })
	context.AfterFunc(methods.loops.ctx(), methods.media.Stop)
	mux.HandleFunc(Prefix+"upload/{id}", methods.serveUpload)
	mux.HandleFunc(Prefix+"hosted-uploads/{key}", methods.serveHostedUpload)
	mux.Handle("GET "+Prefix+"files-pub/{key}", methods.fromWhere(http.HandlerFunc(methods.servePublicPage)))
	mux.Handle("GET "+Prefix+"files-pub/{key}/{name}", methods.fromWhere(http.HandlerFunc(methods.servePublicFile)))
	mux.HandleFunc(Prefix+"photos/{key}", methods.servePhoto)
	mux.HandleFunc("GET "+Prefix+"entity-previews/{key}", methods.serveEntityPreview)
	mux.HandleFunc(Prefix+"name-recordings/{key}", methods.serveNameRecording)
	mux.HandleFunc(Prefix+"emoji/{key}", methods.serveEmoji)
	mux.Handle(Prefix+"exports/{id}/{name}", methods.fromWhere(http.HandlerFunc(methods.serveList)))
	mux.HandleFunc(Prefix+"workspace-exports/{team}/{name}", methods.serveWorkspaceExport)
	mux.HandleFunc(Prefix+"discovery/{id}/{name}", methods.serveDiscovery)
	mux.Handle(Prefix+"workflow-answers/{id}/{name}", methods.fromWhere(http.HandlerFunc(methods.serveAnswers)))
	mux.HandleFunc(Prefix+"triggers/{link}/{secret}", methods.serveTrigger)
	mux.Handle(Prefix+"api/{method}", methods.seen(methods.fromWhere(api)))
	// Slack's own MCP server, as the messenger answers it (slack_mcp.go).
	mux.Handle(Prefix+slackMCPPath, methods.seen(methods.fromWhere(methods.slackMCP(api))))
	mux.Handle("GET "+Prefix+".well-known/oauth-protected-resource", methods.seen(http.HandlerFunc(methods.serveSlackMCPResource)))
	mux.Handle("GET "+Prefix+".well-known/oauth-authorization-server", methods.seen(http.HandlerFunc(methods.serveSlackMCPAuthorization)))
	// Other Leafen servers it shares channels with (federation.go).
	mux.Handle("GET "+Prefix+".well-known/leafen-messenger", methods.seen(http.HandlerFunc(methods.serveIdentity)))
	mux.Handle("POST "+Prefix+federationPath+"{op}", methods.seen(http.HandlerFunc(methods.serveFederation)))
	mux.Handle("GET "+Prefix+federationPath+"files/{id}", methods.seen(http.HandlerFunc(methods.serveFederatedFile)))
	mux.Handle(Prefix+"api/", methods.fromWhere(api))
	mux.HandleFunc("GET "+Prefix+"audit/v1/{what}", methods.serveAudit)
	mux.Handle(Prefix+"rtm", methods.fromWhere(live))
	mux.Handle(Prefix+"socket", methods.apps)
	mux.Handle(Prefix+"huddle", methods.huddles)
	mux.Handle(Prefix+"huddle/media/", methods.media.Handler(Prefix+"huddle/media/"))
	mux.HandleFunc(Prefix+"services/{team}/{hook}/{secret}", methods.serveWebhook)
	mux.HandleFunc("GET "+Prefix+"external/auth/callback", methods.serveAuthReturn)
	mux.HandleFunc("POST "+Prefix+"external/auth/callback", methods.serveAuthReturn)
	mux.HandleFunc(Prefix+"actions/{id}", methods.serveResponse)
	mux.Handle("GET "+Prefix+"openid/connect/keys", methods.seen(http.HandlerFunc(methods.serveOIDCKeys)))
	mux.Handle("GET "+Prefix+".well-known/openid-configuration", methods.seen(http.HandlerFunc(methods.serveOIDCConfig)))
	mux.Handle(Prefix+"canvases/{room}", methods.canvases)
	pages := screens{dist: messengerweb.Dist()}
	mux.Handle(filesPath+"{id}/{name}", methods.fromWhere(methods.serveFile(pages)))
	mux.HandleFunc(Prefix+"{domain}", methods.serveDomain(pages))
	mux.Handle(Prefix, pages)
	return service.counted(mux)
}

// counted counts the requests under way, but for those that become a live
// connection (the live line, an app's, a huddle, a canvas's room), which the
// file's closing ends (liveLine). What other servers answer one of them
// holds its room until it is answered.
func (service *Service) counted(next http.Handler) http.Handler {
	opening := service.openings.Now()
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Upgrade") == "" {
			service.inFlight.Add(1)
			defer service.inFlight.Add(-1)
			ctx, done := usingAnswers(request.Context())
			defer done()
			request = request.WithContext(ctx)
		} else {
			line := &liveLine{ResponseWriter: response, opening: opening}
			defer line.left()
			response = line
		}
		next.ServeHTTP(response, request)
	})
}

// Shutdown is the messenger's part of the server's stop, once the server
// takes no more requests: those under way end — each writes down what is to
// go out for its changes (outbox.go) before it answers — and what still
// waits in memory is written, until ctx ends; its loops begin nothing more.
// The server's stop list calls it before the server's listener closes.
func (service *Service) Shutdown(ctx context.Context) error {
	service.openings.Now().Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for service.inFlight.Load() > 0 {
		select {
		case <-ctx.Done():
			return fmt.Errorf("messenger: %d requests still under way as the server stopped", service.inFlight.Load())
		case <-tick.C:
		}
	}
	service.mu.RLock()
	methods := service.web
	service.mu.RUnlock()
	if methods == nil {
		return nil
	}
	methods.outbox.keep(ctx)
	if left := methods.outbox.left(); left > 0 {
		return fmt.Errorf("messenger: %d changes to go out not written as the server stopped", left)
	}
	return nil
}

// StoreTaken writes to the messenger's file what it took and holds in memory
// to write in a moment — the canvases open now, and what goes out to other
// servers — while it goes on (app.Service's StoreTaken).
func (service *Service) StoreTaken(ctx context.Context) error {
	service.mu.RLock()
	methods := service.web
	service.mu.RUnlock()
	if methods == nil {
		return nil
	}
	canvases := methods.canvases.storeTaken(ctx)
	methods.outbox.keep(ctx)
	if left := methods.outbox.left(); canvases > 0 || left > 0 {
		return fmt.Errorf("messenger: %d canvases and %d changes to go out not written", canvases, left)
	}
	return nil
}

// ChangedSince is the messages of a messenger.db sent since a moment, each by
// its conversation and time (app.Service's ChangedSince).
func ChangedSince(ctx context.Context, data *sql.DB, since time.Time) ([]string, error) {
	return datafiles.Texts(ctx, data, `SELECT conversation || ' ' || ts FROM messages WHERE ts > ?`, since.UnixMicro())
}
