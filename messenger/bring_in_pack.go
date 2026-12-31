package messenger

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/filetraces"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// packChannel writes a channel's part: its files' bytes in their order, then
// what it says. The same channel gives the same bytes each time.
func (service *Service) packChannel(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
	w, me, channel, err := service.sharable(ctx, packing.By, packing.Thing)
	if err == nil && packing.Public {
		err = refuse("not_public", meant.MessengerSharesNotPublic)
	}
	if err != nil {
		return bringin.Packed{}, err
	}
	parting := w.parting(ctx, me, channel, packing.ShapeOnly, packing.Role)
	if err := parting.gather(); err != nil {
		return bringin.Packed{}, err
	}
	if err := parting.keepNamed(); err != nil {
		return bringin.Packed{}, err
	}
	out := &partOut{Writer: packing.Out}
	archive := zip.NewWriter(out)
	for at := range parting.files {
		if err := parting.write(archive, out, at); err != nil {
			return bringin.Packed{}, err
		}
	}
	holds, err := parting.holds()
	if err != nil {
		return bringin.Packed{}, err
	}
	said, err := json.Marshal(parting.doc)
	if err != nil {
		return bringin.Packed{}, err
	}
	if err := parting.namesNobody(said); err != nil {
		return bringin.Packed{}, err
	}
	words, err := archive.CreateHeader(&zip.FileHeader{Name: channelEntry, Method: zip.Store})
	if err == nil {
		_, err = words.Write(said)
	}
	if err = errors.Join(err, archive.Close()); err != nil {
		return bringin.Packed{}, err
	}
	return bringin.Packed{Version: channelPartVersion, NeedsLeafen: neededLeafen, Title: channel.Name, Holds: holds, Needs: channelNeeds()}, nil
}

// parting is a channel as it is gathered to go, its things named as the part
// names them.
type parting struct {
	ctx     context.Context
	web     *web
	me      caller
	channel store.Channel
	shape   bool
	role    func(userID string) string

	naming
	doc partChannel
	// names are the part's names of files, canvases and lists by their IDs, and
	// behind those it names that stay; given are the canvases and lists still to be read, and
	// files those whose bytes go, as the part lists them.
	names  map[string]string
	behind map[string]bool
	// asked are all it names, those that go and those that don't, as how it
	// stands is told by them (bring_in_stands.go).
	asked  map[string]bool
	given  []store.File
	files  []store.File
	looked []lookedFile
	stays  map[string]int
	// roles are the people in it by their accounts, in the order they come
	// (accounts), and column the list's column being read.
	roles    map[string]*goingAs
	accounts []string
	column   string
	people   map[string]string
	kinds    map[string]string
	// failed is the first read that didn't come: the names are found in the
	// middle of words, where nothing is answered but a name.
	failed error
}

// goingAs is someone as a role: its ID, the column they stand in ("" for one
// only called in words), and what the role is called.
type goingAs struct{ id, column, name string }

func (w *web) parting(ctx context.Context, me caller, channel store.Channel, shape bool, role func(string) string) *parting {
	p := &parting{ctx: ctx, web: w, me: me, channel: channel, shape: shape, role: role,
		names: map[string]string{}, behind: map[string]bool{}, asked: map[string]bool{}, stays: map[string]int{}, roles: map[string]*goingAs{}, people: map[string]string{}, kinds: map[string]string{}}
	p.naming = naming{kind: p.kindOf, person: p.personOf, channel: p.channelOf, group: func(string) string { return gone },
		file: func(id string) string { return p.include(id, false) }, link: p.linkOf}
	return p
}

func (p *parting) kindOf(id string) string {
	kind, known := p.kinds[id]
	if !known {
		var err error
		if kind, err = p.me.data.KindOf(p.ctx, id); err != nil {
			p.failed = errors.Join(p.failed, err)
			return nameOfOther
		}
		p.kinds[id] = kind
	}
	return kind
}

