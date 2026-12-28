package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Taking someone out of a workspace ends nothing of theirs outside the
// messenger, and whoever did it is told what is still open to them: the
// server's other services they use, by name alone — what they have there, and
// how much, a workspace's administrator may not know. The server's
// administrator is told where the account is deactivated for all of them.
//
// Nothing is said of someone invited who hasn't come: that an address has an
// account on the server is the server's to keep. An app hears what the Web
// API answers, nothing more.

// stillUsed is one of those services: its name on the server, and what the
// caller calls it.
type stillUsed struct {
	Service string `json:"service"`
	Name    string `json:"name"`
}

// stillUses is what the call that took person out answers.
func (w *web) stillUses(ctx context.Context, me caller, person store.Person) slackapi.Result {
	answer := slackapi.Result{}
	if w.checks.StillUsed == nil || me.app != "" || me.acting != "" || me.bot != "" || me.itself || person.Invited || person.AccountID == "" {
		return answer
	}
	still, err := w.checks.StillUsed(ctx, me.account, person.AccountID)
	if err != nil {
		// They are out of the workspace already, which is what was asked.
		guard.Failed("services still used", err)
		return answer
	}
	if len(still.Services) == 0 {
		return answer
	}
	used, names := []stillUsed{}, []string{}
	for _, one := range still.Services {
		used, names = append(used, stillUsed{Service: one.Name, Name: one.Called}), append(names, one.Called)
	}
	answer["still_uses"], answer["server_administrator"] = used, still.Administers
	if still.Account != "" {
		answer["server_account"] = still.Account
	}
	if me.account.Key() {
		answer["response_metadata"] = map[string]any{"messages": []string{w.stillUsesSaid(still, strings.Join(names, ", "))}}
	}
	return answer
}

// stillUsesSaid is that in words, for a person's agent.
func (w *web) stillUsesSaid(still account.StillUsed, names string) string {
	said := "They are out of this workspace alone, and still open these of the server's other services: " + names + ". "
	switch {
	case still.Account != "":
		return said + "Left to do: your person, who administers the server, closes those too by deactivating the account there: " + w.origin() + still.Account
	case still.Administers:
		return said + "It is the server owner's account, which nobody deactivates."
	}
	return said + "Left to do: an administrator of the server, which your person isn't, closes those too by deactivating the account there."
}
