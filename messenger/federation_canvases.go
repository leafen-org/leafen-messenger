package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A shared channel's tabs and canvases stay with the server that keeps the
// channel. A copy's people work on them there, as themselves: the copy asks
// its host to run one of a few methods for its person (api.call, signed),
// and keeps which server keeps each canvas it heard of; a canvas's live
// document is the host's room, which the copy joins for its person's screen
// and passes through (canvas_proxy.go).

// keptFile is the canvas or list an answer names.
func keptFile(args map[string]any) string {
	return cmpOr(mcpArg(args, "canvas_id"), mcpArg(args, "list_id"))
}

// registerSharedCanvases has those methods asked of the host when what they
// name is kept on another server.
func (w *web) registerSharedCanvases(api *slackapi.API) {
	for name, what := range remoteMethods {
		if what != aboutConversation && what != aboutFile {
			panic("messenger: " + name + " doesn't say what it is about on another server")
		}
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			return w.elsewhere(ctx, call, name)
		})
	}
}

// readsOnly says one of remoteMethods changes nothing.
func readsOnly(method string) bool {
	switch method[strings.LastIndex(method, ".")+1:] {
	case "list", "info", "get", "getContent", "lookup", "connect", "rules":
		return true
	}
	return false
}

// elsewhere asks a shared channel's host to run a method for the caller when
// the channel or canvas it names is kept there.
func (w *web) elsewhere(ctx context.Context, call *slackapi.Call, method string) (slackapi.Result, bool, error) {
	inside, within := call.As.(caller)
	if within && inside.remote != "" {
		return w.relayed(ctx, inside, call, method)
	}
	if within && readsOnly(method) {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, false, nil
	}
	server := ""
	if id := cmpOr(arg(call, "channel_id"), arg(call, "channel")); id != "" {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil {
			host, ok := w.hostElsewhere(ctx, me.data, channel)
			if ok {
				// A barrier parts this server's people, whom the host knows of
				// none among: what they are told of it is said here (what they
				// write there, by leaving). So is one archived here, whether or
				// not its sharing ended.
				if method == conversationsRulesMethod && (channel.Archived || isRefusal(w.unpartedIn(ctx, me, channel, ""))) {
					return nil, false, nil
				}
			}
			if ok && host.ID == "" {
				return nil, true, slackapi.Refuse("remote_unreachable")
			} else if ok && within {
				// An app or a workflow of this server would change its copy
				// alone.
				return nil, true, slackapi.Refuse("channel_kept_elsewhere")
			} else if ok {
				// A canvas or a list of this server's put at the top of the
				// host's channel stays here.
				if file, access, err := w.givenByID(ctx, me, arg(call, "file_id")); err == nil && method == "conversations.tabs.add" && fileKeeper(file) == "" {
					answer, err := w.tabKeptHere(ctx, me, call, host, channel, file, access)
					return answer, true, err
				}
				server = host.ID
				// Its own people's workspace says whether they may.
				if method == conversationsMpimToPrivateMethod {
					if err := w.mayMakeGroupPrivate(ctx, me); err != nil {
						return nil, true, err
					}
				}
			}
		}
	}
	// The canvas or the list it names, whatever channel is named beside it.
	linked := ""
	if named, keeper := aboutWhich(ctx, me.data, method, call); named != "" && server == "" {
		if server = keeper; server == "" && !within {
			if server = w.linkedKeeper(ctx, me, method, call, named); server != "" {
				linked = named
			}
		}
		call = withoutOrigin(call)
	}
	if server == "" || within {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("channel_not_found")
	}
	about, _ := aboutWhich(ctx, me.data, method, call)
	places, err := namedHolds(ctx, me, cmpOr(arg(call, "channel_id"), arg(call, "channel")), about)
	if err != nil {
		return nil, true, err
	}
	if err := w.refuseAcrossAny(ctx, me, places, cmpOr(connectKind(method), "connect")); err != nil {
		return nil, true, err
	}
	// What their workspaces keep from them of canvases and lists, wherever one is kept.
	if kept := methodKept(method, call.Changes); kept != nil {
		if so, err := anySetting(ctx, me.data, places, kept); err != nil {
			return nil, true, err
		} else if so {
			return nil, true, slackapi.Refuse("restricted_action")
		}
	}
	// Before anything goes there, a comment's files too.
	out, err := w.leaving(ctx, me, known, method, call)
	if err != nil {
		return nil, true, err
	}
	if line := topicLine(method, call); line != "" {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, cmpOr(arg(call, "channel_id"), arg(call, "channel"))); err == nil {
			w.sentWords.note(wordOf(channel.PK, me.user.PK, "said", line), w.now())
		}
	}
	switch method {
	case filesCommentsAddMethod:
		out.call, err = w.filesOnTheWay(ctx, me, known, call, map[string]any{"file": arg(call, "file")})
	case filesCommentsEditMethod:
		out.call, err = w.editedOnTheWay(ctx, me, known, call)
	default:
		out.call, err = w.bringNamed(ctx, me, known, method, call)
	}
	if err != nil {
		return nil, true, err
	}
	answer, err := w.askKeeper(ctx, me, out, nil)
	if err != nil {
		return nil, true, err
	}
	switch method {
	case conversationsTabsListMethod:
		if err := w.ownTabs(ctx, me, server, cmpOr(arg(call, "channel_id"), arg(call, "channel")), answer); err != nil {
			return nil, true, err
		}
	case canvasesInfoMethod, slackListsInfoMethod:
		if err := keptHere(ctx, me, about, answer); err != nil {
			return nil, true, err
		}
		if parted, err := partedOver(ctx, me, known, answer); err != nil {
			return nil, true, err
		} else if parted {
			onlyRead(answer)
		}
	case canvasesConnectMethod:
		reads, err := w.readsThere(ctx, me)
		if err != nil {
			return nil, true, err
		}
		if answer, err = w.canvases.passThrough(me, known, answer, out.reads || reads); err != nil {
			return nil, true, err
		}
	}
	// Met by its link, it is opened and written in as those of its tabs are.
	if linked != "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepRemoteCanvas(linked, server) }); err != nil {
			return nil, true, err
		}
	}
	// The channel is answered as it is here, by its name here.
	if about, ok := answer["channel"].(map[string]any); ok && (method == conversationsSetTopicMethod || method == conversationsSetPurposeMethod) {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, cmpOr(arg(call, "channel_id"), arg(call, "channel"))); err == nil {
			object := conversationObject(me, channel, nil)
			object.Topic, object.Purpose = saidAbout(me, about["topic"], object.Topic), saidAbout(me, about["purpose"], object.Purpose)
			answer["channel"] = object
		}
	}
	return slackapi.Result(answer), true, nil
}