// personOf is the role someone goes as. A bot, and someone of another server's,
// has no account to go by: a line has a gap for them.
func (p *parting) personOf(id string) (string, string) {
	account, known := p.people[id]
	if !known {
		var err error
		if account, err = p.me.data.AccountOf(p.ctx, id); err != nil {
			p.failed = errors.Join(p.failed, err)
		}
		p.people[id] = account
	}
	if account == "" {
		return "", gone
	}
	role := p.roles[account]
	if role == nil {
		if len(p.accounts) >= bringin.RolesMost {
			return "", gone
		}
		role = &goingAs{id: p.role(account)}
		p.roles[account], p.accounts = role, append(p.accounts, account)
	}
	if role.column == "" {
		role.column = p.column
	}
	return bringin.RoleMark + role.id, ""
}

func (p *parting) channelOf(id string) (string, string) {
	if id == p.channel.ID {
		return thisChannel, ""
	}
	return "", gone
}

// include is the part's name of a file, a canvas or a list that goes with the
// channel, "" for one that stays. A canvas or a list goes where the channel has
// it; any other file where it stands in one that goes (held), or was shared in
// the channel.
func (p *parting) include(id string, held bool) string {
	p.asked[id] = true
	if name, known := p.names[id]; known {
		return name
	}
	name, err := p.goes(id, held)
	if err != nil {
		p.failed = errors.Join(p.failed, err)
	}
	return name
}

func (p *parting) goes(id string, held bool) (string, error) {
	file, err := p.me.data.FileByID(p.ctx, id)
	if errors.Is(err, store.ErrNotFound) || err == nil && (file.Deleted || file.Hidden || file.Org != p.channel.Org) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	may := held
	if file.Given() {
		if may, err = p.has(file); err != nil {
			return "", err
		}
	} else if !held {
		if may, err = p.me.data.SharedIn(p.ctx, file.PK, p.channel.PK); err != nil {
			return "", err
		}
	}
	// One another server keeps stays with it.
	if !may || file.URL != "" || !file.Given() && file.StoredKey == "" {
		p.behind[id] = true
		return "", nil
	}
	name := filed(len(p.names) + 1)
	p.names[id] = name
	delete(p.behind, id)
	if file.Given() {
		p.given = append(p.given, file)
	} else {
		p.files = append(p.files, file)
		p.doc.Files = append(p.doc.Files, partFile{Name: name, Title: p.text(file.Title), Called: file.Name, Alt: p.text(file.Alt), Bytes: file.Size})
	}
	return name, nil
}

// has says whether a channel has a canvas or a list: its own, one given to it,
// or one everyone in the organization opens — and whoever shares it does.
func (p *parting) has(file store.File) (bool, error) {
	access, err := p.me.data.FileAccess(p.ctx, p.me.user.PK, file.PK)
	if err != nil || access == "" {
		return false, err
	}
	if file.Home == p.channel.PK || file.Everyone != "" {
		return true, nil
	}
	grants, err := p.me.data.FileGrants(p.ctx, file.PK)
	return slices.ContainsFunc(grants, func(grant store.FileGrant) bool { return grant.Conversation == p.channel.PK }), err
}

var (
	ownThing   = regexp.MustCompile(`/(F[A-Z0-9]+)(?:[/?#]|$)`)
	ownChannel = regexp.MustCompile(`^/messenger/(?:client/[A-Z0-9]+|archives|app_redirect)/([CG][A-Z0-9]+)/?$`)
)

