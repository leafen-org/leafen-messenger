package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// lookAtChannel reads a channel's part through and says what it has: counted of
// what it holds, and told by its names where that is asked, not of what is said of it.
func (service *Service) lookAtChannel(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
	part, err := readPart(looking.Open)
	if err != nil {
		return bringin.Contents{}, asDamaged(err)
	}
	defer part.Close()
	holds := part.channel.counted()
	if looking.Names {
		holds.Inside = part.channel.inside()
	}
	for _, file := range part.channel.Files {
		if err := ctx.Err(); err != nil {
			return holds, err
		}
		why, err := part.risky(file)
		if err != nil {
			return holds, asDamaged(err)
		}
		if why != "" {
			holds.Risky = append(holds.Risky, bringin.RiskyFile{ID: file.Name, Name: bringin.ShownName(file.Called), Bytes: file.Bytes, Why: why})
		}
	}
	return holds, nil
}

func asDamaged(err error) error {
	if bad := (*damagedPart)(nil); errors.As(err, &bad) {
		return refuse("damaged", meant.MessengerBringInDamaged)
	}
	return err
}

func (part *openPart) risky(file partFile) (bringin.RiskyKind, error) {
	bytes, err := part.looks(file)
	if err != nil {
		return "", err
	}
	return bringin.Risky(file.Called, bytes, file.Bytes)
}

// How much a turn brings in.
const (
	turnFiles = 20
	turnBytes = 64 << 20
	turnGiven = 20
	turnRows  = 1000
	writeRows = 250
)

// The phases of bringing a channel in, in their order. All it makes is hidden
// till the last, which makes the channel and has everything seen at once.
const (
	bringsFiles = ""
	bringsGiven = "given"
	bringsRows  = "rows"
	bringsLast  = "last"
)

// bringState is where the bringing in of a channel stands between two turns.
type bringState struct {
	Phase string `json:"phase,omitempty"`
	// At is the file, the canvas or list, or the list whose items come next, and
	// Row the item.
	At  int `json:"at,omitempty"`
	Row int `json:"row,omitempty"`
	// Out are the part's names of what doesn't come in, and Left why.
	Out  []string          `json:"out,omitempty"`
	Left []bringin.LeftOut `json:"left,omitempty"`
}

// arriving is a channel's part as it comes in.
type arriving struct {
	ctx  context.Context
	web  *web
	me   caller
	of   bringin.Bringing
	part *openPart
	naming
	state  bringState
	people map[string]string
	kinds  map[string]string
	failed error
}

// bringChannel brings a channel in a turn at a time. Everything it makes has an
// ID that is the same whenever the same bringing in makes it, so a turn that is
// taken again finds what it made and goes past it.
func (service *Service) bringChannel(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
	w, _, err := service.opened()
	if err != nil {
		return bringin.Turn{}, err
	}
	part, err := readPart(bringing.Open)
	if err != nil {
		return bringin.Turn{}, asDamaged(err)
	}
	defer part.Close()
	a := &arriving{ctx: ctx, web: w, of: bringing, part: part, people: map[string]string{}, kinds: map[string]string{}}
	// A state another version left is begun again: what is made is found.
	if json.Unmarshal(bringing.State, &a.state) != nil || !slices.Contains([]string{bringsFiles, bringsGiven, bringsRows, bringsLast}, a.state.Phase) {
		a.state = bringState{}
	}
	turn, err := a.turn()
	if refusal := (*bringin.Refusal)(nil); errors.As(err, &refusal) {
		// It goes no further: what it made is taken away again, and it is said
		// once that is done.
		if err := w.clear(ctx, bringing.ID, bringing.Part.N); err != nil {
			return bringin.Turn{}, err
		}
		return bringin.Turn{}, refusal
	}
	return turn, err
}

func (a *arriving) turn() (bringin.Turn, error) {
	var err error
	if a.me, err = a.web.bringer(a.ctx, a.of.By, a.of.Place, a.part.channel.Private); err != nil {
		return bringin.Turn{}, err
	}
	a.naming = naming{kind: a.kindOf, person: a.personOf, channel: a.channelOf, group: func(string) string { return gone }, file: a.fileOf, link: a.linkOf}
	channel := a.part.channel
	switch a.state.Phase {
	case bringsFiles:
		err = a.files()
	case bringsGiven:
		err = a.given()
	case bringsRows:
		err = a.rows()
	case bringsLast:
		brought, err := a.last()
		if err = errors.Join(err, a.failed); err != nil {
			return bringin.Turn{}, err
		}
		return bringin.Turn{Done: 1, Total: 1, End: brought}, nil
	}
	if err = errors.Join(err, a.failed); err != nil {
		return bringin.Turn{}, err
	}
	state, err := json.Marshal(a.state)
	files, given, rows := len(channel.Files), len(channel.Canvases)+len(channel.Lists), 0
	done := map[string]int{bringsFiles: a.state.At, bringsGiven: files + a.state.At, bringsRows: files + given, bringsLast: files + given}[a.state.Phase]
	for at, list := range channel.Lists {
		rows += len(list.Rows)
		if a.state.Phase == bringsLast || a.state.Phase == bringsRows && at < a.state.At {
			done += len(list.Rows)
		}
	}
	if a.state.Phase == bringsRows {
		done += a.state.Row
	}
	return bringin.Turn{State: state, Done: done, Total: files + given + rows + 1}, err
}

