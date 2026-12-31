package messenger

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/zipentry"
	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// discoverGiven writes the canvases and lists of those asked about and their
// conversations, deleted ones that are kept among them, with their words, those
// before they were changed (said_before) and what was said of them
// (addComments): canvases.json as Markdown, lists.json as their columns and
// items (addItems) — each one as it is read, so none is held but the one being
// written. seen gets whoever they name.
func (w *web) discoverGiven(ctx context.Context, archive *zip.Writer, me caller, people []int64, conversations []store.Channel, asked store.DiscoveryQuery, seen map[int64]bool) error {
	places := []int64{}
	for _, channel := range conversations {
		places = append(places, channel.PK)
	}
	to := asked.To
	if to == 0 {
		to = 1 << 60
	}
	files, err := me.data.GivenIn(ctx, me.workspace.Org, people, places, asked.From, to)
	if err != nil {
		return err
	}
	ids := map[int64]string{}
	idOf := func(user int64) string {
		if _, known := ids[user]; !known && user != 0 {
			if named, err := me.data.PeopleByPK(ctx, me.workspace, []int64{user}); err == nil {
				ids[user], seen[user] = named[user].ID, true
			}
		}
		return ids[user]
	}
	// Each says who made it and, apart, who last changed it and when, by the
	// names a file's object has for them: what it says now may be a
	// colleague's words over its maker's.
	objectOf := func(file store.File, editedBy, editedAt int64) map[string]any {
		object := map[string]any{"id": file.ID, "title": file.Title, "date_created": file.CreatedAt}
		if id := idOf(file.User); id != "" {
			object["user"] = id
		}
		if id := idOf(editedBy); id != "" {
			object["last_editor"], object["edit_timestamp"] = id, editedAt
		}
		if file.Deleted {
			object["is_deleted"] = true
		}
		return object
	}
	canvases, err := jsonArrayIn(archive, "canvases.json")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Filetype == store.ListFiletype {
			continue
		}
		// One whose words are gone is there for what was said of it alone.
		kept, err := me.data.CanvasOf(ctx, file.PK)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		object, there, now := objectOf(file, kept.EditedBy, kept.EditedAt), err == nil, ""
		if there {
			state, err := me.data.CanvasState(ctx, file.PK)
			if err != nil {
				return err
			}
			canvas, err := canvasdoc.Read(state)
			if err != nil {
				return err
			}
			now = canvasdoc.Markdown(canvas.Blocks)
			object["document_content"] = markdownWire{Type: "markdown", Markdown: now}
		}
		if err := w.addComments(ctx, me, file, object, seen); err != nil {
			return err
		}
		if err := canvases.addLong(object, "said_before", func(add func(any) error) error {
			if !there {
				return nil
			}
			return canvasBefore(ctx, me.data, file, now, change{kept.EditedAt, idOf(kept.EditedBy)}, idOf, add)
		}); err != nil {
			return err
		}
	}
	if err := canvases.end(); err != nil {
		return err
	}
	lists, err := jsonArrayIn(archive, "lists.json")
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Filetype != store.ListFiletype {
			continue
		}
		list, err := me.data.ListOf(ctx, file.PK)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		object := objectOf(file, list.EditedBy, list.EditedAt)
		if err == nil {
			if err := w.addItems(ctx, openList{me: me, file: file, list: list}, object, seen, idOf); err != nil {
				return err
			}
		}
		if err := w.addComments(ctx, me, file, object, seen); err != nil {
			return err
		}
		if err := lists.add(object); err != nil {
			return err
		}
	}
	return lists.end()
}

type markdownWire struct {
	Type     string `json:"type"`
	Markdown string `json:"markdown"`
}

// canvasSaid is what a canvas said until a time, in seconds, and who changed it
// then: its title and its words, those of them that changed.
type canvasSaid struct {
	Title   string        `json:"title,omitempty"`
	Content *markdownWire `json:"document_content,omitempty"`
	Until   int64         `json:"until"`
	By      string        `json:"by,omitempty"`
}

// canvasBefore gives what a canvas said before it was changed to what it says
// now, the first first, by its versions: one for each minute someone edited it.
func canvasBefore(ctx context.Context, data *store.Store, file store.File, now string, edited change, idOf func(int64) string, add func(any) error) error {
	versions, err := data.CanvasVersions(ctx, file.PK, 0, math.MaxInt32)
	if err != nil || len(versions) == 0 {
		return err
	}
	title, words, met := "", "", false
	next := func(newTitle, newWords string, by change) error {
		was := canvasSaid{Until: by.at, By: by.by}
		if newTitle != title {
			was.Title = title
		}
		if newWords != words {
			was.Content = &markdownWire{Type: "markdown", Markdown: words}
		}
		changed := met && (newTitle != title || newWords != words)
		title, words, met = newTitle, newWords, true
		if !changed {
			return nil
		}
		return add(was)
	}
	for _, version := range slices.Backward(versions) {
		state, err := data.CanvasVersionState(ctx, file.PK, version.Version)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			return err
		}
		if err := next(version.Title, canvasdoc.Markdown(canvas.Blocks), change{version.EditedAt, idOf(version.EditedBy)}); err != nil {
			return err
		}
	}
	return next(file.Title, now, edited)
}

// jsonArray is a file of an export that is a JSON array, written an item at
// a time just as the whole of it at once would be.
type jsonArray struct {
	out   io.Writer
	items int
}

// jsonArrayIn begins one in an archive.
func jsonArrayIn(archive *zip.Writer, name string) (*jsonArray, error) {
	out, err := zipentry.Create(archive, name)
	return &jsonArray{out: out}, err
}

// exportIndent is how an export's JSON files are indented.
const exportIndent = "    "

func (array *jsonArray) add(item any) error {
	raw, err := json.MarshalIndent(item, exportIndent, exportIndent)
	if err != nil {
		return err
	}
	return array.write(string(raw))
}

// write writes what an item is written as, or its beginning, in its place.
func (array *jsonArray) write(raw string) error {
	before := ",\n" + exportIndent
	if array.items == 0 {
		before = "[\n" + exportIndent
	}
	array.items++
	_, err := io.WriteString(array.out, before+raw)
	return err
}

// addLong is add for an item with a list too long to be held (each gives it),
// written one at a time as the last of what the item has; no list where there
// is none.
func (array *jsonArray) addLong(item any, name string, each func(add func(any) error) error) error {
	raw, err := json.MarshalIndent(item, exportIndent, exportIndent)
	if err != nil {
		return err
	}
	within := exportIndent + exportIndent
	closing := "\n" + exportIndent + "}"
	if err := array.write(strings.TrimSuffix(string(raw), closing)); err != nil {
		return err
	}
	before := ",\n" + within + strconv.Quote(name) + ": [\n" + within + exportIndent
	if err := each(func(one any) error {
		raw, err := json.MarshalIndent(one, within+exportIndent, exportIndent)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(array.out, before); err != nil {
			return err
		}
		before = ",\n" + within + exportIndent
		_, err = array.out.Write(raw)
		return err
	}); err != nil {
		return err
	}
	if before == ",\n"+within+exportIndent {
		closing = "\n" + within + "]" + closing
	}
	_, err = io.WriteString(array.out, closing)
	return err
}

func (array *jsonArray) end() error {
	closing := "\n]\n"
	if array.items == 0 {
		closing = "[]\n"
	}
	_, err := io.WriteString(array.out, closing)
	return err
}
