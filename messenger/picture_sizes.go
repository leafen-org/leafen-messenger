package messenger

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"io"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// How large each picture is, read from its head as its bytes come and told
// with it (original_w, original_h), so that a screen has its room before it
// comes and nothing under it moves as it does.

// headMost is how much of a picture is read for its size: a photo's stands
// after what its camera wrote of it.
const headMost = 1 << 20

// sideMost is the most pixels a side of a picture is believed to have.
const sideMost = 100_000

// headOf passes a body on and keeps its beginning.
type headOf struct {
	body io.Reader
	read []byte
}

func (head *headOf) Read(into []byte) (int, error) {
	n, err := head.body.Read(into)
	if room := headMost - len(head.read); room > 0 {
		head.read = append(head.read, into[:min(n, room)]...)
	}
	return n, err
}

// pictureSize is how wide and how high a picture is shown, 0 where its bytes
// don't say or it is none: a photo its camera held on its side is shown
// turned, as a browser does.
func pictureSize(mimetype string, from io.Reader) (int64, int64) {
	if !strings.HasPrefix(mimetype, "image/") {
		return 0, 0
	}
	head := bytes.Buffer{}
	config, kind, err := image.DecodeConfig(io.TeeReader(io.LimitReader(from, headMost), &head))
	if err != nil || config.Width < 1 || config.Height < 1 {
		return 0, 0
	}
	if kind == "jpeg" && onItsSide(head.Bytes()) {
		config.Width, config.Height = config.Height, config.Width
	}
	return int64(config.Width), int64(config.Height)
}

// onItsSide says whether a JPEG's EXIF, before its first frame, has it shown
// a quarter turned.
func onItsSide(jpeg []byte) bool {
	for at := 2; at+4 <= len(jpeg) && jpeg[at] == 0xFF; {
		marker := jpeg[at+1]
		if marker == 0xFF {
			at++
			continue
		}
		end := at + 2 + int(binary.BigEndian.Uint16(jpeg[at+2:]))
		if marker == 0xE1 {
			if tiff, ok := bytes.CutPrefix(jpeg[at+4:min(max(end, at+4), len(jpeg))], []byte("Exif\x00\x00")); ok {
				return orientation(tiff) >= 5
			}
		}
		at = end
	}
	return false
}

// orientation is what an EXIF block's first directory says of how the picture
// was held (1 to 8), 0 where it doesn't.
func orientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 0
	}
	order := binary.ByteOrder(binary.BigEndian)
	if string(tiff[:2]) == "II" {
		order = binary.LittleEndian
	}
	entries := int64(order.Uint32(tiff[4:]))
	if entries+2 > int64(len(tiff)) {
		return 0
	}
	for at, left := entries+2, order.Uint16(tiff[entries:]); left > 0 && at+12 <= int64(len(tiff)); at, left = at+12, left-1 {
		if order.Uint16(tiff[at:]) == 0x0112 {
			return order.Uint16(tiff[at+8:])
		}
	}
	return 0
}

// pictureSaid is how large a picture another server's file is, as that server
// says: 0 where it doesn't, or says what no picture is.
func pictureSaid(file map[string]any) (int64, int64) {
	wide, _ := strconv.ParseInt(mcpArg(file, "original_w"), 10, 64)
	high, _ := strconv.ParseInt(mcpArg(file, "original_h"), 10, 64)
	if wide < 1 || high < 1 || wide > sideMost || high > sideMost {
		return 0, 0
	}
	return wide, high
}

// linesSaid is how many lines another server's file of words has, as that server
// says, 0 where it doesn't.
func linesSaid(file map[string]any) int64 {
	lines, _ := strconv.ParseInt(mcpArg(file, "lines"), 10, 64)
	return min(max(lines, 0), mostWords)
}

// learnPicture reads how large a picture just answered is, once, where that
// isn't known: one here from before sizes were kept, or brought from
// elsewhere.
func (w *web) learnPicture(request *http.Request, data *store.Store, file store.File) {
	if file.Wide != 0 || !strings.HasPrefix(file.Mimetype, "image/") {
		return
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	ctx := context.WithoutCancel(request.Context())
	if area == nil {
		return
	}
	kept, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		return
	}
	defer kept.Close()
	wide, high := pictureSize(file.Mimetype, kept)
	if wide == 0 {
		wide, high = -1, -1
	}
	// Not kept, it is read again the next time.
	_ = data.Write(ctx, func(writer *store.Writer) error { return writer.SetPicture(file.PK, wide, high) })
}
