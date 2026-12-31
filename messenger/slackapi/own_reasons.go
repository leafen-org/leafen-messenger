package slackapi

import "errors"

// Reasons this server alone has: for sharing nothing with another
// organization's, that it has no address it is reached at from outside, or
// that one either is at is read on the way; that a workspace among a channel's
// shares nothing, or that whoever calls doesn't look after one; that a
// channel's keeper archived it, or lets nobody more into it; for an installed
// app's words, that they show a picture from where it may not go; for having
// nobody back in a workspace, that their account is off on the server; for a
// file, that a workspace it is in keeps it from being downloaded. The Web
// API has no names for them, and a program written to it tells its reader why
// by the names its reference lists, so such a refusal goes by one of those,
// its own name in detail — which the screens say it by
// (messenger-web/src/hostRefusal.ts).
var ownReasons = map[string]bool{"outside_access_off": true, "plain_address": true, "peer_plain_address": true, "picture_outside": true,
	"closed_in_a_workspace": true, "every_workspace_admin_only": true, "archived_by_its_keeper": true,
	"nobody_more_by_its_keeper": true, "account_off_on_server": true, "file_downloads_off": true}

// notConnecting are the methods whose reference has a name of its own for a
// workspace that connects with no other organization.
var notConnecting = map[string]bool{"conversations.inviteShared": true, "conversations.acceptSharedInvite": true}

// byKnownName is a method's refusal under a name the Web API has, its own in
// detail where it has none.
func byKnownName(method string, err error) error {
	var refusal *Error
	if !errors.As(err, &refusal) || !ownReasons[refusal.Code] {
		return err
	}
	known := *refusal
	known.Code, known.Detail = "restricted_action", refusal.Code
	if notConnecting[method] {
		known.Code = "not_allowed_for_grid_workspace"
	}
	return &known
}
