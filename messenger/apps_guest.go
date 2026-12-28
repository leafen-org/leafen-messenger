package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// guestApps are the apps' lines as a guest reads them: those they use — whose
// bot they see (seen), or that offer them a command or a shortcut —, and none
// theirs to look after or delete, one they made as a member neither.
func guestApps(apps []appObjectWire, seen []store.Person, commands []store.SlashCommand, shortcuts []store.Shortcut) []appObjectWire {
	uses := map[string]bool{}
	for _, bot := range seen {
		uses[bot.ID] = true
	}
	for _, one := range commands {
		uses[one.App] = true
	}
	for _, one := range shortcuts {
		uses[one.App] = true
	}
	kept, no := []appObjectWire{}, false
	for _, app := range apps {
		if app.IsInstalled && (uses[app.BotUser] || uses[app.ID]) {
			app.CanManage, app.CanDelete, app.SettingsKept = &no, false, false
			kept = append(kept, app)
		}
	}
	return kept
}

// guestAppInfo is apps.info as a guest calls it: what an app they use is —
// its home, messages and about —, never how it is made (its credentials,
// tokens, manifest or who looks after it); whether the caller is a guest.
func (w *web) guestAppInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	me, _, guest, err := w.guestCalling(ctx, call)
	if err != nil || !guest {
		return nil, false, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, true, err
	}
	return slackapi.Answer(appInfoAnswer{App: appObject(one.app, one.manifest)}), true, nil
}