// linkOf is an address as it goes: one of this server's that leads to something
// that goes is that thing's, any other of this server's none.
func (p *parting) linkOf(address string) string {
	if address == "" {
		return ""
	}
	if !p.own(address) {
		return address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	if found := ownChannel.FindStringSubmatch(parsed.Path); found != nil && found[1] == p.channel.ID {
		return linkMark + thisChannel
	}
	if found := ownThing.FindStringSubmatch(parsed.Path); found != nil && strings.HasPrefix(parsed.Path, Prefix) {
		if name := p.include(found[1], false); name != "" {
			return linkMark + name
		}
	}
	return ""
}

// own says whether an address is this server's: by its host, or by naming
// something kept here, however the server was reached as it was written.
func (p *parting) own(address string) bool {
	if strings.HasPrefix(address, "/") {
		return true
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return true
	}
	if host := strings.ToLower(parsed.Hostname()); host != "" {
		if host == "localhost" || strings.HasPrefix(host, "127.") || host == "::1" {
			return true
		}
		for _, origin := range p.web.origins() {
			if known, err := url.Parse(origin); err == nil && strings.EqualFold(known.Hostname(), host) {
				return true
			}
		}
	}
	return slices.ContainsFunc(idsWritten(address), func(id string) bool { return p.kindOf(id) != "" })
}

var anID = regexp.MustCompile(`[A-Z][A-Z0-9]{8,}`)

func idsWritten(words string) []string { return anID.FindAllString(words, -1) }

// The kinds of what stays, as the share window counts them.
const (
	staysPeople    = "people"
	staysMessages  = "messages"
	staysComments  = "comments"
	staysKept      = "files"
	staysWorkflows = "workflows"
	staysAppSteps  = "appSteps"
)

// gather reads the channel's things in their order.
func (p *parting) gather() error {
	p.doc = partChannel{Version: channelPartVersion, Name: p.channel.Name, Private: p.channel.Kind == "private",
		Topic: p.text(p.channel.Topic), Purpose: p.text(p.channel.Purpose)}
	for _, step := range []func() error{p.tabs, p.read, p.workflows, p.read, p.callRoles, p.unsaid} {
		if err := errors.Join(step(), p.failed); err != nil {
			return err
		}
	}
	doc, rows := p.doc, 0
	for _, list := range doc.Lists {
		rows += len(list.Rows)
	}
	if len(doc.Canvases)+len(doc.Lists) > mostPartGiven || len(doc.Files) > mostPartFiles || rows > mostPartRows || len(doc.Workflows) > mostPartWorkflows {
		return refuse("too_much", meant.MessengerSharesTooMuch)
	}
	return nil
}

func (p *parting) tabs() error {
	tabs, err := p.me.data.Tabs(p.ctx, p.channel.PK)
	if err != nil {
		return err
	}
	marks, err := p.me.data.Bookmarks(p.ctx, p.channel.PK)
	if err != nil {
		return err
	}
	for _, tab := range tabs {
		one := partTab{Kind: tab.Kind, Label: p.text(tab.Label), Quiet: tab.Quiet}
		switch {
		case tab.Link() != "":
			if one.Kind, one.Link = "link", p.linkOf(tab.Link()); one.Link == "" {
				continue
			}
		case tab.Kind == store.FolderTab:
			one.Label = p.text(tab.Title)
			for _, mark := range marks {
				if mark.Parent != tab.Target {
					continue
				}
				kept := partMark{Title: p.text(mark.Title), Emoji: mark.Emoji}
				if mark.Type == store.BookmarkFile {
					kept.Of = p.include(mark.Entity, false)
				} else {
					kept.Link = p.linkOf(mark.Link)
				}
				if kept.Of != "" || kept.Link != "" {
					one.Holds = append(one.Holds, kept)
				}
			}
		case slices.Contains(store.BuiltInTabs, tab.Kind):
			one.Hidden = tab.Hidden
		default:
			if !tab.Had {
				p.behind[tab.Target] = true
				continue
			}
			if one.Of = p.include(tab.Target, false); one.Of == "" {
				continue
			}
			if tab.Kind == fileTab {
				one.Kind = "file"
			}
		}
		p.doc.Tabs = append(p.doc.Tabs, one)
	}
	// Its own canvas is there for whoever opens it from its name, a tab or not.
	own, empty, err := p.me.data.ChannelCanvas(p.ctx, p.channel.PK)
	if err == nil && own != "" && !empty {
		p.include(own, false)
	}
	return err
}

// read reads the canvases and lists that go, and those they show.
func (p *parting) read() error {
	for len(p.given) > 0 {
		file := p.given[0]
		p.given = p.given[1:]
		comments, err := p.me.data.CommentsOn(p.ctx, file.PK)
		if err != nil {
			return err
		}
		p.stays[staysComments] += comments
		if file.Filetype == store.ListFiletype {
			err = p.list(file)
		} else {
			err = p.canvas(file)
		}
		if err = errors.Join(err, p.failed); err != nil {
			return err
		}
	}
	return nil
}

func (p *parting) canvas(file store.File) error {
	canvas, err := p.web.canvasToCopy(p.ctx, p.me, file)
	if err != nil {
		return err
	}
	// The files that stand in it are read by whoever reads it.
	held := p.naming
	held.file = func(id string) string { return p.include(id, true) }
	one := partCanvas{Name: p.names[file.ID], Own: file.Home == p.channel.PK}
	if one.Title, err = json.Marshal(canvasdoc.JSON(held.blocks(canvas.Title))); err != nil {
		return err
	}
	if one.Blocks, err = json.Marshal(canvasdoc.JSON(canvasdoc.Fresh(held.blocks(canvas.Blocks)))); err != nil {
		return err
	}
	if canvas.Cover != "" {
		one.Cover = held.file(canvas.Cover)
	}
	p.doc.Canvases = append(p.doc.Canvases, one)
	return nil
}

func (p *parting) list(file store.File) error {
	list, err := p.me.data.ListOf(p.ctx, file.PK)
	if err != nil {
		return err
	}
	held := p.naming
	held.file = func(id string) string { return p.include(id, true) }
	one := partList{Name: p.names[file.ID], Title: p.text(file.Title), About: p.raw(json.RawMessage(list.Description)), Tasks: list.Tasks}
	for _, column := range list.Columns {
		p.column = p.columnOf(column)
		one.Columns = append(one.Columns, held.column(column))
	}
	p.column = ""
	for _, view := range list.Views {
		one.Views = append(one.Views, held.view(view, list.Columns))
	}
	if !p.shape {
		items, err := p.me.data.ListItems(p.ctx, file.PK, false, 0, 0)
		if err != nil {
			return err
		}
		one.Rows = p.rows(held, list, items)
	}
	p.doc.Lists = append(p.doc.Lists, one)
	return p.failed
}

// columnOf is what whoever stands in a column of people is called by, "" for a
// column that only calls on them in words.
func (p *parting) columnOf(column listdoc.Column) string {
	if column.Holds() != "user" {
		return ""
	}
	return p.text(column.Name)
}

// rows are a list's items in their order, each right before those under it.
func (p *parting) rows(held naming, list store.List, items []store.ListItem) []partRow {
	under := map[int64][]store.ListItem{}
	there := map[int64]bool{}
	for _, item := range items {
		there[item.PK] = true
	}
	for _, item := range items {
		if !there[item.Parent] {
			item.Parent = 0
		}
		under[item.Parent] = append(under[item.Parent], item)
	}
	rows := []partRow{}
	var put func(parent int64, at int)
	put = func(parent int64, at int) {
		for _, item := range under[parent] {
			row := partRow{Under: at, Cells: map[string]json.RawMessage{}}
			for _, column := range list.Columns {
				value, there := item.Cells[column.ID]
				if !there {
					continue
				}
				p.column = p.columnOf(column)
				if value = held.cell(column, value); value != nil {
					row.Cells[column.ID] = value
				}
			}
			p.column = ""
			rows = append(rows, row)
			put(item.PK, len(rows))
		}
	}
	put(0, 0)
	return rows
}

// workflows are what the channel's do, those whoever shares it may copy: what
// runs, as anyone there sees it do, not what its builder has begun to change.
func (p *parting) workflows() error {
	found, err := p.me.data.WorkflowsAt(p.ctx, p.channel.PK)
	if err != nil {
		return err
	}
	in := map[store.ChannelList]map[string]bool{store.BookmarkedList: {}, store.FeaturedList: {}}
	for list, ids := range in {
		some, err := p.me.data.ChannelWorkflows(p.ctx, p.channel.PK, list)
		if err != nil {
			return err
		}
		for _, one := range some {
			ids[one.ID] = true
		}
	}
	for _, workflow := range found {
		role, err := p.me.data.WorkflowRole(p.ctx, workflow, p.me.user.PK)
		if err != nil {
			return err
		}
		if workflow.App != "" || role != "manager" && workflow.Copyable != "everyone" {
			p.stays[staysWorkflows]++
			continue
		}
		does := workflowdoc.Definition{}
		if err := json.Unmarshal([]byte(workflow.Published), &does); err != nil {
			return fmt.Errorf("messenger: workflow %s: %w", workflow.ID, err)
		}
		does, left := p.workflow(does, "")
		p.stays[staysAppSteps] += left
		p.doc.Workflows = append(p.doc.Workflows, partWorkflow{Name: "workflow:" + strconv.Itoa(len(p.doc.Workflows)+1), Title: p.text(workflow.Title),
			About: p.text(workflow.About), Does: does, InTab: in[store.BookmarkedList][workflow.ID], Featured: in[store.FeaturedList][workflow.ID]})
	}
	return nil
}

// roleCalled are what a role is called that nothing names: someone called in
// words alone.
var roleCalled = map[string]string{"ko": "사람", "en": "Person"}

// callRoles names the roles: by the column of a list its people stand in, one after
// the other where there are several, else as people.
func (p *parting) callRoles() error {
	in := map[string]int{}
	for _, account := range p.accounts {
		role := p.roles[account]
		if role.name = role.column; role.name == "" {
			role.name = roleCalled[p.web.callerLanguage(p.ctx, p.me)]
		}
		in[role.name]++
	}
	at := map[string]int{}
	p.doc.Roles = map[string]string{}
	for _, account := range p.accounts {
		role := p.roles[account]
		if name := role.name; in[name] > 1 || role.column == "" {
			at[name]++
			role.name = name + " " + strconv.Itoa(at[name])
		}
		p.doc.Roles[role.id] = role.name
	}
	return nil
}

// unsaid counts what stays of the channel itself.
func (p *parting) unsaid() error {
	messages, err := p.me.data.MessagesLeft(p.ctx, p.channel.PK)
	p.stays[staysPeople], p.stays[staysMessages], p.stays[staysKept] = p.channel.Members, messages, len(p.behind)
	return err
}

func (p *parting) stayed() []bringin.Count {
	counts := []bringin.Count{}
	for _, kind := range []string{staysPeople, staysMessages, staysComments, staysWorkflows, staysAppSteps, staysKept} {
		if p.stays[kind] > 0 {
			counts = append(counts, bringin.Count{Of: kind, N: p.stays[kind]})
		}
	}
	return counts
}

// holds is what the part has, told before it goes.
func (p *parting) holds() (bringin.Contents, error) {
	for at := len(p.looked); at < len(p.files); at++ {
		if err := p.look(at, nil); err != nil {
			return bringin.Contents{}, err
		}
	}
	holds := p.doc.counted()
	told := filetraces.Told{}
	for at, file := range p.looked {
		told.Add(file.goes)
		if file.risky != "" {
			holds.Risky = append(holds.Risky, bringin.RiskyFile{ID: p.doc.Files[at].Name, Name: bringin.ShownName(p.files[at].Name), Bytes: p.doc.Files[at].Bytes, Why: file.risky})
		}
	}
	// What people wrote is theirs to give, an address among it: they are told how many there are.
	said, err := json.Marshal(p.doc)
	if err != nil {
		return holds, err
	}
	emails := map[string]bool{}
	for _, one := range anEmail.FindAll(said, -1) {
		emails[strings.ToLower(string(one))] = true
	}
	if len(emails) > 0 {
		holds.Counts = append(holds.Counts, bringin.Count{Of: "emails", N: len(emails)})
	}
	holds.Counts = append(holds.Counts, told.Counts()...)
	return holds, nil
}

var anEmail = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)

