package messenger

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// heldAs is a photo of a size whose EXIF says how its camera was held.
func heldAs(t *testing.T, width, height int, held uint16) []byte {
	t.Helper()
	out := bytes.Buffer{}
	if err := jpeg.Encode(&out, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	tiff = append(binary.BigEndian.AppendUint16(tiff, held), 0, 0, 0, 0, 0, 0)
	segment := append([]byte("Exif\x00\x00"), tiff...)
	said := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(segment)+2))
	return append(append(append([]byte{0xFF, 0xD8}, said...), segment...), out.Bytes()[2:]...)
}

func pictured(t *testing.T, width, height int) []byte {
	t.Helper()
	out := bytes.Buffer{}
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A picture says how large it is shown as soon as it is a file, turned as its
// camera was; one from before that was kept says it once it has been opened;
// and what is no picture, or one that can't be read, says nothing.
func TestPictureSizes(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	info := func(id string) map[string]any {
		return ok(t, call(t, routes, admin, "files.info", map[string]string{"file": id}), "files.info")["file"].(map[string]any)
	}
	put := func(name string, content []byte) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(content))}), "upload url")
		if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), string(content)); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, said)
		}
		id := got["file_id"].(string)
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`}), "complete")
		return id
	}
	size := func(id string) [2]any { file := info(id); return [2]any{file["original_w"], file["original_h"]} }
	first := put("wide.png", pictured(t, 640, 400))
	for _, one := range []struct {
		id   string
		want [2]any
	}{
		{first, [2]any{640.0, 400.0}},
		{put("held.jpg", heldAs(t, 64, 40, 1)), [2]any{64.0, 40.0}},
		{put("turned.jpg", heldAs(t, 64, 40, 6)), [2]any{40.0, 64.0}},
		{put("broken.png", []byte("no picture")), [2]any{nil, nil}},
		{put("words.txt", pictured(t, 64, 40)), [2]any{nil, nil}},
	} {
		if got := size(one.id); got != one.want {
			t.Errorf("%v: %v, not %v", info(one.id)["name"], got, one.want)
		}
	}
	file, err := service.Data().FileByID(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error { return writer.SetPicture(file.PK, 0, 0) }); err != nil {
		t.Fatal(err)
	}
	if got := size(first); got != [2]any{nil, nil} {
		t.Fatalf("one from before: %v", got)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, info(first)["url_private"].(string), ""); status != http.StatusOK {
		t.Fatalf("opened: %d", status)
	}
	if got := size(first); got != [2]any{640.0, 400.0} {
		t.Fatalf("once it was opened: %v", got)
	}
}

// What a photo says of itself is read no further than it goes.
func TestOnItsSideStopsAtTheEnd(t *testing.T) {
	whole := heldAs(t, 64, 40, 8)
	for end := range len(whole) {
		onItsSide(whole[:end])
	}
	if !onItsSide(whole) {
		t.Fatal("a photo held on its side isn't")
	}
	for at := range min(60, len(whole)) {
		for _, one := range []byte{0, 1, 0x7F, 0xFF} {
			broken := bytes.Clone(whole)
			broken[at] = one
			onItsSide(broken)
		}
	}
}

// A picture in a channel shared with another server says how large it is there
// too, before anyone there has opened it.
func TestPictureSizesReachTheOtherServer(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	content := pictured(t, 120, 90)
	got := ok(t, callAt(t, atA, admin, "ada@a.test", "files.getUploadURLExternal", map[string]string{"filename": "plan.png", "length": strconv.Itoa(len(content))}), "url")
	address := got["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = strings.TrimSuffix(atA, "/messenger") + address
	}
	response, err := http.Post(address, "image/png", bytes.NewReader(content))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("upload: %v %v", response, err)
	}
	response.Body.Close()
	ok(t, callAt(t, atA, admin, "ada@a.test", "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": channel}), "share")
	eventually(t, "the picture's size on B", func() bool {
		for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if files, _ := one.(map[string]any)["files"].([]any); len(files) > 0 {
				file := files[0].(map[string]any)
				return file["original_w"] == 120.0 && file["original_h"] == 90.0
			}
		}
		return false
	})
}
