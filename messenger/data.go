package messenger

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/internal/searchengine"
	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/huddle/media"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Name is the messenger's name among the server's services and data files:
// while its file couldn't be upgraded, its routes say it is under
// maintenance and the rest of the server serves.
const Name = "messenger"

// Service is the messenger on one server: its file, which the server
// upgrades and opens as it starts (DataFile), and its routes (Routes), whose
// Web API methods keep the messenger's data in that file through Data.
type Service struct {
	mu   sync.RWMutex
	data *store.Store
	// keys are what its secrets are sealed and opened with (UseSecrets).
	keys store.Keys
	// openings is whether its file is open, with what runs on it each time (loops.go).
	openings datafiles.Openings
	// files is its area of the server's large-file folder, nil until the
	// server hands it one (UseStoredFiles).
	files *storedfiles.Area
	// live is the live line its routes made, nil before Routes: an account
	// that goes loses its connections on it at once.
	live *realtime.Hub
	// previews reads a link's preview, nil until the server hands it one
	// (UseLinkPreviews).
	previews LinkPreviews
	// address tells who a request comes from, nil until the server hands it
	// (UseClientAddress).
	address func(*http.Request) string
	// calls is what the server's start settings say of how calls come to it
	// (UseCallSettings).
	calls media.Outside
	// earlier tells which earlier address of the server's a request came to,
	// nil until the server hands it (UseEarlierAddress).
	earlier func(*http.Request) string
	// hosting runs the code of the apps whose functions run on the server,
	// nil until the server hands it one (UseHosting).
	hosting HostedRunner
	// serverPeople finds the server's people as its directory lets a person
	// find them, nil until the server hands it (UseServerPeople).
	serverPeople ServerPeople
	// links reads the links to the server's services' things, the server's
	// own set where nil (UseServiceLinks).
	links *servicelinks.Set
	// sheets is the drive's office sheets a workflow adds rows to, nil until
	// the server hands it (UseSheets).
	sheets *Sheets
	// language is a person's language, from the server's checks its routes
	// were given (Routes): the server's page of services reads the
	// messenger's line in it (Lines), and a notice's mail is written in it.
	language func(ctx context.Context, userID string) (string, error)
	// emailNotices is what a person chose of activity emails, from the same
	// checks: a notice's mail goes by it.
	emailNotices func(ctx context.Context, userID string) (on, always bool, err error)
	// inviteAddress makes an invitation's link, from the same checks.
	inviteAddress func(ctx context.Context, invitation account.AddressInvitation) (string, error)
	// mayAct says whether an account is in use, from the same checks.
	mayAct mayAct
	// web answers its methods, nil before Routes: whoever comes by an
	// invitation is let in with what it knows (Invitations).
	web *web
	// canvases is where its canvases are edited, nil before Routes.
	canvases *canvasRooms
	// notices are its outboxes in the server's delivery (UseDelivery).
	notices notices
	// looks says that files wait to be looked over (dlp_files.go).
	looks chan struct{}
	// parted says that someone may be out of a conversation (huddles_who.go).
	parted chan struct{}
	// inFlight counts its requests under way — not its live connections —,
	// which a stopping server lets end (Shutdown).
	inFlight atomic.Int64
}

// New makes the messenger for a server.
func New() *Service {
	return &Service{looks: make(chan struct{}, 1), parted: make(chan struct{}, 1), notices: notices{waiting: make(chan struct{}, 1), reach: map[string]reachKnown{}}}
}

// DataFile is the messenger's file for the server's set of data files
// (datafiles.Register): messenger.db in the server's data folder, upgraded
// and opened after the documents' file as the server starts, and carried by
// every backup, restore, replica and upgrade.
func (service *Service) DataFile() datafiles.File {
	return datafiles.File{Service: Name, Name: store.FileName, Newest: store.Newest(), Version: store.FileVersion, Open: service.open, Close: service.close,
		Stored: datafiles.QueryStored(`SELECT stored_key FROM files WHERE stored_key IS NOT NULL UNION ALL SELECT stored_key FROM own_files WHERE stored_key IS NOT NULL LIMIT ?`),
		Kept: datafiles.QueryKept(`SELECT stored_key, size, '' FROM files WHERE stored_key IS NOT NULL
			UNION ALL SELECT DISTINCT stored_key, size, '' FROM own_files WHERE stored_key IS NOT NULL AND stored_key NOT IN (SELECT stored_key FROM files WHERE stored_key IS NOT NULL)`),
		Called: datafiles.QueryCalled(`SELECT CASE title WHEN '' THEN name ELSE title END FROM files WHERE stored_key = ? OR preview_key = ? OR thumb_key = ?
			OR external_url IN (SELECT url FROM own_files WHERE stored_key = ?) LIMIT 1`),
		Made: datafiles.QueryMade(`SELECT applied_at, EXISTS (SELECT 1 FROM messages) FROM messenger_schema ORDER BY version LIMIT 1`),
		// What people and apps wrote, without the lines that say who came and went; its files, canvases and lists among them.
		Holds: []datafiles.Counted{
			{One: "message", Many: "messages", Rows: `SELECT 1 FROM messages WHERE deleted_at IS NULL AND subtype IN ('', 'thread_broadcast', 'bot_message', 'me_message', 'file_share')`},
			{One: "file", Many: "files", Rows: `SELECT 1 FROM files WHERE deleted_at IS NULL AND hidden = 0 AND external_url IS NULL`},
		},
		Sealed:      store.HoldsSealed,
		Unopened:    store.Unopened,
		Unavailable: slackapi.Unavailable}
}

