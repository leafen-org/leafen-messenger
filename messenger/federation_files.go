package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A shared channel's files stay with the server that keeps them: a copy
// keeps each as a file brought over by the same ID, marked as its host's
// ("leafen-host:<server>/<file>"), and opening it fetches its bytes from the
// host, signed, which gives them only to a server a channel it is on is
// shared with, or whose people put it there.

const hostFilePrefix = "leafen-host:"

// hostFile is a host's file a copy here keeps, to be read from the host, and
// the host.
func (w *web) hostFile(ctx context.Context, data *store.Store, file store.File) (*hostBytes, store.RemoteServer, error) {
	server, id, _ := strings.Cut(strings.TrimPrefix(file.URL, hostFilePrefix), "/")
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return nil, known, err
	}
	bytes := &hostBytes{ctx: ctx}
	bytes.ask = func(from int64) (*http.Response, error) {
		asked, err := w.signedRequest(bytes.ctx, data, http.MethodGet, known.Address, "files/"+id, nil)
		if err != nil {
			return nil, err
		}
		if from > 0 {
			asked.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		}
		return w.clientFor(bytes.ctx, data, known.Address).Do(asked)
	}
	return bytes, known, nil
}

// serveHostFile answers a host's file a copy here keeps: its bytes, fetched
// from the host. One kept here too (own_files.go) is read here where the host
// doesn't answer, or isn't asked any more.
func (w *web) serveHostFile(response http.ResponseWriter, request *http.Request, file store.File) {
	if file.Apart {
		w.serveKept(response, request, ownKept(file), func() {})
		return
	}
	data := w.service.Data()
	bytes, known, err := w.hostFile(request.Context(), data, file)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	// Nothing is asked of a host while either address is read on the way: the reader is told why, with the one step.
	if code := w.plainWith(known.Address); code != "" && file.OwnKey != "" {
		w.serveKept(response, request, ownKept(file), func() {})
		return
	} else if code != "" {
		plainServed(response, code)
		return
	}
	defer bytes.Close()
	var plain hostSaidPlain
	switch err := bytes.begin(); {
	case errors.Is(err, store.ErrNotFound):
		http.NotFound(response, request)
		return
	case err != nil && file.OwnKey != "":
		w.serveKept(response, request, ownKept(file), func() {})
		return
	case errors.As(err, &plain):
		plainServed(response, plain.code)
		return
	case err != nil:
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
		return
	}
	// What it is and whether it opens here or is only saved is this
	// server's to say, as of any file: its host's word for it, which anyone
	// there chose, is no more than a name's ending.
	response.Header().Set("Cache-Control", fileKeptFor(request))
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype}, request.URL.Query().Get("download") != "", bytes); err != nil {
		response.Header().Del("Cache-Control")
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
	}
}

// serveFederatedFile gives another server a file of a channel shared with it,
// and one its own people put up here even once none is.
func (w *web) serveFederatedFile(response http.ResponseWriter, request *http.Request) {
	if w.plainWith("") == plainHere {
		http.Error(response, plainHere, http.StatusForbidden)
		return
	}
	held := w.requestsRooms.hold("")
	_, from, key, err := w.verify(request, held, strangerBody, nil)
	held.letGo()
	if err != nil {
		http.Error(response, "invalid_signature", http.StatusUnauthorized)
		return
	}
	if w.plainWith(from) != "" {
		http.Error(response, plainThere, http.StatusForbidden)
		return
	}
	ctx := request.Context()
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	file, err := data.FileByID(ctx, request.PathValue("id"))
	server := "S" + strings.ToUpper(fingerprint(key))
	if err != nil || file.Deleted || file.Hidden || area == nil || !theirOwn(request, data, file, server) && (file.CutOff || !sharedWith(ctx, data, file, server)) {
		http.NotFound(response, request)
		return
	}
	// Who reads it there, and where, isn't known here: one kept from computers is
	// kept from all of theirs, but for what their own people put up.
	if !theirOwn(request, data, file, server) {
		if kept, err := stays(slackapi.WithAddress(ctx, ""), data, caller{}, file); err != nil || kept == staysUnseen {
			if err == nil {
				err = refuseStaying()
			}
			refusedStaying(response, err)
			return
		}
	}
	if file.StoredKey == "" {
		// One in a third server's canvas or list at the top of a channel kept
		// here is passed on from there.
		if holders, err := data.MetElsewhere(ctx, file.PK); err != nil || len(holders) == 0 {
			http.NotFound(response, request)
			return
		}
		w.serveHostFile(response, request, file)
		return
	}
	bytes, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer bytes.Close()
	_ = servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype, Modified: bytes.ModTime()}, false, bytes)
}

