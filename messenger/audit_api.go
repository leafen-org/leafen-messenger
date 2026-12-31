package messenger

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What was done here, for the tools that watch over it: the Audit
// Logs API at /messenger/audit/v1/ — logs, to an owner's token granted
// auditlogs:read, as far as they own (auditReach); schemas and actions, to
// anyone.

// mostAudited is the most records one answer holds.
const mostAudited = 9999

// auditActions are those recorded, by what they are done to.
var auditActions = map[string]string{
	// The settings (pref.…) by name, and what a change of any left before each
	// was recorded by its own.
	"workspace": prefActions() + " pref.rules pref.settings pref.description pref.discoverability pref.enterprise_default_channels pref.export_schedule " +
		"pref.account_permission pref.frontline_access pref." + downloadsPref + " domain_changed workspace_created workspace_renamed workspace_icon_changed workspace_customized " +
		"workspace_deleted profile_fields_changed auto_reply_added auto_reply_updated auto_reply_removed channel_prefix_added channel_prefix_removed " +
		"anomaly_allowlist_changed manual_export_started import_started import_canceled import_removed discovery_export_created external_organization_disconnected " +
		"slack_connected slack_disconnected slack_channel_connected slack_channel_disconnected emoji_added emoji_aliased emoji_removed emoji_renamed",
	"user": "user_login user_login_failed user_logout user_session_invalidated user_session_reset_by_admin user_created user_email_updated user_profile_updated " +
		"owner_transferred role_change_to_owner role_change_to_admin role_change_to_user role_change_to_guest role_assigned role_removed " +
		"guest_expiration_set guest_expired user_deactivated user_reactivated user_frontline_changed user_access_paused user_access_resumed " +
		"user_added_to_team user_joined_team user_left_team user_removed_from_team",
	"channel": "channel_created channel_rename channel_archive channel_unarchive channel_deleted public_channel_converted_to_private " +
		"private_channel_converted_to_public mpim_converted_to_private channel_retention_changed channel_posting_pref_changed channel_moved " +
		"channel_access_group_added channel_access_group_removed channel_tab_added channel_tab_removed user_channel_join user_channel_leave guest_channel_join guest_channel_leave " +
		"external_shared_channel_invite_created external_shared_channel_invite_accepted external_shared_channel_invite_approved " +
		"external_shared_channel_invite_declined external_shared_channel_invite_revoked external_shared_channel_disconnected external_shared_channel_permission_changed",
	"app": "app_installed app_uninstalled app_approved app_restricted app_resolution_cleared app_request_canceled app_deployed app_manager_connected " +
		"app_added_to_workspaces app_removed_from_workspaces app_manifest_created app_manifest_updated app_collaborator_added app_collaborator_removed app_taken_over app_deleted " +
		"app_secret_renewed app_level_token_created app_level_token_revoked app_tokens_revoked app_manager_disconnected app_permissions_changed app_config_changed " +
		"function_admin_permission_set function_distribution_permission_set function_distribution_permission_added function_distribution_permission_removed " +
		"org_app_future_workspace_install_enabled org_app_future_workspace_install_disabled app_admin_access_granted app_admin_access_ended app_variable_added app_variable_removed app_external_auth_secret_set " +
		"app_incoming_webhook_added app_incoming_webhook_removed",
	"workflow": "workflow_created workflow_v2_published workflow_unpublished workflow_deleted workflow_webhook_added workflow_responses_csv_download " +
		"workflow_collaborator_added workflow_collaborator_removed " +
		"workflow_trigger_permission_set workflow_trigger_permission_added workflow_trigger_permission_removed",
	"invite":     "invite_sent invite_revoked invite_link_created invite_link_revoked invite_request_approved invite_request_denied",
	"message":    "dlp_violation_dismiss dlp_violation_restore dlp_violation_delete",
	"dlp_rule":   "dlp_rule_created dlp_rule_edited dlp_rule_deleted",
	"barrier":    "barrier_created barrier_updated barrier_deleted",
	"legal_hold": "legal_hold_policy_created legal_hold_policy_updated legal_hold_policy_released",
	"file":       "file_uploaded file_downloaded file_shared file_deleted file_restored file_public_link_created file_public_link_revoked",
	"canvas":     pageActions("canvas"),
	"list":       pageActions("list"),
	"usergroup": "usergroup_created usergroup_updated user_added_to_usergroup user_removed_from_usergroup usergroup_channels_changed " +
		"usergroup_workspace_connected usergroup_workspace_disconnected " +
		"usergroup_workspace_required usergroup_workspace_optional usergroup_mention_on usergroup_mention_off",
}