// lookedFile is what there is to tell of a file that goes.
type lookedFile struct {
	goes  filetraces.Said
	risky bringin.RiskyKind
}

// authorCalled is what stands in a document where a comment or a change says who
// wrote it.
var authorCalled = map[string]string{"ko": "작성자", "en": "Author"}

// look reads the next file through: what goes of it is without what it says of
// who made it and where. write, where given, takes that.
func (p *parting) look(at int, write func(*filetraces.Copy) error) error {
	file := p.files[at]
	bytes, size, err := p.web.bytesOf(p.ctx, p.me.data, file)
	if err != nil {
		return err
	}
	defer bytes.Close()
	kept, ok := bytes.(io.ReadSeeker)
	if !ok {
		return fmt.Errorf("messenger: %s is read from its beginning alone", file.ID)
	}
	source := &readAt{kept: kept}
	risky, err := bringin.Risky(file.Name, source, size)
	if err != nil {
		return err
	}
	copied, err := filetraces.Look(p.ctx, source, size, authorCalled[p.web.callerLanguage(p.ctx, p.me)])
	if err != nil {
		return err
	}
	p.looked = append(p.looked, lookedFile{goes: copied.Said, risky: risky})
	p.doc.Files[at].Bytes = copied.Bytes
	if write == nil {
		return nil
	}
	return write(copied)
}

