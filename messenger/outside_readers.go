package messenger

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What people from outside read that no conversation is named by: a canvas, a
// list or a file they open, what is said on one, the profile of someone they
// are in a conversation with, and what a workspace shows everyone in it
// (AgentSends).

// copiedFrom are the arguments that name a file a method takes something of
// and leaves as it is; "" is every file the method names.
var copiedFrom = map[string]string{
	"canvases.copy": "canvas_id", "files.share": "", "files.bring": "files", "conversations.tabs.add": "",
}

// profileShown are the methods that change what others are shown of someone,
// workspaceShown those that change what everyone in a workspace is: words of
// its own, or a picture.
var (
	profileShown = map[string]bool{
		"users.profile.set": true, "users.scheduledStatus.set": true, "users.setPhoto": true, "users.setNameRecording": true,
	}
	workspaceShown = map[string]bool{
		"team.autoReplies.save": true, "admin.teams.settings.setName": true, "admin.teams.settings.setDescription": true, "admin.teams.settings.setIcon": true,
		"admin.customize.set": true, "admin.emoji.addAlias": true, "admin.emoji.rename": true,
	}
)

// botShown are the methods that change what others are shown of a bot: a
// workflow's name and picture, and an app's picture.
var botShown = map[string]bool{workflowsUpdateMethod: true, workflowsSetPhotoMethod: true, appsIconSetMethod: true}

// botsChanged are the bots whose name or picture a call changes, and whose
// they are: none for a workflow whose title stays, or for what its method
// refuses.
func (asked *question) botsChanged() ([]int64, string, string, error) {
	if asked.call.Method == appsIconSetMethod {
		_, app, _, err := asked.web.app(asked.ctx, asked.call)
		if err != nil {
			return nil, "", "", refusedAlone(err)
		}
		installations, err := asked.me.data.Installations(asked.ctx, app.Org, app.ID)
		bots := []int64{}
		for _, one := range installations {
			if one.BotUser != 0 {
				bots = append(bots, one.BotUser)
			}
		}
		return bots, app.ID, app.Name, err
	}
	workflow, _, err := asked.web.workflowByID(asked.ctx, asked.me, arg(asked.call, "workflow_id"))
	if err != nil {
		return nil, "", "", refusedAlone(err)
	}
	if _, titled := asked.call.Args["title"]; asked.call.Method == workflowsUpdateMethod && (!titled || arg(asked.call, "title") == workflow.Title) {
		return nil, "", "", nil
	}
	return []int64{workflow.Bot}, workflow.ID, workflow.Title, nil
}

// openedElsewhere are the workflow a call lets the people of connected
// organizations find and run, who couldn't until now, and one they can whose
// name or description it changes.
func (asked *question) openedElsewhere() ([]account.OutsidePlace, error) {
	call := asked.call
	if call.Method != workflowsUpdateMethod {
		return nil, nil
	}
	workflow, _, err := asked.web.workflowByID(asked.ctx, asked.me, arg(call, "workflow_id"))
	if err != nil {
		return nil, refusedAlone(err)
	}
	open, err := asked.me.data.WorkflowOutside(asked.ctx, workflow.ID)
	if err != nil {
		return nil, refusedAlone(err)
	}
	stays := open
	if _, there := call.Args["outside"]; there {
		stays = flag(call, "outside")
	}
	changed := func(name, was string) bool {
		_, there := call.Args[name]
		return there && arg(call, name) != was
	}
	if !stays || open && !changed("title", workflow.Title) && !changed("description", workflow.About) {
		return nil, nil
	}
	// Not the same place as its bot's name and picture: a yes to those opens nothing.
	return []account.OutsidePlace{{ID: workflow.ID + ":elsewhere", Shown: true, Name: asked.say("이어진 조직의 사람도 찾아 쓰는 워크플로 %s",
		"a workflow the people of connected organizations find and run too, %s", quoted(workflow.Title))}}, nil
}

