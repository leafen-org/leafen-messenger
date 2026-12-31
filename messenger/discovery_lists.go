package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// listBefore is what a list's title, description or columns were until a time,
// and who changed them then: those of them that changed.
type listBefore struct {
	Title       string           `json:"title,omitempty"`
	Description *string          `json:"description,omitempty"`
	Schema      []listdoc.Column `json:"schema,omitempty"`
	Until       int64            `json:"until"`
	By          string           `json:"by,omitempty"`
}

// itemBefore is what cells of an item held until a time, and who changed them
// then: one that is known to have been empty has no value.
type itemBefore struct {
	Fields []listdoc.Field `json:"fields"`
	Until  int64           `json:"until"`
	By     string          `json:"by,omitempty"`
}

// discoveredItem is an item of a list as the export of a case has it: as it is
// answered, with what its cells held before, and for one deleted, when and by
// whom. Times are in seconds, as an item's are.
type discoveredItem struct {
	listRecordWire
	SaidBefore []itemBefore `json:"said_before,omitempty"`
	Deleted    bool         `json:"is_deleted,omitempty"`
	DeletedAt  int64        `json:"date_deleted,omitempty"`
	DeletedBy  string       `json:"deleted_by,omitempty"`
}

// addItems puts a list's columns and items in its object of the export, those
// deleted among them, with what they were before as far as it is kept: in the
// list's versions, to the minute, and in the changes made to its items, each.
// Whoever its items name by ID is named beside too (users.json): who made and
// changed them, and whom their cells name.
func (w *web) addItems(ctx context.Context, open openList, object map[string]any, seen map[int64]bool, idOf func(int64) string) error {
	// Those there are read first: one deleted meanwhile is among them, or
	// among those deleted.
	docs, _, err := w.wholeList(ctx, open, true)
	if err != nil {
		return err
	}
	story := listStory{idOf: idOf, columns: map[string]listdoc.Column{}, items: map[string]*itemStory{}}
	gone, err := story.read(ctx, open)
	if err != nil {
		return err
	}
	items := make([]discoveredItem, 0, len(docs))
	there := map[string]bool{}
	for _, item := range docs {
		there[item.ID] = true
		of := story.of(item.ID)
		of.reach(&story, item.UpdatedAt, cellsOf(item.Cells), open.list.Columns, change{item.UpdatedAt, item.UpdatedBy}, change{open.list.EditedAt, idOf(open.list.EditedBy)})
		items = append(items, discoveredItem{listRecordWire: itemObject(open.file.ID, open.list.Columns, item), SaidBefore: of.said})
	}
	items = append(items, story.deleted(open.file.ID, there, gone)...)
	story.lists(open.file.Title, open.list, change{open.list.EditedAt, idOf(open.list.EditedBy)})
	object["schema"], object["items"] = open.list.Columns, items
	if words := richtext.Words(open.list.Description); words != "" {
		object["description"] = words
	}
	if len(story.said) > 0 {
		object["said_before"] = story.said
	}
	named, err := open.me.data.PeopleByID(ctx, open.me.workspace, slices.Collect(maps.Keys(story.called(items))))
	if err != nil {
		return err
	}
	for _, person := range named {
		seen[person.PK] = true
	}
	return nil
}

// change is when something was changed, and by whom.
type change struct {
	at int64
	by string
}

// heldCell is what a heldCell held: a value as JSON writes it ("" for none), of a
// column's type.
type heldCell struct{ kind, value string }

// listStory is how a list came to be as it is, gone through from its first
// version on.
type listStory struct {
	idOf func(int64) string
	// columns are every column met, as last met, order the order they were met in.
	columns map[string]listdoc.Column
	order   []string
	items   map[string]*itemStory
	met     []string
	known   bool
	title   string
	list    store.List
	said    []listBefore
}

// itemStory is an item in it. cells are those known: all of them once one was
// met whole; sets are the changes made to them that are yet to be gone through.
type itemStory struct {
	item    store.ListItem
	cells   map[string]heldCell
	whole   bool
	sets    []store.ItemSet
	said    []itemBefore
	deleted change
}

func (story *listStory) of(id string) *itemStory {
	of, met := story.items[id]
	if !met {
		of = &itemStory{cells: map[string]heldCell{}}
		story.items[id], story.met = of, append(story.met, id)
	}
	return of
}