// readAt reads what is read from any place in it, one read at a time.
type readAt struct{ kept io.ReadSeeker }

func (reader *readAt) ReadAt(into []byte, from int64) (int, error) {
	if _, err := reader.kept.Seek(from, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(reader.kept, into)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return n, err
}

// counted is what a channel's part has of each kind.
func (channel partChannel) counted() bringin.Contents {
	rows, links := 0, 0
	for _, list := range channel.Lists {
		rows += len(list.Rows)
	}
	for _, tab := range channel.Tabs {
		if tab.Link != "" {
			links++
		}
		for _, mark := range tab.Holds {
			if mark.Link != "" {
				links++
			}
		}
	}
	holds := bringin.Contents{}
	for _, one := range []bringin.Count{{Of: "channels", N: 1}, {Of: "canvases", N: len(channel.Canvases)}, {Of: "lists", N: len(channel.Lists)}, {Of: "items", N: rows},
		{Of: "workflows", N: len(channel.Workflows)}, {Of: "files", N: len(channel.Files)}, {Of: "links", N: links}} {
		if one.N > 0 {
			holds.Counts = append(holds.Counts, one)
		}
	}
	if len(channel.Workflows) > 0 {
		holds.Shut = map[bringin.HeldWhat]int{bringin.HeldAutomation: len(channel.Workflows)}
	}
	return holds
}

// partOut is where the part's archive is written: a file's own bytes are written
// past what looks for what may not leave (bringin.Unwatched), the rest is not.
type partOut struct{ io.Writer }

// write puts the next file's bytes in the part.
func (p *parting) write(archive *zip.Writer, out *partOut, at int) error {
	return p.look(at, func(copied *filetraces.Copy) error {
		return p.entry(archive, out, at, copied)
	})
}

func (p *parting) entry(archive *zip.Writer, out *partOut, at int, copied *filetraces.Copy) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf(fileEntry, strings.TrimPrefix(p.doc.Files[at].Name, filedMark)), Method: zip.Store})
	if err != nil {
		return err
	}
	if err := archive.Flush(); err != nil {
		return err
	}
	watched := out.Writer
	out.Writer = bringin.Unwatched(watched)
	written, err := copied.WriteTo(entry)
	// What the archive still keeps back is the file's.
	err = errors.Join(err, archive.Flush())
	out.Writer = watched
	if err == nil && written != copied.Bytes {
		err = fmt.Errorf("messenger: %s went as %d bytes, not %d", p.files[at].ID, written, copied.Bytes)
	}
	return err
}

// namesNobody is the last look at what the part says: nothing kept here is named
// in it by this server's ID.
func (p *parting) namesNobody(said []byte) error {
	for _, id := range idsWritten(string(said)) {
		if kind := p.kindOf(id); kind != "" || p.failed != nil {
			return errors.Join(p.failed, fmt.Errorf("messenger: a channel's part names %s, a %s of this server's", id, kind))
		}
	}
	return nil
}