// refusedAlone leaves out a refusal, which its method answers itself.
func refusedAlone(err error) error {
	if isRefusal(err) || errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// shownOutside are the places a call changes, besides the conversations it
// names, that people from outside are shown.
func (asked *question) shownOutside() ([]account.OutsidePlace, error) {
	method := asked.call.Method
	places := []account.OutsidePlace{}
	// What is asked about by itself, sharing one or deleting it, puts no words in it.
	if !asksAgents(method) && !strings.HasPrefix(method, "chat.") {
		for _, id := range asked.filesWritten() {
			file, err := asked.me.data.FileByID(asked.ctx, id)
			known := err == nil
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			outside := keeperOf(asked.ctx, asked.me.data, id) != ""
			if !outside && known {
				if outside, err = asked.me.data.FileReadOutside(asked.ctx, file.PK); err != nil {
					return nil, err
				}
			}
			if outside {
				places = append(places, account.OutsidePlace{ID: id, Name: quoted(cmpOr(file.Title, file.Name, id)), Kept: true})
			}
		}
	}
	shown := account.OutsidePlace{Shown: true}
	outside, err := false, error(nil)
	switch {
	case method == workflowsStepsSubmitMethod:
		// A form of another server's workflow is answered there (submitElsewhere).
		run, err := asked.me.data.RemoteRunByID(asked.ctx, arg(asked.call, "run_id"))
		if err != nil {
			return places, ignoring(err, store.ErrNotFound)
		}
		known, err := asked.me.data.RemoteServerByID(asked.ctx, run.Server)
		if err != nil {
			return places, ignoring(err, store.ErrNotFound)
		}
		return append(places, account.OutsidePlace{ID: known.ID, Name: asked.say("%s 서버의 워크플로 양식", "a form of a workflow at the server %s", known.Address)}), nil
	case profileShown[method]:
		person := asked.me.user.PK
		shown.ID = asked.me.user.ID
		if id := arg(asked.call, "user"); id != "" && id != shown.ID {
			other, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				return places, nil
			} else if err != nil {
				return nil, err
			}
			person, shown.ID = other.PK, id
		}
		shown.Name = asked.say("프로필과 상태", "profile and status")
		outside, err = asked.me.data.SeenOutside(asked.ctx, person)
	case botShown[method]:
		opened, err := asked.openedElsewhere()
		if err != nil {
			return places, err
		}
		places = append(places, opened...)
		bots, id, name, err := asked.botsChanged()
		if err != nil {
			return places, err
		}
		shown.ID, shown.Name = id, quoted(name)
		for _, bot := range bots {
			if outside, err = asked.me.data.SeenOutside(asked.ctx, bot); err != nil || outside {
				break
			}
		}
		if err != nil {
			return nil, err
		}
	case workspaceShown[method]:
		shown.ID, shown.Name = asked.me.workspace.ID, quoted(asked.me.workspace.Name)
		outside, err = asked.me.data.OutsideIn(asked.ctx, asked.me.workspace.Org)
	default:
		return places, nil
	}
	if outside {
		places = append(places, shown)
	}
	return places, err
}

// filesWritten are the files a call writes in or on: those it names, and
// those the comments it names are on.
func (asked *question) filesWritten() []string {
	call, method := *asked.call, asked.call.Method
	if left, copies := copiedFrom[method]; copies && left == "" {
		return nil
	} else if copies {
		call.Args = maps.Clone(call.Args)
		delete(call.Args, left)
	}
	named := namedBy(&call)
	for _, id := range named.comments {
		if comment, err := asked.me.data.CommentByID(asked.ctx, id); err == nil {
			if file, err := asked.me.data.FileByPK(asked.ctx, comment.File); err == nil && !slices.Contains(named.files, file.ID) {
				named.files = append(named.files, file.ID)
			}
		}
	}
	return named.files
}

// opensHere is what a caller does in a canvas they have open, of what they may
// there: one a key that only reads opened, and one people from outside read,
// or whose lines an app elsewhere is told, that is open to an agent's sign-in
// to be asked about first (account.Checks.MaySendOutside), is only read. What
// is written over a live connection has nobody to ask.
func (w *web) opensHere(ctx context.Context, me caller, id, access string) (string, error) {
	access = me.opens(access)
	if access == "" || access == "read" {
		return access, nil
	}
	may, err := w.writesOutside(ctx, me)
	if err != nil || may {
		return access, err
	}
	outside := keeperOf(ctx, me.data, id) != ""
	if !outside {
		file, err := me.data.FileByID(ctx, id)
		if err == nil {
			outside, err = me.data.FileReadOutside(ctx, file.PK)
		}
		if err == nil && !outside {
			_, outside, err = w.fileGiven(ctx, me, file)
		}
		if err == nil && !outside {
			outside, err = w.toldElsewhere(ctx, me, file)
		}
		if err != nil {
			return "", err
		}
	}
	if outside {
		return "read", nil
	}
	return access, nil
}

// toldElsewhere is whether an app that runs outside the server would be told a
// line of a canvas that names its bot.
func (w *web) toldElsewhere(ctx context.Context, me caller, file store.File) (bool, error) {
	installed, err := w.apps.installed(ctx)
	for _, one := range installed {
		if one.installation.Org != file.Org || !one.hearsItsName() || len(one.runsAt(one.manifest.Settings.Events.URL)) == 0 {
			continue
		}
		if may, err := me.data.MayReadFile(ctx, one.bot.PK, file); err != nil || may {
			return may, err
		}
	}
	return false, err
}

// writesOutside is whether a caller's sign-in writes where people from outside
// read with nobody asked. Another server's person is that server's to say of.
func (w *web) writesOutside(ctx context.Context, me caller) (bool, error) {
	if me.remote != "" || w.checks.MaySendOutside == nil {
		return true, nil
	}
	return w.checks.MaySendOutside(ctx, me.account)
}

// readsThere is whether a caller only reads the canvases another server keeps,
// all of them read from outside.
func (w *web) readsThere(ctx context.Context, me caller) (bool, error) {
	may, err := w.writesOutside(ctx, me)
	return !may, err
}

// writesStill is whether a screen that may write in a canvas still does, asked
// of each edit: an agent's sign-in may have read what came from outside since
// it was last asked whether it stays (check).
func (rooms *canvasRooms) writesStill(socket *canvasSocket) bool {
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	access, err := rooms.web.opensHere(ctx, socket.me, socket.file.ID, socket.access)
	return err == nil && access == socket.access
}

// SeenOutside says whether people from outside see an account's name and photo
// in the messenger (app.Service's SeenOutside).
func (service *Service) SeenOutside(ctx context.Context, userID string) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, errors.New("messenger: its file isn't open")
	}
	person, err := data.UserOfAccount(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return data.SeenOutside(ctx, person.PK)
}