// pageActions are those of a canvas and of a list, which go through the same.
func pageActions(kind string) string {
	names := []string{}
	for _, what := range []string{"created", "deleted", "restored", "shared", "unshared", "downloaded", "access_added", "access_upgraded", "access_downgraded", "access_revoked",
		"linksharing_enabled", "linksharing_disabled", "ownership_transferred", "converted_to_template", "template_reverted"} {
		names = append(names, kind+"_"+what)
	}
	return strings.Join(names, " ")
}

func (w *web) serveAudit(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, value any) {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.Header().Set("Cache-Control", "no-store")
		response.WriteHeader(status)
		_ = json.NewEncoder(response).Encode(value)
	}
	refuse := func(status int, code string) { answer(status, map[string]any{"ok": false, "error": code}) }
	switch request.PathValue("what") {
	case "schemas":
		schemas := []map[string]any{}
		for kind := range auditActions {
			schemas = append(schemas, map[string]any{"type": kind, kind: map[string]any{"id": "string", "name": "string"}})
		}
		answer(http.StatusOK, map[string]any{"schemas": schemas})
	case "actions":
		actions := map[string][]string{}
		for kind, names := range auditActions {
			actions[kind] = strings.Fields(names)
		}
		answer(http.StatusOK, map[string]any{"actions": actions})
	case "logs":
		me, code := w.auditor(request)
		if code != "" {
			status := http.StatusUnauthorized
			switch code {
			case "missing_scope", "user_not_authorized":
				status = http.StatusForbidden
			case "internal_error":
				status = http.StatusInternalServerError
			}
			refuse(status, code)
			return
		}
		found, err := w.auditedFor(request, me)
		refusal := &slackapi.Error{}
		switch {
		case errors.As(err, &refusal):
			refuse(http.StatusBadRequest, refusal.Code)
		case err != nil:
			guard.Failed("audit logs", err)
			refuse(http.StatusInternalServerError, "internal_error")
		default:
			// The advisor says whether anything watches over this log.
			if err := w.noteAuditAPIRead(request.Context(), me); err != nil {
				guard.Failed("audit logs", err)
			}
			answer(http.StatusOK, found)
		}
	default:
		refuse(http.StatusNotFound, "unknown_method")
	}
}

// auditor is the owner a request's token acts for, or why there is none.
func (w *web) auditor(request *http.Request) (caller, string) {
	token, bearer := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !bearer {
		return caller{}, "not_authed"
	}
	ctx := request.Context()
	given, err := w.tokenCaller(ctx, strings.TrimSpace(token))
	if err == nil && given.As == nil && given.Placed != nil {
		// One that administers alone is told why it reads nothing here.
		_, err = given.Placed("", nil)
	}
	refusal := &slackapi.Error{}
	if errors.As(err, &refusal) {
		return caller{}, refusal.Code
	} else if err != nil {
		guard.Failed("audit logs", err)
		return caller{}, "internal_error"
	}
	me, person := given.As.(caller)
	if !person || given.Bot || !given.Scopes["auditlogs:read"] {
		return caller{}, "missing_scope"
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		guard.Failed("audit logs", err)
		return caller{}, "internal_error"
	}
	if above(self.Role) < 2 {
		return caller{}, "user_not_authorized"
	}
	return me, ""
}

// auditReach is whose records one who may read their workspace's reads: "", the
// whole organization's, where they are in it what lets them (isOwner, isAdmin) or
// it never had another workspace, and else their workspace's.
func auditReach(ctx context.Context, me caller, may func(role string) bool) (string, error) {
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil || may(role) {
		return "", err
	}
	all, err := me.data.WorkspacesEver(ctx, me.workspace.Org)
	if err != nil || len(all) == 1 {
		return "", err
	}
	return me.workspace.ID, nil
}