func (a *arriving) next(phase string) { a.state.Phase, a.state.At, a.state.Row = phase, 0, 0 }

// leave says that something doesn't come in, or not as it was.
func (a *arriving) leave(what, name string, why meant.Line) {
	a.state.Left = append(a.state.Left, bringin.LeftOut{What: what, Name: name, Why: why})
}

// idComing is the ID here of what the part names.
func idComing(bringing string, part int, name string) string {
	return ids.Derived(string(rune(ids.File)), 15, bringing, strconv.Itoa(part), name)
}

func (a *arriving) id(name string) string { return idComing(a.of.ID, a.of.Part.N, name) }

func channelIDComing(bringing string, part int) string {
	return ids.Derived(string(rune(ids.Channel)), 15, bringing, strconv.Itoa(part), thisChannel)
}

func workflowIDComing(bringing string, part int, name string) string {
	return ids.Derived("Wf", 10, bringing, strconv.Itoa(part), name)
}

func (a *arriving) kindOf(id string) string {
	switch {
	case strings.HasPrefix(id, bringin.RoleMark):
		return nameOfPerson
	case id == thisChannel:
		return nameOfChannel
	case strings.HasPrefix(id, filedMark):
		return nameOfFile
	}
	kind, known := a.kinds[id]
	if !known {
		var err error
		if kind, err = a.me.data.KindOf(a.ctx, id); err != nil {
			a.failed = errors.Join(a.failed, err)
			return nameOfOther
		}
		a.kinds[id] = kind
	}
	return kind
}

// personOf is whoever has a role here: someone of the workspace whoever brings
// it in chose, or nobody, and then the role's name stands where they were
// called. Any other name is nobody's: an ID of someone here, written in the part
// by hand, calls on no one.
func (a *arriving) personOf(id string) (string, string) {
	role, ok := strings.CutPrefix(id, bringin.RoleMark)
	if !ok || !roleName.MatchString(id) {
		return "", gone
	}
	user, known := a.people[role]
	if !known {
		if account := a.of.People[role]; account != "" {
			found, err := a.me.data.UserOfAccount(a.ctx, account)
			if err == nil {
				var standing string
				if standing, err = a.me.data.RoleIn(a.ctx, a.me.workspace.ID, found.PK); standing != "" {
					user = found.ID
				}
			}
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				a.failed = errors.Join(a.failed, err)
			}
		}
		a.people[role] = user
	}
	if user != "" {
		return user, ""
	}
	if name := plainName(a.part.channel.Roles[role]); name != "" {
		return "", "@" + name
	}
	return "", gone
}

// plainName is a name of the part's as a line has it: on one line, of a name's
// length, calling on nobody.
func plainName(name string) string {
	return strings.NewReplacer("<", "", ">", "").Replace(meant.OneLine(name, 80))
}

func (a *arriving) channelOf(id string) (string, string) {
	if id == thisChannel {
		return channelIDComing(a.of.ID, a.of.Part.N), ""
	}
	return "", gone
}

func (a *arriving) fileOf(name string) string {
	if !filedName.MatchString(name) || slices.Contains(a.state.Out, name) || a.part.names[name] == "" {
		return ""
	}
	return a.id(name)
}

// linkOf is an address as it stands here: what it led to in the part, by its
// address here, or the address itself where it may be one.
func (a *arriving) linkOf(address string) string {
	name, ours := strings.CutPrefix(address, linkMark)
	if !ours {
		if !richtext.Opens(address) {
			return ""
		}
		return address
	}
	origin := a.web.origin()
	if origin == "" {
		return ""
	}
	if name == thisChannel {
		return origin + Prefix + "client/" + a.me.workspace.ID + "/" + channelIDComing(a.of.ID, a.of.Part.N)
	}
	id := a.fileOf(name)
	if id == "" {
		return ""
	}
	if path := a.part.names[name]; path != "files/" {
		return origin + Prefix + path + a.me.workspace.ID + "/" + id
	}
	return origin + Prefix + "files/" + a.me.user.ID + "/" + id
}