// methodKept is the setting that keeps a method of a canvas or a list from a
// workspace's people, nil for one none does: a canvas's versions, and changing a
// list.
func methodKept(method string, changes bool) func(settings) bool {
	switch {
	case strings.HasPrefix(method, "canvases.versions."):
		return noVersions
	case strings.HasPrefix(method, "slackLists.") && changes:
		return listsRead
	}
	return nil
}

// keptHere has what another server says someone here may do with a canvas or a
// list of its go by what their own workspaces keep from them too.
func keptHere(ctx context.Context, me caller, id string, answer map[string]any) error {
	holds, list := answer, answer["list"] != nil
	if canvas, ok := answer["canvas"].(map[string]any); ok {
		holds = canvas
	}
	places, err := fileHolds(ctx, me, id)
	if err != nil {
		return err
	}
	kind := map[bool]string{true: store.ListFiletype, false: store.CanvasFiletype}[list]
	if kept, err := anySetting(ctx, me.data, places, ownersShare(kind)); err != nil {
		return err
	} else if kept {
		holds["kept_to_owner"] = true
	}
	if list {
		return nil
	}
	for may, kept := range map[string]func(settings) bool{"can_print": func(set settings) bool { return !set.CanvasPrinting }, "can_see_versions": noVersions} {
		// A server from before says nothing of it, and lets them.
		if there, said := holds[may].(bool); said && !there {
			continue
		}
		not, err := anySetting(ctx, me.data, places, kept)
		if err != nil {
			return err
		}
		holds[may] = !not
	}
	kept, err := kindKeptIn(ctx, me, places, "canvas_templates")
	if there, said := holds["can_template"].(bool); !said || there {
		holds["can_template"] = !kept
	}
	return err
}

