package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A member's request for an app, told where those who look after the
// workspace's apps are (app_approvers.go), as a request to invite someone is
// (invite_request_cards.go): the messenger's bot writes to each of them, or in
// the one channel chosen for it (settings.AppsChannel) — who asks for which
// app, why, and what it asks for —, with buttons to approve or restrict it
// (admin.apps.approve/restrict). Once one of them decides, the lines say who
// did, and whoever asked hears what became of it; one taken back, or whose app
// is no more, loses its buttons.

// appRequestValue begins the value of such a line's buttons.
const appRequestValue = "app_request|"

// tellAppRequest writes a request where the workspace has them told.
func (w *web) tellAppRequest(ctx context.Context, me caller, set settings, app store.App, asked store.AppPolicy) {
	line := func(language string, _ bool) (string, []any) { return appRequestCard(me, app, asked, language) }
	cards := w.tellThose(ctx, me, set.AppsChannel, func(one store.Person) bool {
		approves, err := approvesApps(ctx, me, set, one)
		return err == nil && approves
	}, line)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepAppCards(asked.ID, cards) }); errors.Is(err, store.ErrNotFound) {
		// Decided, or taken back, as they were written.
		w.endCards(ctx, me, cards)
	}
}

// appRequestCard is the line that tells of a request, with its buttons.
func appRequestCard(me caller, app store.App, asked store.AppPolicy, language string) (string, []any) {
	said := meant.CardAsksApp(meant.Name(app.Name), meant.User(me.user.ID), meant.Name(me.workspace.Name))
	elements := []any{askedSection(said, language, "app")}
	if asked.Reason != "" {
		elements = append(elements, map[string]any{"type": "rich_text_quote", "elements": []any{textElement(asked.Reason)}})
	}
	blocks := []any{map[string]any{"type": "rich_text", "elements": elements}}
	if len(asked.Scopes) > 0 {
		blocks = append(blocks, askedContext(meant.Field(meant.CardAskedFor, meant.Names(asked.Scopes)), language))
	}
	value := appRequestValue + appRequestID(asked.ID) + "|"
	return said.In(language), append(blocks, map[string]any{"type": "actions", "elements": []any{
		askedButton(meant.CardApprove, language, "primary", value+"approve", ""),
		askedButton(meant.CardRestricts, language, "", value+"restrict", ""),
	}})
}

// settleApp turns the lines that told of the requests a decision answered into
// what was decided, and tells whoever asked.
func (w *web) settleApp(ctx context.Context, me caller, app store.App, status string, answered []store.AppPolicy) {
	button, line := "approve", meant.CardAppApproved
	if status == "restricted" {
		button, line = "restrict", meant.CardAppRestricted
	}
	for _, one := range answered {
		w.pressCards(ctx, me, one.Cards, button)
		if one.RequestedBy != me.user.PK {
			w.tellAsker(ctx, me, one.RequestedBy, line(meant.Name(app.Name), meant.User(me.user.ID), meant.Name(me.workspace.Name)))
		}
	}
}
