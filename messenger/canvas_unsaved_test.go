package messenger

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
)

// refusing has the files a test's messengers keep refuse what canvases write
// until its answer is called, as one with no room does.
func refusing(t *testing.T) (again func()) {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(filepath.Dir(t.TempDir()), "*", "messenger.db"))
	if err != nil || len(found) == 0 {
		t.Fatalf("the messenger's file: %v %v", found, err)
	}
	each := func(statement string) {
		t.Helper()
		for _, path := range found {
			file, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Exec(statement); err != nil {
				t.Fatal(err)
			}
			_ = file.Close()
		}
	}
	each(`CREATE TRIGGER refuses BEFORE INSERT ON canvas_updates BEGIN SELECT RAISE(ABORT, 'synthetic'); END`)
	return func() {
		t.Helper()
		each(`DROP TRIGGER refuses`)
	}
}

// What a call changes in a canvas the file refuses changes nothing in it, on
// its screens either, so asked again it is there once; and what someone was
// writing meanwhile stays on every screen and is kept once it can be, whoever
// has it open by then.
func TestCanvasTheFileRefuses(t *testing.T) {
	routes, service := serverWith(t)
	listening := httptest.NewServer(routes)
	defer listening.Close()
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan"}), "create")["canvas_id"].(string)
	kept := func() string {
		t.Helper()
		file, err := service.Data().FileByID(t.Context(), made)
		if err != nil {
			t.Fatal(err)
		}
		state, err := service.Data().CanvasState(t.Context(), file.PK)
		if err != nil {
			t.Fatal(err)
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			t.Fatal(err)
		}
		return canvasdoc.Words(canvas.Blocks)
	}
	edit := func(words string) map[string]any {
		return call(t, routes, admin, "canvases.edit", map[string]string{"canvas_id": made,
			"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"` + words + `"}}]`})
	}
	screen := openCanvas(t, listening, admin, made)
	soon(t, "the canvas on the screen", func() bool { return strings.Contains(screen.words(), "Plan") })

	again := refusing(t)
	if got := edit("by a call"); got["ok"] != false {
		t.Fatalf("a call whose change can't be kept: %v", got)
	}
	screen.write(t, canvasdoc.Change{Operation: "insert_at_start", Blocks: paragraph("by hand")})
	if got := edit("by a call"); got["ok"] != false {
		t.Fatalf("a call while what was written can't be kept: %v", got)
	}
	other := openCanvas(t, listening, admin, made)
	soon(t, "what was written on another screen", func() bool { return strings.Contains(other.words(), "by hand") })
	if strings.Contains(other.words(), "by a call") || strings.Contains(screen.words(), "by a call") {
		t.Fatalf("a refused change shows: %q", other.words())
	}
	_ = screen.socket.Close()
	_ = other.socket.Close()

	again()
	soon(t, "what was written, kept with nobody there", func() bool { return strings.Contains(kept(), "by hand") })
	ok(t, edit("by a call"), "asked again")
	if got := kept(); strings.Count(got, "by a call") != 1 || strings.Count(got, "by hand") != 1 {
		t.Fatalf("kept: %q", got)
	}
}

// A screen of a canvas another server keeps is told by that one, through its own.
func TestCanvasOfAnotherServerItCannotSave(t *testing.T) {
	_, atB, channel := sharedPair(t)
	const member = "member0000000002"
	onB := func(method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, callAt(t, atB, member, "mo@b.test", method, args), method)
	}
	made := onB("conversations.canvases.create", map[string]string{"channel_id": channel, "document_content": `{"type":"markdown","markdown":"# Synthetic plan"}`})["canvas_id"].(string)
	connected := onB("canvases.connect", map[string]string{"canvas_id": made})
	socket, _, err := websocket.DefaultDialer.Dial(strings.Replace(atB, "http", "ws", 1)+"/canvases/"+connected["room"].(string)+"?ticket="+connected["ticket"].(string), nil)
	if err != nil {
		t.Fatal(err)
	}
	screen := screenOn(t, socket)
	soon(t, "the canvas on the screen", func() bool { return strings.Contains(screen.words(), "Synthetic plan") })
	told := func() string {
		screen.mu.Lock()
		defer screen.mu.Unlock()
		return strings.Join(screen.told, " ")
	}
	again := refusing(t)
	screen.write(t, canvasdoc.Change{Operation: "insert_at_start", Blocks: paragraph("by hand")})
	soon(t, "told it isn't saved", func() bool { return told() == "unsaved" })
	again()
	soon(t, "told it is", func() bool { return told() == "unsaved saved" })
}
