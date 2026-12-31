package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// App configuration tokens: a person makes one for a workspace of theirs (the
// messenger's own apps.configTokens.create, which ends the one they made before
// there) and calls apps.manifest.* with it for twelve hours; its refresh token,
// given to tooling.tokens.rotate, answers a new pair and ends the old. The
// Slack CLI is given pairs of its own as it logs in (hosted_login.go), each its
// own set, which neither ends one made here nor is ended by it.

const configLife = 12 * 60 * 60

func (w *web) registerConfigTokens(api *slackapi.API) {
	api.Handle(appsConfigTokensCreateMethod, changing(w.configTokensCreate))
	api.Handle(toolingTokensRotateMethod, slackapi.Method{Effect: slackapi.Changing, Run: w.toolingRotate})
}

// configPair makes a person's configuration token and its refresh token, of
// a set, in place of that set's; team is what it says it is of.
func (w *web) configPair(ctx context.Context, data *store.Store, user int64, userID, workspace, team, set string) (configTokenPair, error) {
	token, refresh := newSecret("xoxe.xoxp-1-", 32), newSecret("xoxe-1-", 32)
	now := w.now()
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.RevokeConfigTokens(user, workspace, set, now); err != nil {
			return err
		}
		if err := writer.AddConfigToken(token, "config", user, workspace, set, now.Unix()+configLife, now); err != nil {
			return err
		}
		return writer.AddConfigToken(refresh, "refresh", user, workspace, set, 0, now)
	}); err != nil {
		return configTokenPair{}, err
	}
	return configTokenPair{Token: token, RefreshToken: refresh, TeamID: team, UserID: userID, Iat: now.Unix(), Exp: now.Unix() + configLife}, nil
}

// configPlace is the caller and the workspace their token is asked for: one
// of theirs named, or the one they are in.
func (w *web) configPlace(ctx context.Context, call *slackapi.Call) (caller, store.Workspace, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, me.workspace, err
	}
	if call.Token != nil {
		return me, me.workspace, slackapi.Refuse("not_allowed_token_type")
	}
	if team := arg(call, "team_id"); team != "" {
		place, in := me.in(team)
		if !in {
			return me, place, slackapi.Refuse("team_access_not_granted")
		}
		return me, place, nil
	}
	return me, me.workspace, nil
}

func (w *web) configTokensCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, place, err := w.configPlace(ctx, call)
	if err != nil {
		return nil, err
	}
	pair, err := w.configPair(ctx, me.data, me.user.PK, me.user.ID, place.ID, place.ID, "")
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(pair), nil
}

// toolingRotate trades a configuration token's refresh token for a new pair.
func (w *web) toolingRotate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	refresh := arg(call, "refresh_token")
	kept, err := data.TokenByValue(ctx, refresh)
	if err != nil || kept.Kind != "refresh" || kept.App != "" || kept.Revoked {
		return nil, slackapi.Refuse("invalid_refresh_token")
	}
	workspace := ""
	for _, scope := range kept.Scopes {
		if place, ok := strings.CutPrefix(scope, "workspace:"); ok {
			workspace = place
		}
	}
	if workspace == "" {
		return nil, slackapi.Refuse("invalid_refresh_token")
	}
	set, team := store.ConfigSet(kept.Scopes), workspace
	me, err := w.configLogin(ctx, data, workspace, set, kept.User)
	if err != nil {
		return nil, err
	}
	if me.orgLogin {
		team = me.workspace.Org
	}
	pair, err := w.configPair(ctx, data, me.user.PK, me.user.ID, workspace, team, set)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(pair), nil
}

// configCaller is the person a configuration token calls as.
func (w *web) configCaller(ctx context.Context, data *store.Store, kept store.Token) (*slackapi.Token, error) {
	for _, scope := range kept.Scopes {
		if place, ok := strings.CutPrefix(scope, "workspace:"); ok {
			me, err := w.configLogin(ctx, data, place, store.ConfigSet(kept.Scopes), kept.User)
			if err != nil {
				return nil, err
			}
			return &slackapi.Token{Config: true, Scopes: map[string]bool{}, As: me}, nil
		}
	}
	return nil, slackapi.Refuse("invalid_auth")
}
