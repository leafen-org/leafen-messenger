package messenger

// The server's sign-ins of a workspace's people, as the Web API's
// team.accessLogs and admin.users.session.* read and end them. They are the
// server's own records, read and ended only by account.Checks as the one
// calling, whose rule stands in one place (an installed app reads none, a key
// reads no address, only the person or the server's administrator ends them).
// Whom the messenger shows them to is its own rule: a workspace's
// administrators and owners. How long a sign-in lasts is set on the server's
// own page, never here.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

func (w *web) registerSignIns(api *slackapi.API) {
	api.Handle(teamAccessLogsMethod, reading(w.accessLogs))
	api.Handle(adminUsersSessionListMethod, reading(w.sessionsList))
	api.Handle(adminUsersSessionGetSettingsMethod, reading(w.sessionsSettings))
	api.Handle(adminUsersSessionResetMethod, changing(w.sessionsReset))
	api.Handle(adminUsersSessionResetBulkMethod, changing(w.sessionsReset))
	api.Handle(adminUsersSessionInvalidateMethod, changing(w.sessionsInvalidate))
	api.Handle(adminUsersUnsupportedVersionsExportMethod, changing(w.unsupportedExport))
	api.Handle(adminUsersSessionSetSettingsMethod, changing(w.sessionsSetElsewhere))
	api.Handle(adminUsersSessionClearSettingsMethod, changing(w.sessionsSetElsewhere))
	// Who logs in by email and password beside a company's single sign-on
	// is the server's own rule.
	api.Handle(adminAuthPolicyGetEntitiesMethod, reading(w.sessionsSetElsewhere))
	api.Handle(adminAuthPolicyAssignEntitiesMethod, changing(w.sessionsSetElsewhere))
	api.Handle(adminAuthPolicyRemoveEntitiesMethod, changing(w.sessionsSetElsewhere))
	w.registerAnomalyAllow(api)
}

// errSignInsElsewhere is a call the server's sign-in rules answer, not the
// messenger: by the word the Web API's methods give where they are not offered
// (feature_not_enabled), with where they are set.
var errSignInsElsewhere = &slackapi.Error{Code: "feature_not_enabled",
	Messages: []string{"How people log in, and how long a login lasts, is set on the server's page of login rules (/server/sign-up-and-login)."}}

// signInsRefusal is how the server's refusal reads as the Web API's.
func signInsRefusal(err error) error {
	switch {
	case errors.Is(err, account.ErrSignInsNotAllowed):
		return &slackapi.Error{Code: "not_allowed",
			Messages: []string{"Only the person, or the server's administrator, reads or ends these logins."}}
	case errors.Is(err, account.ErrNoSession):
		return slackapi.Refuse("session_not_found")
	case errors.Is(err, account.ErrSessionKind):
		return slackapi.Refuse("invalid_arguments")
	}
	return err
}

// signInsReady refuses where the server gave the messenger no reading of
// its sign-ins.
func (w *web) signInsReady() error {
	if w.checks.SignIns == nil || w.checks.Sessions == nil || w.checks.EndSessions == nil || w.checks.SessionLimits == nil {
		return slackapi.Refuse("not_supported")
	}
	return nil
}

// workspaceAccounts are the workspace's people by their accounts, and the
// accounts in their order.
func workspaceAccounts(ctx context.Context, me caller) (map[string]store.Member, []string, error) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, nil, err
	}
	byAccount, accounts := map[string]store.Member{}, []string{}
	for _, member := range members {
		if member.AccountID == "" {
			continue
		}
		if _, seen := byAccount[member.AccountID]; !seen {
			accounts = append(accounts, member.AccountID)
		}
		byAccount[member.AccountID] = member
	}
	return byAccount, accounts, nil
}

