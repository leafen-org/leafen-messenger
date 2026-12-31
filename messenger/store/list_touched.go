package store

// stepListTouched has a list say which of its versions was the last kept whole,
// 0 for one that is yet to be, and the items written since: the next versions are
// what those are now, with the rest of the list unread (list_versions.go). A list
// that had versions before keeps its next one whole.
const stepListTouched = `
ALTER TABLE lists ADD COLUMN whole INTEGER NOT NULL DEFAULT 0;
CREATE TABLE list_touched (
	list INTEGER NOT NULL REFERENCES lists(file) ON DELETE CASCADE,
	item TEXT NOT NULL,
	PRIMARY KEY (list, item)
) STRICT, WITHOUT ROWID;
CREATE TRIGGER list_items_made AFTER INSERT ON list_items WHEN (SELECT whole FROM lists WHERE file = new.list) > 0 BEGIN
	INSERT OR IGNORE INTO list_touched (list, item) VALUES (new.list, new.id);
END;
CREATE TRIGGER list_items_changed AFTER UPDATE ON list_items WHEN (SELECT whole FROM lists WHERE file = new.list) > 0 BEGIN
	INSERT OR IGNORE INTO list_touched (list, item) VALUES (new.list, new.id);
END;
CREATE TRIGGER list_items_gone AFTER DELETE ON list_items WHEN (SELECT whole FROM lists WHERE file = old.list) > 0 BEGIN
	INSERT OR IGNORE INTO list_touched (list, item) VALUES (old.list, old.id);
END;
`
