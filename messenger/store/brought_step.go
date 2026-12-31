package store

// What came in from another Leafen by a link (bring_in.go). Its files, canvases
// and lists are hidden until all of it is here, and its workflows say what they
// came as: the bringing in, its part, the workflow's own name in that part and
// what it did then, so that it is known which were changed here since. One made
// of another says the same. A canvas, a list or a channel that holds words that
// came in is in brought_things, by its ID (MarkBroughtThing).
const stepBroughtMark = `
ALTER TABLE workflows ADD COLUMN brought TEXT NOT NULL DEFAULT '';
CREATE TABLE brought_things (
	id TEXT PRIMARY KEY,
	brought TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX workflows_brought ON workflows(brought) WHERE brought != '';
`