// askKeeper runs a method on the server that keeps what it is about, as the
// caller (one more thing told with it, the file a tab puts there), and
// answers as this server would: its canvases and lists noted as that
// server's, a list's download by way of here. A canvas's live document is its
// caller's to pass on (passThrough).
func (w *web) askKeeper(ctx context.Context, me caller, out outgoing, file map[string]any) (map[string]any, error) {
	known, method, call, args := out.keeper, out.method, out.call, out.call.Args
	if method == slackListsUpdateMethod {
		// A server from before finds whose list it is by this name alone.
		args = maps.Clone(args)
		args["list_id"] = arg(call, "id")
	}
	asked := map[string]any{"method": method, "args": args, "user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me),
		"workflows": outsiderRuns(ctx, me.data, me.workspace.ID)}}
	if file != nil {
		asked["file"] = file
	}
	answer, err := w.federate(ctx, me.data, known.Address, "api.call", asked)
	if err != nil {
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) {
			return nil, refusal
		}
		return nil, slackapi.Refuse("remote_unreachable")
	}
	delete(answer, "ok")
	w.noteCanvases(ctx, me.data, known.ID, answer)
	if strings.HasPrefix(method, "files.comments.") {
		w.keptComments(ctx, me, known.ID, arg(call, "file"), answer)
	}
	if method == slackListsDownloadGetMethod {
		if answer["download_url"], err = w.hostListAddress(ctx, me, call, mcpArg(answer, "download_url")); err != nil {
			return nil, err
		}
	}
	return answer, nil
}

// topicLine is what a channel's line says as a call sets its topic or
// description, "" for any other call.
func topicLine(method string, call *slackapi.Call) string {
	switch method {
	case "conversations.setTopic":
		topic, _ := call.Args["topic"].(string)
		return aboutLine(channelTopic, topic)
	case "conversations.setPurpose":
		purpose, _ := call.Args["purpose"].(string)
		return aboutLine(channelPurpose, purpose)
	}
	return ""
}

// noteCanvases keeps which server keeps the canvases and lists an answer of
// it names.
func (w *web) noteCanvases(ctx context.Context, data *store.Store, server string, answer map[string]any) {
	files := []string{}
	if id := keptFile(answer); id != "" {
		files = append(files, id)
	}
	tabs, _ := answer["tabs"].([]any)
	for _, one := range tabs {
		tab, _ := one.(map[string]any)
		detail, _ := tab["data"].(map[string]any)
		if id := mcpArg(detail, "file_id"); id != "" {
			files = append(files, id)
		}
	}
	// One of this server's own stays its own.
	files = slices.DeleteFunc(files, func(id string) bool {
		file, err := data.FileByID(ctx, id)
		return !store.RemoteIDOK(id) || err == nil && fileKeeper(file) == ""
	})
	if len(files) == 0 {
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error {
		for _, file := range files {
			if err := writer.KeepRemoteCanvas(file, server); err != nil {
				return err
			}
		}
		return nil
	})
}

