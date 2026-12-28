package messenger

import (
	"context"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/trial"
)

// heldChecks are the server's checks, which do nothing for what is only tried:
// no sign-in ended, no proof of who someone is used up, nobody told.
func heldChecks(checks account.Checks) account.Checks {
	if end := checks.EndSessions; end != nil {
		checks.EndSessions = func(ctx context.Context, by account.Identity, userID string, sessionIDs []string, kind account.SessionKind) error {
			if err := trial.Acts(ctx); err != nil {
				return err
			}
			return end(ctx, by, userID, sessionIDs, kind)
		}
	}
	if take := checks.TakeReauth; take != nil {
		checks.TakeReauth = func(request *http.Request, action string) error {
			if err := trial.Acts(request.Context()); err != nil {
				return err
			}
			return take(request, action)
		}
	}
	if tell := checks.TellAdded; tell != nil {
		checks.TellAdded = func(ctx context.Context, userIDs []string, notice account.AddedNotice) error {
			if err := trial.Acts(ctx); err != nil {
				return err
			}
			return tell(ctx, userIDs, notice)
		}
	}
	return checks
}

// unasked is what a call is answered whatever its person says: its method's
// own refusal — it isn't theirs to do, a name another has, someone in the
// channel already —, of all of it or of each it names. nil is one that comes
// to doing something, which its person is asked about. The method says so
// itself, tried (trial), so what is asked and what is answered after a yes
// never say something else.
func (w *web) unasked(ctx context.Context, call *slackapi.Call) error {
	answer, err := w.api.Would(ctx, call)
	if err != nil || answer == nil {
		return err
	}
	refuses := answer["ok"] != true
	// What a method says of each it names that it did nothing with.
	for _, left := range []string{"invites", "invalid_users", "not_added"} {
		each, _ := answer[left].([]any)
		refuses = refuses || len(each) > 0
	}
	if !refuses {
		return nil
	}
	return account.AppRefusal{Status: http.StatusOK, Body: answer}
}
