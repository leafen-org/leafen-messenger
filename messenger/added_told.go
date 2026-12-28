package messenger

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Someone put in a workspace with nothing to accept (accounts_put_in.go, or
// by an administrator, admin_places.go) sees it on the messenger's screens
// alone, which they may never have opened. So the server tells them where it
// tells them everything (account.Checks.TellAdded), and the messenger itself
// on the phones that have its own app. One who comes in by themselves — by an
// invitation, a link, the workspaces to join — isn't told.

// addedNotice names such a notice's item for the person's phones:
// "p:<user>:<workspace>:<who put them there>:<when>".
const addedNotice = "p"

// addedWords are the push's words in the languages the server writes: by
// someone, and by no one, as a company group's connection does.
var addedWords = map[string][2]string{
	delivery.English: {"%s added you to this workspace", "You were added to this workspace"},
	delivery.Korean:  {"%s님이 회원님을 이 워크스페이스에 추가했습니다", "회원님이 이 워크스페이스에 추가되었습니다"},
}

// tellAdded tells the people the caller just put in a workspace that they are
// in it. They are in it all the same where that fails.
func (w *web) tellAdded(ctx context.Context, me caller, place store.Workspace, came []store.Person) {
	if w.checks.TellAdded == nil || len(came) == 0 {
		return
	}
	accounts, by, now := []string{}, "", time.Now()
	if me.user.PK != 0 {
		by = me.account.UserID
	}
	for _, person := range came {
		if person.AccountID != "" && person.PK != me.user.PK {
			accounts = append(accounts, person.AccountID)
		}
	}
	_ = w.checks.TellAdded(ctx, accounts, account.AddedNotice{Service: Name, Key: place.ID + ":" + strconv.FormatInt(now.UnixNano(), 10), Actor: by,
		Name: place.Name, Target: Prefix + "client/" + url.PathEscape(place.ID)})
	w.service.mu.RLock()
	server, push := w.service.notices.server, w.service.notices.push
	w.service.mu.RUnlock()
	if server == nil || push == nil {
		return
	}
	items := []delivery.Queued{}
	for _, person := range came {
		if person.AccountID == "" || person.PK == me.user.PK {
			continue
		}
		if has, err := server.HasPhone(ctx, person.AccountID, Name); err != nil || !has {
			continue
		}
		items = append(items, delivery.Queued{ID: fmt.Sprintf("%s:%d:%s:%d:%d", addedNotice, person.PK, place.ID, me.user.PK, now.UnixNano()),
			Place: Name, UserID: person.AccountID, Due: now.UnixMilli()})
	}
	if len(items) > 0 {
		_ = push.Queue(ctx, nil, now.UnixMilli(), items...)
	}
}

// addedPush is such a notice's push as it falls due: to the person's phones,
// while they are in the workspace.
func (service *Service) addedPush(ctx context.Context, item delivery.Queued) (delivery.Push, bool, error) {
	data, parts := service.Data(), strings.Split(item.ID, ":")
	if data == nil || len(parts) != 5 {
		return delivery.Push{}, false, nil
	}
	user, err1 := strconv.ParseInt(parts[1], 10, 64)
	by, err2 := strconv.ParseInt(parts[3], 10, 64)
	if err1 != nil || err2 != nil {
		return delivery.Push{}, false, nil
	}
	places, err := data.MemberOf(ctx, user)
	if err != nil {
		return delivery.Push{}, false, err
	}
	for _, place := range places {
		if place.ID != parts[2] {
			continue
		}
		prefs, err := data.Prefs(ctx, user)
		if err != nil || prefs["notify_mobile"] == "false" {
			return delivery.Push{}, false, err
		}
		people, err := data.PeopleByPK(ctx, place, []int64{by})
		if err != nil {
			return delivery.Push{}, false, err
		}
		words := addedWords[service.writtenTo(ctx, item.UserID)]
		body := words[1]
		if name := people[by].Name(); by != 0 && name != "" {
			body = fmt.Sprintf(words[0], name)
		}
		return delivery.Push{Title: place.Name, Body: body, URL: Prefix + "client/" + url.PathEscape(place.ID), Tag: "messenger-added-" + place.ID,
			Only: delivery.Phones, Silent: prefs["mute_messages"] == "true"}, true, nil
	}
	return delivery.Push{}, false, nil
}

// writtenTo is the language the server writes to a person in, of the two it
// writes.
func (service *Service) writtenTo(ctx context.Context, account string) string {
	service.mu.RLock()
	said := service.language
	service.mu.RUnlock()
	if said != nil {
		if tag, err := said(ctx, account); err == nil && delivery.WrittenLanguage(tag) == delivery.Korean {
			return delivery.Korean
		}
	}
	return delivery.English
}