// read goes through what is kept of a list; it answers the items deleted from
// it, by their IDs, as they were when they last were.
func (story *listStory) read(ctx context.Context, open openList) (map[string]store.GoneItem, error) {
	data := open.me.data
	sets, err := data.ItemsSet(ctx, open.file.PK)
	if err != nil {
		return nil, err
	}
	deleted, err := data.ItemsGone(ctx, open.file.PK)
	if err != nil {
		return nil, err
	}
	gone := map[string]store.GoneItem{}
	for _, item := range deleted {
		gone[item.ID] = item
		// One that came back has its changes again.
		for _, set := range item.Changes {
			if !slices.ContainsFunc(sets[item.ID], func(other store.ItemSet) bool {
				return other.At == set.At && other.User == set.User && maps.EqualFunc(cellsOf(other.Cells), cellsOf(set.Cells), func(a, b heldCell) bool { return a == b })
			}) {
				sets[item.ID] = append(sets[item.ID], set)
			}
		}
	}
	for id, some := range sets {
		slices.SortStableFunc(some, func(a, b store.ItemSet) int { return cmp.Compare(a.At, b.At) })
		story.of(id).sets = some
	}
	slices.Sort(story.met)
	return gone, data.ListSteps(ctx, open.file.PK, func(step store.ListStep) error {
		edited := change{step.At, story.idOf(step.By)}
		story.lists(step.Title, step.List, edited)
		here := map[string]bool{}
		for _, item := range step.Items {
			here[item.ID] = true
			of := story.of(item.ID)
			last := edited
			if item.UpdatedAt != of.item.UpdatedAt {
				last = change{item.UpdatedAt, story.idOf(item.UpdatedBy)}
			}
			of.reach(story, item.UpdatedAt, cellsOf(item.Cells), step.List.Columns, last, edited)
			item.Cells = nil
			of.item, of.deleted = item, change{}
		}
		if step.Whole {
			for id, of := range story.items {
				if of.whole && !here[id] && of.deleted == (change{}) {
					of.deleted = edited
				}
			}
		}
		for _, id := range step.Gone {
			if of := story.of(id); of.deleted == (change{}) {
				of.deleted = edited
			}
		}
		return nil
	})
}

// lists notes what of a list itself is another than before.
func (story *listStory) lists(title string, list store.List, edited change) {
	was := listBefore{Until: edited.at, By: edited.by}
	changed := false
	if story.known {
		if title != story.title {
			was.Title, changed = story.title, true
		}
		if then := richtext.Words(story.list.Description); then != richtext.Words(list.Description) {
			was.Description, changed = &then, true
		}
		now, _ := json.Marshal(list.Columns)
		if then, _ := json.Marshal(story.list.Columns); string(now) != string(then) {
			was.Schema, changed = story.list.Columns, true
		}
	}
	if changed {
		story.said = append(story.said, was)
	}
	story.known, story.title, story.list = true, title, list
}

// meet takes the columns of a version in, once its items were gone through.
func (story *listStory) meet(columns []listdoc.Column) {
	for _, column := range columns {
		if _, met := story.columns[column.ID]; !met {
			story.order = append(story.order, column.ID)
		}
		story.columns[column.ID] = column
	}
}

// reach goes through the changes made to an item up to a time, to how it was
// then: what is still another than after them was changed otherwise (last), a
// column taken out of the list say (edited).
func (of *itemStory) reach(story *listStory, at int64, cells map[string]heldCell, columns []listdoc.Column, last, edited change) {
	story.meet(columns)
	typeCells(cells, story.columns)
	for range of.before(story, at, cells) {
		of.set(story)
	}
	became := maps.Clone(cells)
	kept := map[string]bool{}
	for _, column := range columns {
		kept[column.ID] = true
	}
	dropped := map[string]heldCell{}
	for id := range of.cells {
		if _, still := became[id]; still {
			continue
		}
		if kept[id] {
			became[id] = heldCell{}
		} else {
			dropped[id] = heldCell{}
		}
	}
	of.become(story, became, last)
	of.become(story, dropped, edited)
	of.whole = true
}

// before is how many of the changes yet to be gone through were made before an
// item was as it is met, changed last at a time: those of an earlier second,
// and those of its own second up to the last after which it stands so. The rest
// of that second came after; where it never stands so, all did before.
func (of *itemStory) before(story *listStory, at int64, cells map[string]heldCell) int {
	many, stood := 0, -1
	then := itemStory{cells: maps.Clone(of.cells)}
	for ; many < len(of.sets) && of.sets[many].At <= at; many++ {
		if of.sets[many].At == at && then.stands(cells) {
			stood = many
		}
		now := cellsOf(of.sets[many].Cells)
		typeCells(now, story.columns)
		maps.Copy(then.cells, now)
	}
	if stood >= 0 && !then.stands(cells) {
		return stood
	}
	return many
}

// stands says whether an item's cells are these.
func (of *itemStory) stands(cells map[string]heldCell) bool {
	for id, value := range cells {
		if of.cells[id] != value {
			return false
		}
	}
	for id, value := range of.cells {
		if _, there := cells[id]; !there && value.value != "" {
			return false
		}
	}
	return true
}

// set goes through the next change made to an item's cells.
func (of *itemStory) set(story *listStory) {
	next := of.sets[0]
	of.sets = of.sets[1:]
	cells := cellsOf(next.Cells)
	typeCells(cells, story.columns)
	of.become(story, cells, change{next.At, next.User})
}