// forwardFiles shares files in a channel kept elsewhere: each one's bytes go
// to the host's own upload address, and the host shares them, as the person;
// they come back here as the host's files. said is what is said with them, as
// it was looked over here (seen). What a message sent leaves behind it goes
// here as it does with one sent there (sayElsewhere): the draft of the box it
// was written in, and its writer's place before it.
func (w *web) forwardFiles(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, files []uploadWanted, said saying, seen caught,
	call *slackapi.Call) (slackapi.Result, error) {
	who := speaker{pk: me.user.PK, id: me.user.ID, name: w.callerName(ctx, me), bot: me.bot != ""}
	going, sent := []putFile{}, []uploadWanted{}
	// All of them are looked over before any goes.
	for _, one := range files {
		put, err := w.putFile(ctx, me, one)
		if err == nil {
			err = w.mayGo(ctx, me, channel, put)
		}
		if err != nil {
			return nil, err
		}
		going = append(going, put)
	}
	for _, put := range going {
		bytes, err := put.open()
		if err != nil {
			return nil, err
		}
		id, err := w.upload(ctx, me, host, channel, who, put, bytes)
		bytes.Close()
		if err != nil {
			return nil, err
		}
		sent = append(sent, put.as(id))
	}
	job := map[string]any{"files": sent, "initial_comment": said.text, "blocks": sentJSON(said.blocks), "thread_ts": arg(call, "thread_ts"), "reply_broadcast": said.broadcast}
	// Sent again under the same ID, its answer lost on the way, it is said there once.
	if said.once {
		job["client_msg_id"] = said.client
	}
	done, err := w.forward(ctx, me, host, channel, "file.complete", job)
	if err != nil {
		return nil, err
	}
	// 0 where a host that doesn't tell when it stands, an older one, keeps it.
	ts, _ := store.ParseTS(mcpArg(done, "ts"))
	dropped := ""
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		if err := seen.note(writer, ts); err != nil {
			return err
		}
		if dropped, err = dropSentDraft(writer, call, said, me.user.PK, channel.PK, w.now()); err != nil || ts == 0 {
			return err
		}
		return writer.ReadOwn(channel.PK, me.user.PK, ownThread(said.thread, said.broadcast), ts)
	}); err != nil {
		return nil, err
	}
	if dropped != "" {
		w.live.Send([]string{me.account.UserID}, draftDeleted(dropped))
	}
	w.tellCaught(ctx, me, seen)
	return slackapi.Result{"files": done["files"]}, nil
}

// takeUpload gives another server's person an upload address here.
func (w *web) takeUpload(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Filename string `json:"filename"`
		Length   string `json:"length"`
	}
	me, _, _, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	return w.filesGetUploadURL(ctx, &slackapi.Call{Args: map[string]any{"filename": asked.Filename, "length": asked.Length}, As: me, Authed: true})
}

// takeFiles shares another server's person's uploads in a channel kept here.
func (w *web) takeFiles(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Files    []map[string]any `json:"files"`
		Comment  string           `json:"initial_comment"`
		Blocks   json.RawMessage  `json:"blocks"`
		ThreadTS string           `json:"thread_ts"`
		// To the conversation too; a server that doesn't know it keeps the reply to its thread.
		Broadcast   bool   `json:"reply_broadcast"`
		ClientMsgID string `json:"client_msg_id"`
	}
	me, channel, _, err := w.sharedFrom(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	blocks, err := sharedBlocks(asked.Blocks)
	if err != nil {
		return nil, err
	}
	files, _ := json.Marshal(asked.Files)
	args := map[string]any{"files": string(files), "channel_id": channel.ID}
	if asked.Comment != "" {
		args["initial_comment"] = asked.Comment
	}
	if asked.ThreadTS != "" {
		args["thread_ts"], args["reply_broadcast"] = asked.ThreadTS, asked.Broadcast
	}
	if blocks != "" {
		args["blocks"] = blocks
	}
	if sentOnceID(asked.ClientMsgID) {
		args["client_msg_id"] = asked.ClientMsgID
	}
	answer, err := w.filesCompleteUpload(ctx, &slackapi.Call{Args: args, As: me, Authed: true})
	if err != nil {
		return nil, err
	}
	told := map[string]any{"files": answer["files"], "ts": answer["ts"]}
	// One taken before is answered as it stands (saidAlready).
	if stands, ok := answer["message"].(messageWire); ok {
		told["files"] = stands.Files
	}
	return told, nil
}
