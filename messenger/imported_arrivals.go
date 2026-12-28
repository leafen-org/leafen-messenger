package messenger

import (
	"context"
	"fmt"
	"slices"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Someone who comes may have written here before, on the server or in the
// messenger their workspace was brought over from. What they wrote is theirs
// once an owner says who they are (importsClaim) — never by itself, as their
// name and their address are only what they say —, so whoever brought it over
// hears that they may have come, by the messenger's bot, with the page where
// they are matched.

// maybeBrought marks the bot's line that says so, with the workspace after it:
// one of a workspace's that waits to be read is enough, for its page lists
// everyone who may be someone.
const maybeBrought = "maybe_brought:"

// maybeBroughtWords are the line's: of one who came, and of several.
var maybeBroughtWords = map[string]map[string]string{
	delivery.Korean: {
		"one":     "%[1]s님이 %[2]s 워크스페이스에 들어왔습니다. 가져온 메시지를 쓴 사람 가운데 이름이나 이메일이 같은 사람이 있습니다. 같은 사람이면 짝지어 주세요.",
		"several": "%[1]s님 외 %[3]d명이 %[2]s 워크스페이스에 들어왔습니다. 가져온 메시지를 쓴 사람 가운데 이름이나 이메일이 같은 사람이 있습니다. 같은 사람이면 짝지어 주세요.",
		"open":    "확인하기",
	},
	delivery.English: {
		"one":     "%[1]s joined %[2]s. Someone with the same name or email wrote messages you imported. If they’re the same person, match them.",
		"several": "%[1]s and %[3]d more joined %[2]s. People with the same names or emails wrote messages you imported. If they’re the same people, match them.",
		"open":    "Take a look",
	},
}

// mayBeBrought tells a workspace's importers that people who came may be some
// of those an import named.
func (w *web) mayBeBrought(ctx context.Context, data *store.Store, workspace store.Workspace, came []store.User) {
	if err := w.tellMaybeBrought(context.WithoutCancel(ctx), data, workspace, came); err != nil {
		guard.Failed("telling who may be someone imported", err)
	}
}

func (w *web) tellMaybeBrought(ctx context.Context, data *store.Store, workspace store.Workspace, came []store.User) error {
	brought, err := data.UnclaimedPeople(ctx, workspace)
	if err != nil || len(brought) == 0 || len(came) == 0 {
		return err
	}
	pks := make([]int64, 0, len(came))
	for _, user := range came {
		pks = append(pks, user.PK)
	}
	people, err := data.PeopleByPK(ctx, workspace, pks)
	if err != nil {
		return err
	}
	alike, names := store.AlikeAmong(brought), []string{}
	for _, pk := range pks {
		if person, ok := people[pk]; ok && len(alike.To(person.Profile.Email, person.RealName, person.DisplayName)) > 0 {
			names = append(names, person.Name())
		}
	}
	if len(names) == 0 {
		return nil
	}
	owners, err := w.whoMatches(ctx, data, workspace)
	if err != nil {
		return err
	}
	told := maybeBrought + workspace.ID
	for _, owner := range owners {
		me := caller{data: data, user: store.User{PK: owner.PK, ID: owner.ID}, workspace: workspace}
		channel, err := w.directBetween(ctx, me, owner.PK)
		if err != nil {
			return err
		}
		if waits, err := data.ToldUnread(ctx, channel.PK, owner.PK, told); err != nil {
			return err
		} else if waits {
			continue
		}
		words := maybeBroughtWords[w.writtenFor(ctx, owner.AccountID)]
		line := fmt.Sprintf(words["one"], names[0], workspace.Name)
		if len(names) > 1 {
			line = fmt.Sprintf(words["several"], names[0], workspace.Name, len(names)-1)
		}
		w.tellOwnAs(ctx, me, told, line, w.origin()+adminAddress(workspace.ID, "import"), words["open"])
	}
	return nil
}

// whoMatches are the owners who hear of it: those who brought something into
// the workspace, or all of them where none of those owns it any more.
func (w *web) whoMatches(ctx context.Context, data *store.Store, workspace store.Workspace) ([]store.Member, error) {
	members, err := data.Members(ctx, workspace)
	if err != nil {
		return nil, err
	}
	owners := slices.DeleteFunc(members, func(one store.Member) bool { return !isOwner(one.Role) || one.Deactivated || one.AccountID == "" })
	importers, err := data.Importers(ctx, workspace)
	if err != nil {
		return nil, err
	}
	brought := func(one store.Member) bool { return slices.Contains(importers, one.PK) }
	if slices.ContainsFunc(owners, brought) {
		owners = slices.DeleteFunc(owners, func(one store.Member) bool { return !brought(one) })
	}
	return owners, nil
}
