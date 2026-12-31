package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// oauth.v2.user.access, as the Web API's: an app asking only a person's scopes
// (an MCP client, an editor's plug-in) trades the code for the person's token —
// with its secret, or as a public client with PKCE (the S256 challenge given
// when the person said yes, answered by its verifier). Its refresh token, when
// it rotates, goes as oauth.v2.access's. It installs where the yes was for: the
// person's workspace, or their whole organization (addToChosen).
func (w *web) oauthUserAccess(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	client, secret := arg(call, "client_id"), arg(call, "client_secret")
	if call.Request != nil {
		if name, word, ok := call.Request.BasicAuth(); ok {
			client, secret = name, word
		}
	}
	app, err := data.AppByClient(ctx, client)
	if err != nil {
		return nil, found(err, "invalid_client_id")
	}
	if secret != "" && !app.ProvedBy(secret) {
		return nil, slackapi.Refuse("bad_client_secret")
	}
	switch kind := arg(call, "grant_type"); kind {
	case "", "authorization_code":
	case "refresh_token":
		return w.refreshAccess(ctx, call, app, secret, "bad_client_secret")
	default:
		return nil, slackapi.Refuse("invalid_grant_type")
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	if len(manifest.OAuth.Scopes.User) == 0 {
		return nil, slackapi.Refuse("no_user_scopes")
	}
	granted := store.Grant{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		granted, err = writer.TakeGrant(arg(call, "code"), w.now())
		return err
	}); err != nil {
		return nil, found(err, "invalid_code")
	}
	if granted.App != app.ID || granted.CreatedAt+grantLife < w.now().Unix() {
		return nil, slackapi.Refuse("invalid_code")
	}
	if redirect := arg(call, "redirect_uri"); redirect != "" && redirect != granted.Redirect {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	if granted.Challenge != "" {
		sum := sha256.Sum256([]byte(arg(call, "code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != granted.Challenge {
			return nil, slackapi.Refuse("invalid_code_verifier")
		}
	} else if secret == "" {
		return nil, slackapi.Refuse("bad_client_secret")
	}
	me, err := w.callerOf(ctx, data, granted.Workspace, granted.User)
	if err != nil {
		return nil, err
	}
	me.itself = false
	installation, tokens, err := w.install(ctx, me, app, manifest, grant{user: granted.UserScopes, admin: granted.Admin, org: granted.Org})
	if err != nil {
		return nil, err
	}
	scopes, err := scopesOf(ctx, data, tokens["user"], granted.UserScopes)
	if err != nil {
		return nil, err
	}
	answer := oauthUserAccessAnswer{AccessToken: tokens["user"], TokenType: "Bearer", Scope: scopes, UserID: me.user.ID,
		AppID: app.ID, Team: tokenTeam(me.workspace, granted.Org), IsEnterpriseInstall: granted.Org}
	if granted.Org {
		answer.Enterprise = w.tokenEnterprise(ctx, me)
	}
	if err := w.addToChosen(ctx, me, installation, granted); err != nil {
		return nil, err
	}
	if refresh := tokens["user_refresh"]; refresh != "" {
		answer.RefreshToken, answer.ExpiresIn = refresh, int(rotationLife.Seconds())
	}
	return slackapi.Answer(answer), nil
}