// files brings in the files' bytes, each a file nobody sees yet. One that could
// run on someone's computer comes in only as whoever brings it in chose it.
func (a *arriving) files() error {
	channel := a.part.channel
	if a.state.At == 0 && len(channel.Lists) > 0 {
		// The channel is to be of this workspace, and isn't there yet.
		here := a.me
		here.named = true
		if err := a.web.listsAllowed(a.ctx, here, &slackapi.Call{As: here, Args: map[string]any{}}); isRefusal(err) {
			for _, list := range channel.Lists {
				if !slices.Contains(a.state.Out, list.Name) {
					a.state.Out = append(a.state.Out, list.Name)
					a.leave("lists", plainName(list.Title), meant.MessengerBringInListsOff)
				}
			}
		} else if err != nil {
			return err
		}
	}
	for done, size := 0, int64(0); a.state.At < len(channel.Files) && done < turnFiles && size < turnBytes; done++ {
		file := channel.Files[a.state.At]
		why, err := a.part.risky(file)
		if err != nil {
			return asDamaged(err)
		}
		called := filenames.Kept(bringin.ShownName(filenames.Base(file.Called)))
		if called == "" || utf8.RuneCountInString(called) > 255 {
			called = "file"
		}
		switch {
		case why != "" && !slices.Contains(a.of.Take, file.Name):
			a.state.Out = append(a.state.Out, file.Name)
			a.leave("files", called, meant.MessengerBringInRisky)
		case file.Bytes > maxFileSize:
			a.state.Out = append(a.state.Out, file.Name)
			a.leave("files", called, meant.MessengerBringInTooLarge)
		default:
			if err := a.keepFile(file, called); err != nil {
				return err
			}
			size += file.Bytes
		}
		a.state.At++
	}
	if a.state.At >= len(channel.Files) {
		a.next(bringsGiven)
	}
	return nil
}

// there says whether what has an ID here was made by this turn before.
func (a *arriving) there(id string) (bool, error) {
	there := false
	err := a.me.data.Write(a.ctx, func(writer *store.Writer) error {
		_, err := writer.FileThere(id)
		if there = err == nil; errors.Is(err, store.ErrNotFound) {
			err = nil
		}
		return err
	})
	return there, err
}

func (a *arriving) keepFile(file partFile, called string) error {
	id := a.id(file.Name)
	if there, err := a.there(id); err != nil || there {
		return err
	}
	a.web.service.mu.RLock()
	area := a.web.service.files
	a.web.service.mu.RUnlock()
	if area == nil {
		return errNotOpen
	}
	body, err := a.part.bytes(file)
	if err != nil {
		return refuse("damaged", meant.MessengerBringInDamaged)
	}
	defer body.Close()
	head := &headOf{body: body}
	stored, err := area.Put(a.ctx, head, file.Bytes)
	if errors.Is(err, storedfiles.ErrNoRoom) {
		return refuse("no_room", meant.MessengerBringInNoRoom)
	} else if err != nil {
		return err
	}
	mimetype, _ := fileKind(called)
	wide, high := pictureSize(mimetype, bytes.NewReader(head.read))
	alt, err := altArg(a.text(file.Alt))
	if err != nil {
		alt = ""
	}
	now := a.web.now()
	if err := a.me.data.Write(a.ctx, func(writer *store.Writer) error {
		if err := writer.StartUpload(id, a.me.user.PK, called, file.Bytes, now); err != nil {
			return err
		}
		if kept, err := writer.Uploaded(id, stored.Key); err != nil || !kept {
			return errors.Join(err, errors.New("messenger: an imported file wasn't kept"))
		}
		if wide > 0 {
			if err := writer.SetUploadPicture(id, wide, high); err != nil {
				return err
			}
		}
		made, err := madeOf(writer, a.me, store.Upload{ID: id, Filename: called, Length: file.Bytes}, filenames.Kept(a.text(file.Title)), now)
		if err != nil {
			return err
		}
		if alt != "" {
			if err := writer.SetFileAlt(made.PK, alt); err != nil {
				return err
			}
		}
		return writer.HideFile(made.PK, true)
	}); err != nil {
		_ = area.Delete(context.WithoutCancel(a.ctx), stored.Key)
		return err
	}
	return nil
}