// metWithin are the workspaces of the channel a file is met in by someone of
// another server: of those shared with their server they are in, one that lets
// that kind cross, where any does; nil for one they meet in no such channel.
func (w *web) metWithin(ctx context.Context, data *store.Store, server string, user store.User, file store.File, kind string) ([]string, error) {
	stands, err := data.FileStands(ctx, file.PK, file.ID)
	if err != nil {
		return nil, err
	}
	var met []string
	for _, conversation := range stands {
		channel, err := data.ChannelByPK(ctx, user.PK, conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !channel.IsMember || !w.sharedWithServer(ctx, data, channel, server) {
			continue
		}
		within, err := inWorkspaces(ctx, data, channel)
		if err != nil {
			return nil, err
		}
		if len(within) == 0 {
			continue
		}
		if w.connectLets(ctx, caller{data: data, user: user, remote: server, within: within}, "", kind) {
			return within, nil
		}
		if met == nil {
			met = within
		}
	}
	return met, nil
}

// takeCall runs one of remoteMethods for a person of the server asking, on
// a channel shared with it or a canvas of one.
func (w *web) takeCall(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Method string         `json:"method"`
		Args   map[string]any `json:"args"`
		User   struct{ ID, Name, Workflows string }
		// File is a canvas or a list of the asking server's a tab puts here.
		File *keptThere `json:"file"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || remoteMethods[asked.Method] == 0 && !filesAskedOf(asked.Method) {
		return nil, slackapi.Refuse("unknown_method")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	user, err := data.RemoteUserOf(ctx, server, asked.User.ID)
	if err != nil {
		return nil, slackapi.Refuse("not_in_channel")
	}
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
	org, place, within := "", "", []string(nil)
	if id := cmpOr(mcpArg(asked.Args, "channel_id"), mcpArg(asked.Args, "channel")); id != "" {
		pk, err := data.ConversationPK(ctx, id)
		if err != nil {
			return nil, slackapi.Refuse("channel_not_found")
		}
		shared, err := data.SharedServers(ctx, pk)
		if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
			return nil, slackapi.Refuse("channel_not_found")
		}
		channel, err := data.ChannelByPK(ctx, user.PK, pk)
		if err != nil {
			return nil, err
		}
		org, place = channel.Org, firstWorkspace(channel)
		if within, err = inWorkspaces(ctx, data, channel); err != nil {
			return nil, err
		}
	} else if remoteMethods[asked.Method] != aboutConversation {
		for _, id := range namedBy(&slackapi.Call{Args: asked.Args}).files {
			if file, err := data.FileByID(ctx, id); err == nil {
				org = file.Org
				if within, err = w.metWithin(ctx, data, server, user, file, connectKind(asked.Method)); err != nil {
					return nil, err
				}
				break
			}
		}
	}
	if org == "" {
		return nil, slackapi.Refuse("canvas_not_found")
	}
	workspace := store.Workspace{Org: org}
	if all, err := data.Workspaces(ctx); err == nil {
		for _, one := range all {
			if one.Org == org && (place == "" || one.ID == place) {
				workspace = one
				break
			}
		}
	}
	me := caller{data: data, user: user, workspace: workspace, remote: server, within: within}
	if err := w.refuseAcross(ctx, me, workspace.ID, cmpOr(connectKind(asked.Method), "connect")); err != nil {
		return nil, err
	}
	if err := w.refuseFilesAsked(ctx, me, asked.Method, asked.Args); err != nil {
		return nil, err
	}
	if asked.File != nil {
		if err := w.keepTabbed(ctx, me, asked.Method, asked.Args, *asked.File); err != nil {
			return nil, err
		}
	}
	answer, err := w.api.Do(ctx, asked.Method, me, w.origin(), asked.Args)
	if err != nil {
		return nil, err
	}
	said := map[string]any(answer)
	// The asking server's people go by their IDs there.
	if theirs, err := data.TheirIDs(ctx, server); err == nil {
		said, _ = theirIDs(said, theirs).(map[string]any)
		givenAsTheirs(said, theirs)
	}
	return said, nil
}

// takeFileEvent is a change to a canvas or list another server keeps, told
// to those watching it here.
func (w *web) takeFileEvent(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		File  string         `json:"file"`
		Event realtime.Event `json:"event"`
		Title string         `json:"title"`
		Given []string       `json:"given"`
		Yours []string       `json:"yours"`
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.File) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	keeper := "S" + strings.ToUpper(fingerprint(key))
	if server, err := data.RemoteCanvas(ctx, told.File); err != nil || server != keeper {
		return map[string]any{}, nil
	}
	// Who updated it is said in the channels kept here, and told no further.
	if told.Event["type"] == canvasUpdatedEvent {
		w.canvases.updatedThere(ctx, data, keeper, told.File, told.Event, told.Yours)
		return map[string]any{}, nil
	}
	event, ok := eventOf(told.File, told.Event)
	if !ok {
		return map[string]any{}, nil
	}
	w.forgetCalled(ctx, data, keeper, told.File, event)
	event = readAnew(event)
	if watching := w.live.Watchers(told.File); len(watching) > 0 {
		w.live.SendWatching(told.File, watching, event)
	}
	if letters := []rune(told.Title); len(letters) > mostTitle {
		told.Title = string(letters[:mostTitle])
	}
	w.keptThereChanged(ctx, data, keeper, told.File, told.Title, told.Given, event)
	return map[string]any{}, nil
}