// accessLogs is Slack's team.accessLogs: the workspace's people's sign-ins,
// one line for each device — a program at an address —, the latest first,
// count (or limit) at a time up to 1000, before (inclusive, seconds) or a
// cursor the previous page gave. Leafen's own: with a time_zone, one line for
// each device on each day of that zone it signed in on, and on the day it was
// last used.
func (w *web) accessLogs(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.signInsReady(); err != nil {
		return nil, err
	}
	limit := 100
	for _, name := range []string{"count", "limit"} {
		if words := arg(call, name); words != "" {
			if limit, err = strconv.Atoi(words); err != nil || limit < 1 {
				return nil, slackapi.Refuse("invalid_limit")
			}
		}
	}
	limit = min(limit, account.MostSignIns)
	var before time.Time
	if words := arg(call, "before"); words != "" {
		seconds, err := strconv.ParseInt(words, 10, 64)
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		before = time.Unix(seconds+1, 0)
	}
	if words := arg(call, "cursor"); words != "" {
		nanos, err := strconv.ParseInt(words, 10, 64)
		if err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		before = time.Unix(0, nanos)
	}
	people, accounts, err := workspaceAccounts(ctx, me)
	if err != nil {
		return nil, err
	}
	var signIns []account.SignIn
	if name := arg(call, "time_zone"); name == "" {
		signIns, err = w.checks.SignIns(ctx, me.account, accounts, before, limit+1)
	} else if zone, unknown := time.LoadLocation(name); unknown != nil || w.checks.SignInDays == nil {
		return nil, slackapi.Refuse("invalid_arguments")
	} else {
		signIns, err = w.checks.SignInDays(ctx, me.account, accounts, zone, before, limit+1)
	}
	if err != nil {
		return nil, signInsRefusal(err)
	}
	next := ""
	if len(signIns) > limit {
		signIns = signIns[:limit]
		next = strconv.FormatInt(signIns[limit-1].Latest().UnixNano(), 10)
	}
	logins := make([]accessLogWire, 0, len(signIns))
	for _, one := range signIns {
		person, used := people[one.UserID], int64(0)
		if !one.Used.IsZero() {
			used = one.Used.Unix()
		}
		if one.Count == 0 {
			one.First, one.Last = one.Used, one.Used
		}
		logins = append(logins, accessLogWire{
			UserID: person.ID, Username: handleOf(person.Person), RealName: person.Name(),
			DateFirst: one.First.Unix(), DateLast: one.Last.Unix(), DateUsed: used, Count: one.Count,
			IP: one.IP, UserAgent: one.UserAgent, Country: one.Country,
			// Leafen's own: what it was made with, and the device as its
			// screens name it.
			Client: string(one.Client), Device: one.Device,
		})
	}
	return slackapi.Answer(accessLogsAnswer{Logins: logins, Paging: accessLogsPagingWire{Count: limit, Page: 1},
		ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// sessionName names a person's session to the screens and to
// admin.users.session.invalidate: the person's ID with the server's name of
// it, where the Web API names a session alone.
func sessionName(user, id string) string { return user + "." + id }

// sessionsList is Slack's admin.users.session.list: the sessions open now
// of a person (user_id), or of the whole workspace, a page at a time.
func (w *web) sessionsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.signInsReady(); err != nil {
		return nil, err
	}
	people, accounts, err := workspaceAccounts(ctx, me)
	if err != nil {
		return nil, err
	}
	if id := arg(call, "user_id"); id != "" {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || people[person.AccountID].ID != person.ID {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		accounts = []string{person.AccountID}
	}
	limit := 100
	if words := arg(call, "limit"); words != "" {
		if limit, err = strconv.Atoi(words); err != nil || limit < 1 {
			return nil, slackapi.Refuse("invalid_limit")
		}
	}
	limit = min(limit, 1000)
	// The cursor is the next person's place among them.
	from := 0
	if words := arg(call, "cursor"); words != "" {
		if from, err = strconv.Atoi(words); err != nil || from < 0 || from > len(accounts) {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	listed, next := []adminSessionWire{}, ""
	for at := from; at < len(accounts); at++ {
		if len(listed) >= limit {
			next = strconv.Itoa(at)
			break
		}
		sessions, err := w.checks.Sessions(ctx, me.account, accounts[at])
		if err != nil {
			return nil, signInsRefusal(err)
		}
		person := people[accounts[at]]
		for _, one := range sessions {
			listed = append(listed, adminSessionWire{
				UserID: person.ID, TeamID: me.workspace.ID, SessionID: sessionName(person.ID, one.ID),
				Created: adminSessionSeenWire{DeviceHardware: one.Device, IP: one.IP, Date: one.Created.Unix()},
				Recent:  adminSessionSeenWire{DeviceHardware: one.Device, IP: one.IP, Date: one.LastUsed.Unix()},
				Client:  string(one.Client), Device: one.Device, UserAgent: one.UserAgent, Country: one.Country,
			})
		}
	}
	return slackapi.Answer(adminSessionsAnswer{ActiveSessions: listed, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// sessionsSettings is Slack's admin.users.session.getSettings: how long the
// people's sign-ins last, as the server's rules have them.
func (w *web) sessionsSettings(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.signInsReady(); err != nil {
		return nil, err
	}
	settings := []adminSessionSettingsWire{}
	for _, id := range listed(call, "user_ids") {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || person.AccountID == "" {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		limits, err := w.checks.SessionLimits(ctx, person.AccountID)
		if err != nil {
			return nil, err
		}
		duration := limits.Most
		if duration == 0 {
			duration = limits.Browser
		}
		settings = append(settings, adminSessionSettingsWire{UserID: person.ID,
			Duration: int64(duration.Seconds()), BrowserDuration: int64(limits.Browser.Seconds()),
			DeviceDuration: int64(limits.Device.Seconds()), MostDuration: int64(limits.Most.Seconds())})
	}
	return slackapi.Answer(adminSessionSettingsAnswer{SessionSettings: settings, NoSettingsApplied: []string{}}), nil
}

// signedOutBy are whose sessions a call ends: the one or the several its method
// takes, whatever else it names.
func signedOutBy(call *slackapi.Call) []string {
	switch call.Method {
	case adminUsersSessionInvalidateMethod:
		user, _, _ := strings.Cut(arg(call, "session_id"), ".")
		return []string{user}
	case adminUsersSessionResetMethod:
		return []string{arg(call, "user_id")}
	}
	return listed(call, "user_ids")
}

// sessionsReset is Slack's admin.users.session.reset and resetBulk: ends a
// person's sessions (user_id), or several people's (user_ids), all of them,
// or only their phones' (mobile_only) or the rest (web_only).
func (w *web) sessionsReset(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.signInsReady(); err != nil {
		return nil, err
	}
	kind := account.SessionsAll
	mobile, web := arg(call, "mobile_only") == "true", arg(call, "web_only") == "true"
	switch {
	case mobile && web:
		return nil, slackapi.Refuse("invalid_arguments")
	case mobile:
		kind = account.SessionsMobile
	case web:
		kind = account.SessionsWeb
	}
	ids := signedOutBy(call)
	if len(ids) == 0 || ids[0] == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// Every one is found before any is ended.
	people := []store.Person{}
	for _, id := range ids {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || person.AccountID == "" {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		people = append(people, person)
	}
	for _, person := range people {
		if err := w.checks.EndSessions(ctx, me.account, person.AccountID, nil, kind); err != nil {
			return nil, signInsRefusal(err)
		}
		if err := w.auditSessions(ctx, me, "user_session_reset_by_admin", person, map[string]any{"sessions": string(kind)}); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, nil
}

// sessionsInvalidate is Slack's admin.users.session.invalidate: ends one
// session, as admin.users.session.list named it.
func (w *web) sessionsInvalidate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.signInsReady(); err != nil {
		return nil, err
	}
	user, id, ok := strings.Cut(arg(call, "session_id"), ".")
	if !ok || id == "" {
		return nil, slackapi.Refuse("session_not_found")
	}
	person, err := me.data.PersonByID(ctx, me.workspace, user)
	if err != nil || person.AccountID == "" {
		return nil, errors.Join(found(err, "session_not_found"), slackapi.Refuse("session_not_found"))
	}
	if err := w.checks.EndSessions(ctx, me.account, person.AccountID, []string{id}, ""); err != nil {
		return nil, signInsRefusal(err)
	}
	return slackapi.Result{}, w.auditSessions(ctx, me, "user_session_invalidated", person, nil)
}

// sessionsSetElsewhere is admin.users.session.setSettings and
// clearSettings, which the server's own page answers.
func (w *web) sessionsSetElsewhere(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.adminIn(ctx, call); err != nil {
		return nil, err
	}
	return nil, errSignInsElsewhere
}