// open opens the messenger's file at path, bringing it up to this build's
// newest step; a server started again in the same process opens it again.
func (service *Service) open(ctx context.Context, path string) error {
	service.mu.RLock()
	keys := service.keys
	service.mu.RUnlock()
	data, err := store.OpenWith(ctx, path, keys)
	if err != nil {
		return err
	}
	data.OnActivity(service.noticeActivity)
	data.OnPush(service.noticesWait)
	data.OnLook(service.looksWait)
	data.OnTells(service.serversWait)
	data.OnParting(service.huddlesWait)
	// Canvases being edited are kept in the file they were opened from, and
	// opened again from this one.
	service.mu.RLock()
	canvases := service.canvases
	service.mu.RUnlock()
	if canvases != nil {
		canvases.closeAll()
		canvases.sayLost()
	}
	service.mu.Lock()
	if service.data != nil {
		_ = service.data.Close()
	}
	service.data = data
	service.openings.Begin(ctx)
	service.mu.Unlock()
	service.startNotices()
	// What is written in Korean is split by a dictionary read once, at its
	// first use: here, ahead, and not while someone's message is written.
	opening := service.openings.Now()
	// What a large file may hold of what its secrets were, wiped beside
	// people's work; stopped, it begins again at the next start.
	opening.Go("secrets' leftovers", func() {
		guard.Run("secrets' leftovers", func() { guard.Failed("secrets' leftovers", data.WipeLeftovers(opening)) })
	})
	opening.Go("Korean dictionary", func() {
		guard.Run("Korean dictionary", func() {
			// dropped read: only reads the dictionary ahead; unread, it is read at its first use
			if holds, err := data.HoldsHangul(opening); err == nil && holds {
				searchengine.LoadKorean()
			}
		})
	})
	return nil
}

// close closes the messenger's file as the server stops, its loops and live
// connections over; canvases being edited are kept in it, and their rooms
// end first.
func (service *Service) close(ctx context.Context) error {
	service.mu.RLock()
	data, canvases := service.data, service.canvases
	service.mu.RUnlock()
	if data == nil {
		return nil
	}
	ended := service.openings.End(ctx)
	if canvases != nil {
		// What a full disk kept from being saved is in their rooms alone.
		written := keptroom.LastWords()
		canvases.closeAll()
		written()
		canvases.sayLost()
	}
	return errors.Join(ended, data.Close())
}

// Data is the messenger's open file, nil until the server has opened it, and
// once the server has closed it one that refuses what it is asked.
func (service *Service) Data() *store.Store {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.data
}

// currentFile is the messenger's open file as the delivery's store, which
// writes it in turn with everyone else (store.InTurn).
type currentFile struct{ service *Service }

func (file currentFile) DB() dbx.Builder {
	data := file.service.Data()
	return turnBuilder{Builder: dbx.NewFromDB(data.DB(), "sqlite"), data: data}
}

func (file currentFile) RunInTransaction(fn func(delivery.Store) error) error {
	data := file.service.Data()
	return data.InTurn(context.Background(), func() error {
		return delivery.FileStore(dbx.NewFromDB(data.DB(), "sqlite")).RunInTransaction(fn)
	})
}

// turnBuilder has each statement that isn't a read wait its turn.
type turnBuilder struct {
	dbx.Builder
	data *store.Store
}

func (builder turnBuilder) NewQuery(statement string) *dbx.Query {
	query := builder.Builder.NewQuery(statement)
	if strings.HasPrefix(strings.TrimSpace(statement), "SELECT") {
		return query
	}
	return query.WithExecHook(func(query *dbx.Query, run func() error) error {
		ctx := query.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		return builder.data.InTurn(ctx, run)
	})
}
