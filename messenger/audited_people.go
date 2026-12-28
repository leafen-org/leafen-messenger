package messenger

import (
	"context"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of people themselves: that they came into the
// organization, what they are called, their address, their logins, and who
// looks after a channel.

// joinOrganization has someone in an organization with a role, under the name
// and address their account has, and records them the first time they are in it:
// by whoever let them in (by), or by themselves, into the workspace they came to
// (place, "" for one that is yet to be made).
func joinOrganization(writer *store.Writer, org, place string, user store.User, role, name, email string, by store.AuditedPerson, at time.Time) error {
	there, err := writer.KnownIn(org, user.PK)
	if err != nil {
		return err
	}
	if err := writer.JoinOrganization(org, user.PK, role, at); err != nil {
		return err
	}
	if err := accountNamed(writer, org, user, name, email, at); err != nil || there {
		return err
	}
	who := store.AuditedPerson{ID: user.ID, Name: name, Email: email}
	if by.ID == "" {
		by = who
	}
	return auditAs(writer, org, place, by, "user_created", auditedUser(who), nil, at)
}

// accountNamed takes up the name and address of someone's account in an
// organization. A new address is recorded by nobody: who changed it is the
// server's to know.
func accountNamed(writer *store.Writer, org string, user store.User, name, email string, at time.Time) error {
	if name == "" && email == "" {
		return nil
	}
	was, err := writer.AuditedPerson(org, user.PK)
	if err != nil {
		return err
	}
	if err := writer.RealName(user.PK, org, name, email, at); err != nil || was.Email == "" || was.Email == email {
		return err
	}
	now, err := writer.AuditedPerson(org, user.PK)
	if err != nil {
		return err
	}
	place, err := writer.OnlyPlace(org, user.PK)
	if err != nil {
		return err
	}
	return auditAs(writer, org, place, store.AuditedPerson{}, "user_email_updated", auditedUser(now), map[string]any{"previous_value": was.Email, "new_value": email}, at)
}

// auditProfile records which parts of someone's profile were changed, never what
// they say. A status is theirs to say, and no part of it.
func auditProfile(writer *store.Writer, me caller, whose int64, fields []string, at time.Time) error {
	if len(fields) == 0 {
		return nil
	}
	who, err := writer.AuditedPerson(me.workspace.Org, whose)
	if err != nil {
		return err
	}
	return auditAt(writer, me, "user_profile_updated", auditedUser(who), map[string]any{"fields": fields}, at)
}

// profileFields are the parts of a profile an edit changes, as records tell of
// them: someone's own edit of their names, their title or their pronouns, and
// everything an administrator changes of another's.
func profileFields(was store.Person, edit store.ProfileEdit, own map[string]store.ProfileValue, others bool) []string {
	fields, kept := []string{}, was.Profile
	for _, one := range []struct {
		name   string
		before string
		value  *string
		told   bool
	}{{"real_name", was.RealName, edit.RealName, true}, {"display_name", was.DisplayName, edit.DisplayName, true}, {"title", kept.Title, edit.Title, true},
		{"pronouns", kept.Pronouns, edit.Pronouns, true}, {"phone", kept.Phone, edit.Phone, others},
		{"name_pronunciation", kept.NamePronunciation, edit.NamePronunciation, others}, {"start_date", kept.StartDate, edit.StartDate, others}} {
		if one.told && one.value != nil && *one.value != one.before {
			fields = append(fields, one.name)
		}
	}
	if others && len(own) > 0 {
		fields = append(fields, "fields")
	}
	return fields
}

// setManager makes someone a manager of a channel, or no longer, recorded where
// that changes what they are.
func setManager(writer *store.Writer, me caller, channel store.Channel, user int64, on bool, at time.Time) error {
	was, err := writer.IsManager(channel.PK, user)
	if err != nil {
		return err
	}
	if err := writer.SetManager(channel.PK, user, on, at.Unix()); err != nil {
		return err
	}
	if is, err := writer.IsManager(channel.PK, user); err != nil || is == was {
		return err
	}
	who, err := writer.AuditedPerson(me.workspace.Org, user)
	if err != nil {
		return err
	}
	action := map[bool]string{true: "role_assigned", false: "role_removed"}[on]
	return auditAt(writer, me, action, auditedUser(who), managerOf(store.AuditedChannel{ID: channel.ID, Name: channel.Name, Kind: channel.Kind}), at)
}

// makerManages has whoever made a channel that was brought here manage it
// (store.MakerManages), recorded as done by who brought it.
func makerManages(writer *store.Writer, by, conversation, maker int64, at time.Time) (bool, error) {
	if manages, err := writer.MakerManages(conversation, maker, at); err != nil || !manages {
		return false, err
	}
	channel, err := writer.AuditedChannel(conversation)
	if err != nil {
		return false, err
	}
	who, err := writer.AuditedPerson(channel.Org, maker)
	if err != nil {
		return false, err
	}
	actor, err := writer.AuditedPerson(channel.Org, by)
	if err != nil {
		return false, err
	}
	return true, auditAs(writer, channel.Org, "", actor, "role_assigned", auditedUser(who), managerOf(channel), at)
}

// managerOf is the role a record tells of someone a channel's manager.
func managerOf(channel store.AuditedChannel) map[string]any {
	return map[string]any{"role": "channel_manager", "channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}}
}

// auditSessions records whose logins an administrator ended.
func (w *web) auditSessions(ctx context.Context, me caller, action string, person store.Person, details map[string]any) error {
	return me.data.Write(ctx, func(writer *store.Writer) error { return w.audit(writer, me, action, userEntity(person), details) })
}

// signInActions are the records of what the server tells of its logins.
var signInActions = map[account.SignInNews]string{
	account.SignedIn: "user_login", account.SignInRefused: "user_login_failed", account.SignedOut: "user_logout",
}

// SignInNews records that one of the messenger's people logged in, was refused
// or logged out, in each organization they are in.
func (service *Service) SignInNews(ctx context.Context, userID string, news account.SignInNews, at time.Time) {
	data, action := service.Data(), signInActions[news]
	if data == nil || action == "" {
		return
	}
	user, err := data.UserOfAccount(ctx, userID)
	if err != nil {
		return // None of the messenger's people.
	}
	workspaces, err := data.MemberOf(ctx, user.PK)
	if err == nil {
		err = data.Write(ctx, func(writer *store.Writer) error {
			told := map[string]bool{}
			for _, workspace := range workspaces {
				if told[workspace.Org] {
					continue
				}
				told[workspace.Org] = true
				who, err := writer.AuditedPerson(workspace.Org, user.PK)
				if err != nil {
					return err
				}
				place, err := writer.OnlyPlace(workspace.Org, user.PK)
				if err != nil {
					return err
				}
				if err := auditAs(writer, workspace.Org, place, who, action, auditedUser(who), nil, at); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err != nil {
		guard.Failed("a login's record in the audit log", err)
	}
}
