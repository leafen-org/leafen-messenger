package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Looking after a workspace's members: who they are, what each may be — owner,
// administrator, member, guest — and taking one out, or having them back. Their
// account is the server's; here only their place in the workspace changes.

func cursorWords(next int64) string {
	if next == 0 {
		return ""
	}
	return strconv.FormatInt(next, 10)
}

func (w *web) adminUsers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	frontline, err := me.data.Frontline(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	// How each signs in, as the member table's column says it.
	ways, err := w.signInWays(ctx, members)
	if err != nil {
		return nil, err
	}
	users := []adminUserWire{}
	for _, one := range members {
		kept, marked := frontline[one.PK]
		way := ways[one.AccountID]
		users = append(users, adminUserWire{ID: one.ID, Email: one.Profile.Email, Username: one.DisplayName, FullName: one.RealName,
			Role: one.Role, Has2FA: way == account.SignInTwoFactor, SignIn: string(way),
			IsAdmin: isAdmin(one.Role), IsOwner: one.Role == "owner" || one.Role == "primary_owner", IsPrimaryOwner: one.Role == "primary_owner",
			IsRestricted: one.Role == "multi_channel_guest" || one.Role == "single_channel_guest", IsUltraRestricted: one.Role == "single_channel_guest",
			IsActive: !one.Deactivated, DateCreated: one.JoinedAt, DeactivatedTS: one.LeftAt, ExpirationTS: one.ExpiresAt, Workspaces: []string{me.workspace.ID},
			IsFrontline: marked, AccessPausedTS: kept.PausedAt, IsInvitedUser: one.Invited, InviteID: one.Invite})
	}
	return slackapi.Answer(adminUsersAnswer{Users: users}), nil
}

// signInWays is how each of these members signs in, by their account, as the
// server says it (account.Checks.SignInWays).
func (w *web) signInWays(ctx context.Context, members []store.Member) (map[string]account.SignInWay, error) {
	if w.checks.SignInWays == nil {
		return nil, nil
	}
	accounts := make([]string, 0, len(members))
	for _, one := range members {
		if one.AccountID != "" {
			accounts = append(accounts, one.AccountID)
		}
	}
	return w.checks.SignInWays(ctx, accounts)
}

// above says how much of a workspace a role looks after: whoever changes
// another's place is above what they were and what they become: administrators
// change members, and owners administrators.
func above(role string) int {
	switch role {
	case "primary_owner":
		return 3
	case "owner":
		return 2
	case "admin":
		return 1
	}
	return 0
}

// rank is how much of their workspace a caller looks after (above): an
// administrator of the organization looks after each of its workspaces, in it
// or not (its owners as owners).
func (w *web) rank(ctx context.Context, me caller) (int, error) {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return 0, err
	}
	org, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return 0, err
	}
	if org == "primary_owner" {
		org = "owner"
	}
	return max(above(self.Role), above(org)), nil
}

// membered is the member a call names (user_id), as someone who may make them
// something else.
func (w *web) membered(ctx context.Context, call *slackapi.Call, to string) (caller, store.Person, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return me, store.Person{}, err
	}
	mine, err := w.rank(ctx, me)
	if err != nil {
		return me, store.Person{}, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil || person.Role == "" {
		return me, person, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	switch {
	case person.PK == me.user.PK:
		return me, person, slackapi.Refuse("cannot_be_self")
	case person.Role == "primary_owner":
		return me, person, slackapi.Refuse("cannot_be_primary_owner")
	case above(person.Role) > mine, above(to) > mine, mine < 2 && (above(person.Role) > 0 || above(to) > 0):
		return me, person, slackapi.Refuse("cannot_be_changed")
	}
	return me, person, nil
}

// placed keeps a member's new place and has every screen know it; a change that
// finds them as they were made already leaves no record, and nobody hears of it.
func (w *web) placed(ctx context.Context, me caller, person store.Person, action string, change func(*store.Writer) (bool, error), details map[string]any) error {
	changed := false
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		if changed, err = change(writer); err != nil || !changed {
			return err
		}
		if err := w.audit(writer, me, action, userEntity(person), details); err != nil {
			return err
		}
		_, err = w.adminEnded(writer, me)
		return err
	}); err != nil || !changed {
		return err
	}
	return w.placeChanged(ctx, me, person)
}

// placeChanged has every screen know a member's new place; person is as they
// were before it.
func (w *web) placeChanged(ctx context.Context, me caller, person store.Person) error {
	w.people.forget(person.AccountID)
	w.canvases.recheckPerson(person.PK)
	w.live.Send([]string{person.AccountID}, workspaceChanged(workspaceChangedEventWire{}))
	// @admins and @owners follow the roles.
	if err := w.rolesFollowed(ctx, me); err != nil {
		return err
	}
	now, err := w.personChanged(ctx, me, person.PK)
	if err == nil && guestStatus(person) != guestStatus(now) && (isGuest(person.Role) || isGuest(now.Role)) {
		at := store.TS(w.now().UnixMicro())
		w.sendPersonToOrg(ctx, me, now.PK, userEvent(userEventWire{Type: userGuestStatusChangedEvent, User: userRecord(me.workspace, now), CacheTS: w.now().Unix(), EventTS: at}))
	}
	return err
}

// guestStatus is what Slack's user_guest_status_changed tells a change of: a
// member, a guest of many channels or of one, and a guest deactivated.
func guestStatus(person store.Person) string {
	return person.Role + map[bool]string{true: " deactivated"}[person.Deactivated]
}