// become has cells hold what they do from a change on, and notes what those of
// them that were known held until then.
func (of *itemStory) become(story *listStory, cells map[string]heldCell, by change) {
	was := map[string]heldCell{}
	for id, now := range cells {
		then, known := of.cells[id]
		if (known || of.whole) && then.value != now.value || then.value != "" && then != now {
			was[id] = then
		}
		of.cells[id] = now
	}
	if len(was) > 0 {
		of.said = append(of.said, itemBefore{Fields: story.fields(was), Until: by.at, By: by.by})
	}
}

// fields are cells as an item's are answered, in the order of their columns.
func (story *listStory) fields(cells map[string]heldCell) []listdoc.Field {
	fields := []listdoc.Field{}
	add := func(id string) {
		column := story.columns[id]
		if column.ID = id; cells[id].kind != "" {
			column.Type = cells[id].kind
		}
		fields = append(fields, column.Cell(json.RawMessage(cells[id].value)))
	}
	for _, id := range story.order {
		if _, there := cells[id]; there {
			add(id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(cells)) {
		if _, met := story.columns[id]; !met {
			add(id)
		}
	}
	return fields
}

// deleted are the items a list has no more, the first deleted first.
func (story *listStory) deleted(list string, there map[string]bool, gone map[string]store.GoneItem) []discoveredItem {
	items := []discoveredItem{}
	for id := range gone {
		story.of(id)
	}
	for _, id := range story.met {
		if there[id] {
			continue
		}
		of := story.items[id]
		record := listRecordWire{ID: id, ListID: list, DateCreated: of.item.CreatedAt, CreatedBy: story.idOf(of.item.CreatedBy), UpdatedBy: story.idOf(of.item.UpdatedBy),
			UpdatedTimestamp: strconv.FormatInt(of.item.UpdatedAt, 10), ParentRecordID: of.item.ParentID, Archived: of.item.Archived}
		if last, kept := gone[id]; kept && last.DeletedAt/60 >= of.deleted.at/60 {
			by := change{last.UpdatedAt, last.Updated}
			for len(of.sets) > 0 {
				of.set(story)
			}
			cells := cellsOf(last.Cells)
			typeCells(cells, story.columns)
			of.become(story, cells, by)
			of.deleted = change{last.DeletedAt, story.idOf(last.DeletedBy)}
			record.DateCreated, record.CreatedBy, record.UpdatedBy = last.CreatedAt, last.Created, last.Updated
			record.UpdatedTimestamp, record.ParentRecordID, record.Archived = strconv.FormatInt(last.UpdatedAt, 10), last.ParentID, last.Archived
		}
		if of.item.ID == "" && gone[id].ID == "" {
			// Only ever named as one that came and went.
			continue
		}
		held := maps.Clone(of.cells)
		maps.DeleteFunc(held, func(_ string, value heldCell) bool { return value.value == "" })
		record.Fields = story.fields(held)
		items = append(items, discoveredItem{listRecordWire: record, SaidBefore: of.said, Deleted: true, DeletedAt: of.deleted.at, DeletedBy: of.deleted.by})
	}
	slices.SortStableFunc(items, func(a, b discoveredItem) int { return cmp.Compare(a.DeletedAt, b.DeletedAt) })
	return items
}

// called are those items name by ID: who made, changed and deleted them, and
// whom their cells name.
func (story *listStory) called(items []discoveredItem) map[string]bool {
	called := map[string]bool{}
	of := func(fields []listdoc.Field) {
		for _, field := range fields {
			for _, value := range []json.RawMessage{field.User, field.Vote} {
				for _, id := range listdoc.Strings(value) {
					called[id] = true
				}
			}
		}
	}
	for _, item := range items {
		called[item.CreatedBy], called[item.UpdatedBy], called[item.DeletedBy] = true, true, true
		of(item.Fields)
		for _, was := range item.SaidBefore {
			called[was.By] = true
			of(was.Fields)
		}
	}
	return called
}

// cellsOf reads cells as they are kept: each value as JSON writes it here, "" for
// one emptied; one kept aside as its column's while it was of another type.
func cellsOf(kept map[string]json.RawMessage) map[string]heldCell {
	cells := make(map[string]heldCell, len(kept))
	for name, value := range kept {
		id, kind, aside := strings.Cut(name, "~")
		if _, there := kept[id]; aside && there {
			continue
		}
		read := heldCell{kind: kind}
		if text, err := json.Marshal(value); err == nil && string(text) != "null" {
			read.value = string(text)
		}
		cells[id] = read
	}
	return cells
}

// typed gives cells the type of their column, those kept aside theirs.
func typeCells(cells map[string]heldCell, columns map[string]listdoc.Column) {
	for id, value := range cells {
		if value.kind == "" {
			value.kind = columns[id].Type
			cells[id] = value
		}
	}
}
