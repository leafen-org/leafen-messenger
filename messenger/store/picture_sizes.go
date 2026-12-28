package store

// stepPictureSizes keeps how wide and how high each picture is, in pixels as
// it is shown, so that its room is there before it comes: 0 until it is
// read, -1 where it can't be. An upload's waits with it until it is a file.
const stepPictureSizes = `
ALTER TABLE files ADD COLUMN picture_w INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN picture_h INTEGER NOT NULL DEFAULT 0;
ALTER TABLE file_uploads ADD COLUMN picture_w INTEGER NOT NULL DEFAULT 0;
ALTER TABLE file_uploads ADD COLUMN picture_h INTEGER NOT NULL DEFAULT 0;
`

// SetUploadPicture keeps how large the picture an upload brought is.
func (w *Writer) SetUploadPicture(id string, width, height int64) error {
	_, err := w.exec(`UPDATE file_uploads SET picture_w = ?, picture_h = ? WHERE id = ?`, width, height, id)
	return err
}

// SetPicture keeps how large a picture already a file is.
func (w *Writer) SetPicture(file, width, height int64) error {
	_, err := w.exec(`UPDATE files SET picture_w = ?, picture_h = ? WHERE pk = ?`, width, height, file)
	return err
}