func isGuest(role string) bool {
	return role == "multi_channel_guest" || role == "single_channel_guest"
}

// roleRefusal says why someone's role isn't one workspace's to change.
func roleRefusal(err error) error {
	if errors.Is(err, store.ErrOrganizationRole) {
		return slackapi.Refuse("organization_role_higher")
	}
	return err
}

func (w *web) roleSet(role string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		if whole, err := w.overWhole(ctx, call); err != nil {
			return nil, err
		} else if whole {
			return w.orgRoleSet(ctx, call, role)
		}
		me, person, err := w.membered(ctx, call, role)
		if err != nil {
			return nil, err
		}
		// A guest is made a member first, and looks after the workspace from
		// there: never at once.
		if role != "member" && isGuest(person.Role) {
			return nil, slackapi.Refuse("invalid_role_for_user")
		}
		details := map[string]any{}
		return slackapi.Result{}, w.placed(ctx, me, person, "role_change_to_"+map[string]string{"owner": "owner", "admin": "admin", "member": "user"}[role], func(writer *store.Writer) (bool, error) {
			// Their own there: it may be more in the organization.
			was, _, err := writer.Place(me.workspace.ID, person.PK)
			if err != nil {
				return false, err
			}
			if err := writer.SetRole(me.workspace, person.PK, role, 0); err != nil {
				return false, roleRefusal(err)
			}
			if details["previous_role"] = was; was == role {
				details["previous_role"] = person.Role
			}
			return was != role || person.Role != role, writer.InviteAs(me.workspace.ID, person.PK, role, 0, nil)
		}, details)
	}
}

// memberEnds takes a member out of the workspace: they read and write
// nothing here, and what they wrote stays; back, they are as they were.
func (w *web) memberEnds(back bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, person, err := w.membered(ctx, call, "member")
		if err != nil {
			return nil, err
		}
		// Someone who hasn't come yet goes with their invitation, which would
		// let them in all the same.
		if person.Invited && !back {
			invite, err := me.data.InviteFor(ctx, person.PK)
			if err != nil {
				return nil, found(err, "user_not_found")
			}
			return slackapi.Result{}, w.withdraw(ctx, me, invite)
		}
		action := "user_deactivated"
		if back {
			action = "user_reactivated"
			if err := accountStands(ctx, me.data, person.PK); err != nil {
				return nil, err
			}
		}
		if err := w.placed(ctx, me, person, action, func(writer *store.Writer) (bool, error) {
			if person.Deactivated != back {
				return false, nil
			}
			if !back {
				if held, err := writer.OnlyPlaceHeld(me.workspace, person.PK); err != nil {
					return false, err
				} else if err := w.staysHeld(ctx, me, held); err != nil {
					return false, err
				}
			}
			return true, writer.EndMember(me.workspace.ID, person.PK, w.now(), back)
		}, nil); err != nil {
			return nil, err
		}
		if back {
			return slackapi.Result{}, nil
		}
		w.live.Drop(person.AccountID)
		return w.stillUses(ctx, me, person), nil
	}
}

// staysHeld refuses to take someone out of the last workspace they are in while
// they are more than a member of its organization (held, "" for no more): back in
// one they would be that no more, which is the organization's owners' to say.
func (w *web) staysHeld(ctx context.Context, me caller, held string) error {
	if held == "" {
		return nil
	}
	mine, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err == nil && !mayMake(mine, held, "member") {
		err = slackapi.Refuse("organization_role_held")
	}
	return err
}

// guestsDue takes out the guests whose time is over.
func (w *web) guestsDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	guests, err := data.ExpiredGuests(ctx, w.now())
	if err != nil || len(guests) == 0 {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for user, workspace := range guests {
		var before store.Person
		at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == workspace })
		if at >= 0 {
			if people, err := data.PeopleByPK(ctx, workspaces[at], []int64{user}); err == nil {
				before = people[user]
			}
		}
		// One who never came goes with their invitation (memberEnds).
		if before.Invited {
			if invite, err := data.InviteFor(ctx, user); err == nil {
				_ = w.withdraw(ctx, caller{data: data, workspace: workspaces[at]}, invite)
			}
			continue
		}
		if data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.EndMember(workspace, user, w.now(), false); err != nil || at < 0 || before.PK == 0 {
				return err
			}
			return w.audit(writer, caller{data: data, workspace: workspaces[at]}, "guest_expired", userEntity(before), nil)
		}) != nil {
			continue
		}
		if accounts, err := data.AccountsOf(ctx, []int64{user}); err == nil {
			w.people.forget(accounts[user])
			w.live.Drop(accounts[user])
		}
		// The organization's screens and apps hear of it, as of a guest an
		// administrator deactivated.
		if at >= 0 && before.PK != 0 {
			me := caller{data: data, workspace: workspaces[at]}
			if now, err := w.personChanged(ctx, me, user); err == nil {
				w.sendPersonToOrg(ctx, me, now.PK, userEvent(userEventWire{Type: userGuestStatusChangedEvent, User: userRecord(me.workspace, now), CacheTS: w.now().Unix(),
					EventTS: store.TS(w.now().UnixMicro())}))
			}
		}
	}
}

// rulesEvery is how many of the schedule's turns (5 s) pass between keeping
// the workspaces' rules: an hour.
const rulesEvery = int(time.Hour / (5 * time.Second))
