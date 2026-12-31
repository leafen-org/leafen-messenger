package store

import (
	"database/sql/driver"
	"strings"

	"modernc.org/sqlite"
)

// stepSearchFolded keeps, for what was said and shared before, the terms a
// message and a file are kept with from now on (search_index.go). Only what
// lacks some is written: most messages have none beside the engine's. Of a
// canvas, whose words weren't all held, they are made anew.
const stepSearchFolded = `
UPDATE messages SET search_terms = trim(search_terms || ' ' || leafen_messenger_own_terms(text))
	WHERE deleted_at IS NULL AND text != '' AND leafen_messenger_own_terms(text) != '';
UPDATE files SET search_terms = trim(search_terms || ' ' || leafen_messenger_own_terms(name || ' ' || title))
	WHERE deleted_at IS NULL AND pk NOT IN (SELECT file FROM canvases) AND leafen_messenger_own_terms(name || ' ' || title) != '';
UPDATE files SET search_terms = leafen_messenger_canvas_terms(title, canvases.words) FROM canvases
	WHERE canvases.file = files.pk AND files.deleted_at IS NULL;`

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_messenger_own_terms", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		return ownTerms(text), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("leafen_messenger_canvas_terms", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		title, _ := args[0].(string)
		words, _ := args[1].(string)
		return canvasTerms(title, words), nil
	})
}

// ownTerms is what searchTerms keeps of a text beside the engine's terms.
func ownTerms(text string) string {
	terms := &strings.Builder{}
	writeOwnTerms(terms, text)
	return strings.TrimSpace(terms.String())
}
