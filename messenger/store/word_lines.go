package store

// stepWordLines keeps how many lines each file of words has, so that its card
// has their room before its first ones are read: 0 until it is known. An
// upload's waits with it until it is a file.
const stepWordLines = `
ALTER TABLE files ADD COLUMN word_lines INTEGER NOT NULL DEFAULT 0;
ALTER TABLE file_uploads ADD COLUMN word_lines INTEGER NOT NULL DEFAULT 0;
`

// SetUploadLines keeps how many lines the file of words an upload brought has.
func (w *Writer) SetUploadLines(id string, lines int64) error {
	_, err := w.exec(`UPDATE file_uploads SET word_lines = ? WHERE id = ?`, lines, id)
	return err
}

// SetFileLines keeps how many lines a file of words has, as its bytes (key) are.
func (w *Writer) SetFileLines(file int64, key string, lines int64) error {
	_, err := w.exec(`UPDATE files SET word_lines = ? WHERE pk = ? AND stored_key = ?`, lines, file, key)
	return err
}