// given brings in the canvases and the lists, the lists' items after them.
func (a *arriving) given() error {
	channel := a.part.channel
	for done := 0; a.state.At < len(channel.Canvases)+len(channel.Lists) && done < turnGiven; done++ {
		var err error
		if at := a.state.At - len(channel.Canvases); at < 0 {
			err = a.canvas(channel.Canvases[a.state.At])
		} else if list := channel.Lists[at]; !slices.Contains(a.state.Out, list.Name) {
			err = a.list(list)
		}
		if err = errors.Join(err, a.failed); err != nil {
			return err
		}
		a.state.At++
	}
	if a.state.At >= len(channel.Canvases)+len(channel.Lists) {
		a.next(bringsRows)
	}
	return nil
}

func (a *arriving) canvas(one partCanvas) error {
	id := a.id(one.Name)
	made, whole := a.drawn(one)
	if a.failed != nil {
		return a.failed
	}
	if !whole {
		a.leave("canvases", plainName(canvasdoc.TitleText(made.Title)), meant.MessengerBringInUnreadable)
	}
	if there, err := a.there(id); err != nil || there {
		return err
	}
	state, err := canvasdoc.New(made)
	if err != nil {
		return err
	}
	standing := []int64{}
	for _, shown := range canvasdoc.Files(made) {
		file, err := a.me.data.FileByID(a.ctx, shown)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if !file.Given() && file.User == a.me.user.PK && !slices.Contains(standing, file.PK) {
			standing = append(standing, file.PK)
		}
	}
	now := a.web.now()
	return a.me.data.Write(a.ctx, func(writer *store.Writer) error {
		file, err := writer.NewCanvas(id, a.me.user.PK, a.me.workspace.Org, canvasdoc.TitleText(made.Title), 0, state, canvasdoc.Words(made.Blocks), now)
		if err == nil {
			err = writer.CanvasMadeBy(file.PK, a.me.user.PK, now)
		}
		if err == nil {
			err = writer.MarkBroughtThing(file.ID, broughtAs(a.of.ID, a.of.Part.N))
		}
		if err == nil {
			err = writer.HoldInCanvas(file.PK, standing)
		}
		if err == nil {
			err = auditFile(writer, a.me, file, "created", nil, now)
		}
		if err == nil {
			err = writer.HideFile(file.PK, true)
		}
		return err
	})
}

// shaped is a list as it comes: its columns as a list has them, its views by
// them. One whose columns are none a list may have is its title and its
// description.
func (a *arriving) shaped(one partList) (store.List, bool) {
	list := store.List{Tasks: one.Tasks}
	whole := true
	columns := []listdoc.Column{}
	for _, column := range one.Columns {
		if !columnID.MatchString(column.ID) {
			whole = false
			break
		}
		columns = append(columns, a.column(column))
	}
	kept, err := listdoc.Columns(columns)
	if whole = whole && err == nil; !whole {
		kept, _ = listdoc.Columns(listdoc.Default())
		list.Tasks = false
	}
	list.Columns = kept
	for at, column := range list.Columns {
		if column.Options != nil && len(column.Options.Default) > 0 && !a.stands(column, column.Options.Default) {
			options := *column.Options
			options.Default = nil
			list.Columns[at].Options = &options
		}
	}
	all := false
	for at, view := range one.Views[:min(len(one.Views), listdoc.MostViews)] {
		view = a.view(view, list.Columns)
		view.ID = ids.Derived("View", 10, a.of.ID, strconv.Itoa(a.of.Part.N), one.Name, strconv.Itoa(at))
		view.CreatedBy, view.CreatedAt = a.me.user.ID, a.web.now().Unix()
		if view.AllItems && all {
			continue
		}
		if view, err := view.Check(list.Columns); err == nil {
			all = all || view.AllItems
			list.Views = append(list.Views, view)
		}
	}
	if !all {
		if view, err := listdoc.AllItems(a.me.user.ID, a.web.now().Unix()); err == nil {
			list.Views = append([]listdoc.View{view}, list.Views...)
		}
	}
	about := a.raw(one.About)
	if blocks := []map[string]any{}; json.Unmarshal(about, &blocks) == nil && !slices.ContainsFunc(blocks, func(block map[string]any) bool {
		return block["type"] != "rich_text" || !richtext.LinksAllowed(block)
	}) && len(blocks) > 0 {
		list.Description = string(about)
	}
	return list, whole
}

var columnID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// stands says whether what a column's new cells begin with is something one of
// its cells may hold.
func (a *arriving) stands(column listdoc.Column, value json.RawMessage) bool {
	given := map[string]json.RawMessage{}
	if json.Unmarshal(value, &given) != nil {
		given = map[string]json.RawMessage{column.Holds(): value}
	}
	_, err := column.Read(given, listdoc.Places{Message: func(string) (string, string, string) { return "", "", "" }})
	return err == nil
}

