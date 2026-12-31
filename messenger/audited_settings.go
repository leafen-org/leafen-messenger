package messenger

import (
	"encoding/json"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of a workspace's settings: one for each that changed,
// named for it (pref.…), with what it was and what it is from then on. A saving
// that changes nothing leaves none.

// prefNames are the Audit Logs API's names of the settings kept here under
// others; one it has no name for goes by its own.
var prefNames = map[string]string{
	"groups": "who_can_create_delete_user_groups", "edits": "msg_edit_window_mins", "second_factor": "two_factor_auth_changed",
	"keep_files": "file_retention_changed", "canvas_retention_days": "canvas_retention_changed", "retention_override": "retention_override_changed",
	"custom_username_policy": "username_policy", "canvas_history_enabled": "allow_canvas_version_history_changed",
	"invite_requests_channel": "invite_requests_approval_channel",
}

// prefFlips are those whose name there says the other way round, and prefAdmins
// those that say there whether administrators alone may.
var (
	prefFlips = map[string]string{"public_file_sharing": "disallow_public_file_urls", "slackbot_responses_enabled": "slackbot_responses_disabled",
		"member_analytics": "member_analytics_disabled"}
	prefAdmins = map[string]string{"invites": "invites_only_admins", "emoji": "emoji_only_admins", "apps": "app_whitelist_enabled",
		"auto_replies": "slackbot_responses_only_admins"}
	prefKinds = map[string]string{"public": "public_channel_retention_changed", "private": "private_channel_retention_changed", "dms": "dm_retention_changed"}
)

// prefsOf are a workspace's rules and settings as records name them.
func prefsOf(set rules, shown settings) map[string]any {
	prefs := map[string]any{}
	for _, some := range []any{set, shown} {
		kept := map[string]any{}
		raw, err := json.Marshal(some)
		if err == nil {
			err = json.Unmarshal(raw, &kept)
		}
		if err != nil {
			continue // Neither holds anything that isn't written so.
		}
		for name, value := range kept {
			if other, flips := prefFlips[name]; flips {
				on, _ := value.(bool)
				prefs[other] = !on
			} else if other, admins := prefAdmins[name]; admins {
				prefs[other] = value == "admins"
			} else if other, named := prefNames[name]; named {
				prefs[other] = value
			} else {
				prefs[name] = value
			}
		}
	}
	// Who may delete their own message, said as whether they may.
	delete(prefs, "deletes")
	prefs["allow_message_deletion"] = set.Deletes != "admins"
	// The channels a new workspace was made with are no one's setting.
	delete(prefs, "starter_channels")
	// How long each kind of conversation keeps its messages, by whichever of the
	// two says so.
	delete(prefs, "keep_messages")
	delete(prefs, "retention")
	for kind, name := range prefKinds {
		keeps, own := shown.Retention[kind]
		if !own {
			keeps = keepingWire{Days: set.KeepMessages}
		}
		prefs[name] = map[string]any{"days": keeps.Days, "edits": keeps.Edits}
	}
	// A link's previews are blocked by its address, which may hold a secret: its
	// website alone is said.
	blocked := []string{}
	for _, one := range shown.BlockedPreviews {
		if address, err := url.Parse(one); err == nil && address.Host != "" {
			one = address.Host
		}
		blocked = append(blocked, one)
	}
	prefs["blocked_previews"] = blocked
	return prefs
}

// prefActions are the records settings leave, every one there is.
func prefActions() string {
	names := []string{}
	for name := range prefsOf(firstRules(), firstSettings()) {
		names = append(names, "pref."+name)
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

// auditPrefs records what a change made of a workspace's settings.
func auditPrefs(writer *store.Writer, me caller, was, now map[string]any, at time.Time) error {
	for _, name := range slices.Sorted(maps.Keys(now)) {
		if reflect.DeepEqual(was[name], now[name]) {
			continue
		}
		if err := auditPref(writer, me, name, was[name], now[name], at); err != nil {
			return err
		}
	}
	return nil
}

// prefNamed are the settings that hold channels, people, user groups or apps by
// their IDs: a record names each beside its ID.
var prefNamed = []string{"enterprise_default_channels", "start_channel", "invite_requests_approval_channel", "slack_connect_requests_channel", "workflow_publishers", "slack_connect_dms_chosen",
	"app_managers_chosen", "app_requests_channel", "top_agents_pinned"}

// auditPref records one setting, with what it was and what it is.
func auditPref(writer *store.Writer, me caller, name string, was, now any, at time.Time) error {
	if slices.Contains(prefNamed, name) {
		var err error
		if was, err = prefIDs(writer, me, was); err == nil {
			now, err = prefIDs(writer, me, now)
		}
		if err != nil {
			return err
		}
	}
	return auditAt(writer, me, "pref."+name, placeEntity(me.workspace), map[string]any{"previous_value": was, "new_value": now}, at)
}

func prefIDs(writer *store.Writer, me caller, value any) ([]map[string]any, error) {
	ids, named := []string{}, []map[string]any{}
	switch value := value.(type) {
	case string:
		ids = strings.Fields(value)
	case []string:
		ids = value
	case []any:
		for _, one := range value {
			if id, is := one.(string); is {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		name, err := writer.NameOf(me.workspace.Org, id)
		if err != nil {
			return nil, err
		}
		named = append(named, map[string]any{"id": id, "name": name})
	}
	return named, nil
}