// auditedLike are the records of the caller's organization that fit (store
// AuditedLike), for every way they are read. One that names someone by their ID
// alone, as those of people new to the organization once did, says who they are.
func auditedLike(ctx context.Context, me caller, ask store.AuditAsk) ([]store.Audited, int64, error) {
	list, next, err := me.data.AuditedLike(ctx, me.workspace.Org, ask)
	if err != nil {
		return nil, 0, err
	}
	type named struct {
		Type string `json:"type"`
		User struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"user"`
	}
	nameless, ids := map[*string]string{}, []string{}
	for at := range list {
		for _, said := range []*string{&list[at].Actor, &list[at].Entity} {
			var one named
			if json.Unmarshal([]byte(*said), &one) == nil && one.Type == "user" && one.User.ID != "" && one.User.Name == "" {
				nameless[said] = one.User.ID
				ids = append(ids, one.User.ID)
			}
		}
	}
	if len(nameless) == 0 {
		return list, next, nil
	}
	people, err := me.data.AuditedPeople(ctx, me.workspace.Org, ids)
	if err != nil {
		return nil, 0, err
	}
	for said, id := range nameless {
		who, known := people[id]
		if !known || who.Name == "" {
			continue
		}
		words, err := json.Marshal(auditedUser(who))
		if err != nil {
			return nil, 0, err
		}
		*said = string(words)
	}
	return list, next, nil
}

// auditedFor are the records a request asks for, as the Audit Logs API writes
// them.
func (w *web) auditedFor(request *http.Request, me caller) (map[string]any, error) {
	query := request.URL.Query()
	ask := store.AuditAsk{Actor: query.Get("actor"), Entity: query.Get("entity"), Limit: mostAudited}
	for name, kept := range map[string]*int64{"oldest": &ask.Oldest, "latest": &ask.Latest} {
		if text := query.Get(name); text != "" {
			seconds, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*kept = seconds
		}
	}
	if text := query.Get("limit"); text != "" {
		limit, err := strconv.Atoi(text)
		if err != nil || limit < 1 || limit > mostAudited {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		ask.Limit = limit
	}
	if names := query.Get("action"); names != "" {
		if ask.Actions = strings.Split(names, ","); len(ask.Actions) > 30 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if cursor := query.Get("cursor"); cursor != "" {
		raw, err := base64.StdEncoding.DecodeString(cursor)
		if err == nil {
			ask.Before, err = strconv.ParseInt(string(raw), 10, 64)
		}
		if err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	ctx := request.Context()
	var err error
	if ask.Place, err = auditReach(ctx, me, isOwner); err != nil {
		return nil, err
	}
	list, next, err := auditedLike(ctx, me, ask)
	if err != nil {
		return nil, err
	}
	// Where each was done: in a workspace, one deleted since too, or in the
	// organization.
	all, err := me.data.WorkspacesEver(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	places := map[string]map[string]any{"": {"type": "enterprise", "id": me.workspace.Org, "name": w.orgNamed(ctx, me), "domain": ""}}
	for _, one := range all {
		places[one.ID] = map[string]any{"type": "workspace", "id": one.ID, "name": one.Name, "domain": one.Domain}
	}
	entries := []map[string]any{}
	for _, one := range list {
		place := map[string]any{"location": places[one.Place]}
		// Told of what was done through an app alone.
		if one.App != "" {
			place["app"] = json.RawMessage(one.App)
		}
		entries = append(entries, map[string]any{"id": one.ID, "date_create": one.At, "action": one.Action, "actor": json.RawMessage(one.Actor),
			"entity": json.RawMessage(one.Entity), "context": place, "details": json.RawMessage(one.Details)})
	}
	cursor := ""
	if next != 0 {
		cursor = base64.StdEncoding.EncodeToString([]byte(strconv.FormatInt(next, 10)))
	}
	return map[string]any{"entries": entries, "response_metadata": map[string]any{"next_cursor": cursor}}, nil
}