func (a *arriving) list(one partList) error {
	id := a.id(one.Name)
	list, whole := a.shaped(one)
	if a.failed != nil {
		return a.failed
	}
	if !whole {
		a.leave("items", plainName(one.Title), meant.MessengerBringInUnreadable)
	}
	if there, err := a.there(id); err != nil || there {
		return err
	}
	title := []rune(strings.TrimSpace(a.text(one.Title)))
	if len(title) == 0 {
		title = []rune(plainName(a.part.channel.Name))
	}
	now := a.web.now()
	return a.me.data.Write(a.ctx, func(writer *store.Writer) error {
		file, err := writer.NewList(id, a.me.user.PK, a.me.workspace.Org, string(title[:min(len(title), listdoc.MostTitle)]), list, now)
		if err == nil {
			err = writer.MarkBroughtThing(id, broughtAs(a.of.ID, a.of.Part.N))
		}
		if err == nil {
			err = auditFile(writer, a.me, file, "created", nil, now)
		}
		if err == nil {
			err = writer.HideFile(file.PK, true)
		}
		return err
	})
}

func rowIDComing(bringing string, part int, list string, at int) string {
	return ids.Derived("Rec", 11, bringing, strconv.Itoa(part), list, strconv.Itoa(at))
}

// rows brings in the lists' items, some in a write.
func (a *arriving) rows() error {
	lists := a.part.channel.Lists
	for done := 0; a.state.At < len(lists) && done < turnRows; {
		one := lists[a.state.At]
		if a.state.Row >= min(len(one.Rows), listdoc.MostRows) || slices.Contains(a.state.Out, one.Name) {
			a.state.At, a.state.Row = a.state.At+1, 0
			continue
		}
		file, err := a.me.data.FileByID(a.ctx, a.id(one.Name))
		if err != nil {
			return err
		}
		list, err := a.me.data.ListOf(a.ctx, file.PK)
		if err != nil {
			return err
		}
		end := min(a.state.Row+writeRows, len(one.Rows), listdoc.MostRows)
		items := make([]store.ListItem, 0, end-a.state.Row)
		for at := a.state.Row; at < end; at++ {
			items = append(items, a.item(list, one, at))
		}
		if a.failed != nil {
			return a.failed
		}
		if err := a.me.data.Write(a.ctx, func(writer *store.Writer) error { return a.putRows(writer, list, one, items) }); err != nil {
			return err
		}
		done += end - a.state.Row
		a.state.Row = end
	}
	if a.state.At >= len(lists) {
		a.next(bringsLast)
	}
	return nil
}

// item is a row as an item of its list: cells its columns can't hold are empty.
func (a *arriving) item(list store.List, one partList, at int) store.ListItem {
	row := one.Rows[at]
	item := store.ListItem{ID: rowIDComing(a.of.ID, a.of.Part.N, one.Name, at), List: list.File, Cells: map[string]json.RawMessage{}}
	if row.Under > 0 && row.Under <= at {
		item.ParentID = rowIDComing(a.of.ID, a.of.Part.N, one.Name, row.Under-1)
	}
	for _, column := range list.Columns {
		value := row.Cells[column.ID]
		if len(value) == 0 {
			continue
		}
		if value = a.cell(column, value); value == nil {
			continue
		}
		kept, err := column.Read(map[string]json.RawMessage{column.Holds(): value}, listdoc.Places{Message: func(string) (string, string, string) { return "", "", "" }})
		if err == nil && kept != nil {
			item.Cells[column.ID] = kept
		}
	}
	item.Done = done(list, item)
	return item
}

func (a *arriving) putRows(writer *store.Writer, list store.List, one partList, items []store.ListItem) error {
	now := a.web.now().Unix()
	for _, item := range items {
		if there, err := writer.ItemThere(item.ID); err != nil || there {
			if err != nil {
				return err
			}
			continue
		}
		if item.ParentID != "" {
			parent, err := writer.ItemOf(list.File, item.ParentID)
			if err != nil {
				return err
			}
			item.Parent = parent.PK
		}
		item.CreatedBy, item.CreatedAt, item.UpdatedBy, item.UpdatedAt = a.me.user.PK, now, a.me.user.PK, now
		var err error
		if item.Position, err = writer.PlaceAfter(list.File, 0); err != nil {
			return err
		}
		if item, err = writer.AddListItem(item); err != nil {
			return err
		}
		if err := a.web.holdPeopleAndFiles(writer, list, item); err != nil {
			return err
		}
	}
	return nil
}
