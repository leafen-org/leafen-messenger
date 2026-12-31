package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// commentPage is how many of a canvas's comments are read at once.
const commentPage = 500

// saidBefore is what a comment said until a time, and who changed it then.
type saidBefore struct {
	Text   string          `json:"text"`
	Blocks json.RawMessage `json:"blocks,omitempty"`
	Until  int64           `json:"until"`
	By     string          `json:"by,omitempty"`
}

// discoveredComment is a comment as the export of a case has it: as it is
// answered, with what it said before, and for one deleted, when and by whom
// (nobody where it went with its canvas). Times are in milliseconds, as a
// comment's are.
type discoveredComment struct {
	fileCommentWire
	SaidBefore []saidBefore `json:"said_before,omitempty"`
	Deleted    bool         `json:"is_deleted,omitempty"`
	DeletedAt  int64        `json:"date_deleted,omitempty"`
	DeletedBy  string       `json:"deleted_by,omitempty"`
}

// addComments puts what was said of a canvas or a list in its object of the
// export (comments), the oldest first: the comments there, and those deleted
// and what others said before they were changed as far as it is kept (a legal
// hold keeps it). seen takes who is named.
func (w *web) addComments(ctx context.Context, me caller, file store.File, object map[string]any, seen map[int64]bool) error {
	comments := []discoveredComment{}
	for after := ""; ; {
		page, err := me.data.Comments(ctx, file.PK, after, commentPage)
		if err != nil {
			return err
		}
		records, err := w.commentRecords(ctx, me, page)
		if err != nil {
			return err
		}
		for at, record := range records {
			seen[page[at].User] = true
			comments = append(comments, discoveredComment{fileCommentWire: record})
		}
		if len(page) < commentPage {
			break
		}
		after = page[len(page)-1].ID
	}
	kept, err := me.data.CommentsKept(ctx, file.PK)
	if err != nil {
		return err
	}
	who := []int64{}
	for _, one := range kept {
		who = append(who, one.User, one.By)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, who)
	if err != nil {
		return err
	}
	at := map[string]int{}
	for place, one := range comments {
		at[one.ID] = place
	}
	for _, one := range kept {
		for _, person := range []int64{one.User, one.By} {
			if person != 0 {
				seen[person] = true
			}
		}
		place, there := at[one.ID]
		if !there {
			// A deleted one: its last words come with its end, later than
			// those before its changes.
			comments = append(comments, discoveredComment{fileCommentWire: commentObject(one.Comment, people)})
			place = len(comments) - 1
			at[one.ID] = place
		}
		if !one.Deleted {
			comments[place].SaidBefore = append(comments[place].SaidBefore, saidBefore{Text: one.Text, Blocks: json.RawMessage(one.Blocks), Until: one.Until, By: people[one.By].ID})
			continue
		}
		last := &comments[place]
		last.fileCommentWire = commentObject(one.Comment, people)
		last.Deleted, last.DeletedAt, last.DeletedBy = true, one.Until, people[one.By].ID
		if last.Files, err = w.keptFiles(ctx, me, one.Files); err != nil {
			return err
		}
	}
	if len(comments) == 0 {
		return nil
	}
	slices.SortStableFunc(comments, func(a, b discoveredComment) int { return int(a.Created - b.Created) })
	object["comments"] = comments
	return nil
}

// keptFiles are the files that were in a deleted comment, as far as they are
// still there.
func (w *web) keptFiles(ctx context.Context, me caller, numbers []int64) ([]fileWire, error) {
	files := []fileWire{}
	for _, number := range numbers {
		file, err := me.data.FileByPK(ctx, number)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
		if err != nil {
			return nil, err
		}
		files = append(files, w.fileRecord(ctx, file, people))
	}
	return files, nil
}
