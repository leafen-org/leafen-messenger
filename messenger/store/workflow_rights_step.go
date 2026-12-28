package store

import "context"

// rightsUntold notes a file whose workflows ran as the messenger itself, past
// what who published them may do: a step that did more than that stops from now
// on, and their publishers and the administrators are yet to be told which.
const rightsUntold = "workflow_rights_untold"

// stepWorkflowRights leaves the note where a workflow is published.
const stepWorkflowRights = `INSERT INTO messenger_meta (key, value) SELECT '` + rightsUntold + `', '1'
	WHERE EXISTS (SELECT 1 FROM workflows WHERE published IS NOT NULL AND deleted_at IS NULL) ON CONFLICT DO NOTHING;`

// WorkflowRightsUntold says whether the file still has that note.
func (store *Store) WorkflowRightsUntold(ctx context.Context) (bool, error) {
	return store.noted(ctx, rightsUntold)
}

// WorkflowRightsTold takes the note away.
func (w *Writer) WorkflowRightsTold() error {
	_, err := w.exec(`DELETE FROM messenger_meta WHERE key = ?`, rightsUntold)
	return err
}
