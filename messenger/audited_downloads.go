package messenger

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of what someone downloaded — a file, a canvas, a list,
// a workflow's answers —, kept from when an owner has them kept, and never
// before: who took what with them is not gathered of anyone unasked. It is the
// whole organization's, seen by whoever reads the log and changed by its owners
// alone (orgOwnerOf).
//
// A download is whoever's the address was given to, or whose token the request
// carries (fileAsked); one by an export's address, which whoever holds it opens,
// is recorded all the same, as nobody's.

func (w *web) registerDownloads(api *slackapi.API) {
	// The messenger's own, for its administration.
	api.Handle(adminLogsDownloadsGetMethod, reading(w.downloadsKeptGet))
	api.Handle(adminLogsDownloadsSetMethod, changing(w.downloadsKeptSet))
}

// downloadsPref is the setting as its record names it.
const downloadsPref = "download_records"

// downloadsSaid is whether downloads are kept, and since when they are.
func downloadsSaid(since int64) downloadsKeptAnswer {
	return downloadsKeptAnswer{Enabled: since != 0, Since: since}
}

// downloadsKeptGet is whether they are kept, and whether the caller may set it.
func (w *web) downloadsKeptGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	since, err := me.data.DownloadsKeptSince(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	said, sets := downloadsSaid(since), ownsAll(ctx, me)
	if refusal := (&slackapi.Error{}); sets != nil && !errors.As(sets, &refusal) {
		return nil, sets
	}
	may := sets == nil
	said.CanSet = &may
	return slackapi.Answer(said), nil
}

// downloadsKeptSet has downloads kept from now on, or no more, in every
// workspace of the organization. Set as it is
// already, it stays as it was, since when it was.
func (w *web) downloadsKeptSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgOwnerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	on := flag(call, "enabled")
	w.settingMu.Lock()
	defer w.settingMu.Unlock()
	was, err := me.data.DownloadsKeptSince(ctx, me.workspace.Org)
	if err != nil || on == (was != 0) {
		return slackapi.Answer(downloadsSaid(was)), err
	}
	now, since := w.now(), int64(0)
	if on {
		since = now.Unix()
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepDownloads(me.workspace.Org, since); err != nil {
			return err
		}
		return auditPref(writer, me, downloadsPref, !on, on, now)
	}); err != nil {
		return nil, err
	}
	return slackapi.Answer(downloadsSaid(since)), nil
}

// keepsDownloads says whether an organization's log keeps downloads now; where
// that can't be read, none is kept.
func keepsDownloads(ctx context.Context, data *store.Store, org string) bool {
	since, err := data.DownloadsKeptSince(ctx, org)
	if err != nil {
		guard.Failed("whether downloads are kept", err)
	}
	return err == nil && since != 0
}

// fromStart says whether a request is for something from its beginning: a
// download going on where it broke off is the same one.
func fromStart(request *http.Request) bool {
	part := request.Header.Get("Range")
	return request.Method == http.MethodGet && (part == "" || strings.HasPrefix(part, "bytes=0-"))
}

// noteDownload records a file going out as a download, as whoever asked for it,
// where downloads are kept. A download goes out where the record can't be written
// too, as while the server takes no changes.
func (w *web) noteDownload(request *http.Request, data *store.Store, file store.File, as string) {
	ctx := request.Context()
	if file.PK == 0 || !fromStart(request) || !keepsDownloads(ctx, data, file.Org) {
		return
	}
	err := data.Write(ctx, func(writer *store.Writer) error {
		who, place := store.AuditedPerson{}, ""
		if as != "" {
			pk, _, err := data.UserPK(ctx, as)
			if err == nil {
				who, err = writer.AuditedPerson(file.Org, pk)
			}
			if err == nil {
				place, err = writer.OnlyPlace(file.Org, pk)
			}
			if err != nil {
				return err
			}
		}
		return auditAs(writer, file.Org, place, who, fileKindNamed(file)+"_downloaded", fileEntity(file), nil, w.now())
	})
	if err != nil {
		guard.Failed("a download recorded", err)
	}
}
