package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who looks after an organization of several workspaces: its one primary
// owner, its owners and its administrators, who are owners and administrators
// in each workspace of it they are in. Its owners make others owners and
// administrators and take that back from its administrators; from an owner only
// its primary owner does, who alone hands the organization on
// (org_ownership.go). An administrator of it reads who they are and changes
// none. What someone is in one workspace, its own owners say (admin_members.go).

func (w *web) registerOrgMembers(api *slackapi.API) {
	// The messenger's own, for its screens. Changing what someone is there is
	// admin.users.setOwner, setAdmin and setRegular with its ID in place of a
	// workspace's (team_id).
	api.Handle(adminOrganizationMembersMethod, reading(w.orgMembers))
	api.Handle(adminOrganizationStandingMethod, reading(w.orgStanding))
	api.Handle(adminOrganizationTransferOwnershipMethod, changing(w.orgTransfer))
}

// mayMake says whether someone who is mine in an organization may make another,
// held there, what to says. Its primary owner is made nothing else, nor anyone
// that by this.
func mayMake(mine, held, to string) bool {
	switch {
	case held == "primary_owner" || to == "primary_owner":
		return false
	case mine == "primary_owner":
		return true
	}
	return mine == "owner" && held != "owner"
}

// ofSeveral is a caller whose organization has several workspaces: of one
// there is nothing to look after but that one.
func (w *web) ofSeveral(ctx context.Context, call *slackapi.Call) (caller, []store.Workspace, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, nil, err
	}
	places, _, err := orgPlaces(ctx, me)
	if err == nil && len(places) < 2 {
		err = slackapi.Refuse("not_an_enterprise")
	}
	return me, places, err
}

// orgStanding is what the caller is in their organization, which of its pages
// are theirs, and whether they may hand it on.
func (w *web) orgStanding(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	places, _, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	// Of one that never had another workspace, that one's owners own all of it.
	whole := w.ownerOnly(ctx, me)
	if whole == nil {
		whole = ownsAll(ctx, me)
	}
	if refusal := (&slackapi.Error{}); whole != nil && !errors.As(whole, &refusal) {
		return nil, whole
	}
	answer := orgStandingAnswer{EnterpriseID: me.workspace.Org, Role: role, IsAdmin: isAdmin(role), IsOwner: whole == nil, Several: len(places) > 1, CanTransfer: role == "primary_owner" && len(places) > 1}
	if answer.CanTransfer {
		answer.Action = orgTransferAction(me.workspace.Org)
	}
	return slackapi.Answer(answer), nil
}

// orgMembers lists an organization's people by name, those who look after it
// first (only them, with leads): what each is in it and in its workspaces, and
// what the caller may make of them. Its owners and administrators read it.
func (w *web) orgMembers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, places, err := w.ofSeveral(ctx, call)
	if err != nil {
		return nil, err
	}
	mine, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err != nil {
		return nil, err
	}
	if !isAdmin(mine) {
		return nil, slackapi.Refuse("not_an_admin")
	}
	skip, limit, err := paged(call, 100, 1000)
	if err != nil {
		return nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	find, leads, found := strings.ToLower(strings.TrimSpace(arg(call, "query"))), flag(call, "leads"), []*store.OrgPerson{}
	for _, one := range people {
		// Someone in none of its workspaces is listed while they would look
		// after them as they came back.
		if one.LeftAt != 0 || !isAdmin(one.Role) && (leads || len(one.Roles) == 0) {
			continue
		}
		if slices.ContainsFunc([]string{one.RealName, one.DisplayName, one.Email, one.ID}, func(word string) bool { return strings.Contains(strings.ToLower(word), find) }) {
			found = append(found, one)
		}
	}
	slices.SortFunc(found, func(a, b *store.OrgPerson) int {
		if higher := above(b.Role) - above(a.Role); higher != 0 {
			return higher
		}
		if named := strings.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name())); named != 0 {
			return named
		}
		return int(a.PK - b.PK)
	})
	total, next := len(found), ""
	if skip+limit < total {
		next = strconv.Itoa(skip + limit)
	}
	members := []orgMemberWire{}
	for _, one := range found[min(skip, total):min(skip+limit, total)] {
		in := []orgPlaceWire{}
		for _, place := range places {
			if role := one.Roles[place.ID]; role != "" {
				in = append(in, orgPlaceWire{ID: place.ID, Name: place.Name, Role: role})
			}
		}
		may := []string{}
		for _, to := range []string{"owner", "admin", "member"} {
			if one.PK != me.user.PK && to != one.Role && mayMake(mine, one.Role, to) && (to == "member" || fullIn(one)) {
				may = append(may, to)
			}
		}
		members = append(members, orgMemberWire{ID: one.ID, Name: one.Name(), RealName: one.RealName, Email: one.Email, Role: one.Role, IsFrontline: one.Frontline, Teams: in, May: may,
			CanOwn: one.PK != me.user.PK && mine == "primary_owner" && fullIn(one)})
	}
	return slackapi.Answer(orgMembersAnswer{EnterpriseID: me.workspace.Org, Members: members, TotalCount: total, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// fullIn says whether someone is a full member wherever they are in their
// organization, and somewhere: a guest, or one of its frontline members, is made
// a member like any other first, and looks after all of it from there.
func fullIn(one *store.OrgPerson) bool {
	if one.Frontline {
		return false
	}
	for _, role := range one.Roles {
		if isGuest(role) {
			return false
		}
	}
	return len(one.Roles) > 0
}

// overWhole says whether a call is about the caller's whole organization (its
// ID as team_id), not one of its workspaces.
func (w *web) overWhole(ctx context.Context, call *slackapi.Call) (bool, error) {
	team := arg(call, "team_id")
	if team == "" {
		return false, nil
	}
	me, err := w.people.member(ctx, call)
	return err == nil && team == me.workspace.Org, err
}

// orgMembered is whom a call makes something else in the caller's organization
// (user_id), as they are now, and refuses who may not.
func (w *web) orgMembered(ctx context.Context, call *slackapi.Call, to string) (caller, *store.OrgPerson, error) {
	me, _, err := w.ofSeveral(ctx, call)
	if err != nil {
		return me, nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return me, nil, err
	}
	mine, person := people[me.user.PK], (*store.OrgPerson)(nil)
	for _, one := range people {
		if one.ID == arg(call, "user_id") && one.LeftAt == 0 {
			person = one
		}
	}
	switch {
	case mine == nil || mine.LeftAt != 0 || !isOwner(mine.Role):
		return me, nil, slackapi.Refuse("not_an_org_owner")
	case person == nil:
		return me, nil, slackapi.Refuse("user_not_found")
	case person.PK == me.user.PK:
		return me, nil, slackapi.Refuse("cannot_be_self")
	case person.Role == "primary_owner":
		return me, nil, slackapi.Refuse("cannot_be_primary_owner")
	case !mayMake(mine.Role, person.Role, to) && person.Role != to:
		return me, nil, slackapi.Refuse("not_org_primary_owner")
	case to != "member" && person.Frontline:
		return me, nil, slackapi.Refuse("frontline_member")
	case to != "member" && !fullIn(person):
		return me, nil, slackapi.Refuse("invalid_role_for_user")
	}
	return me, person, nil
}

// orgRoleSet makes someone an owner or an administrator of the whole
// organization, or a member of it like any other: then they look after none of
// its workspaces any more, but one whose primary owner they are.
func (w *web) orgRoleSet(ctx context.Context, call *slackapi.Call, to string) (slackapi.Result, error) {
	me, person, err := w.orgMembered(ctx, call, to)
	if err != nil || person.Role == to {
		return slackapi.Result{}, err
	}
	action := "role_change_to_" + map[string]string{"owner": "owner", "admin": "admin", "member": "user"}[to]
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		lowered, err := writer.SetOrganizationRole(me.workspace.Org, person.PK, person.Role, to)
		if errors.Is(err, store.ErrNotFound) {
			return slackapi.Refuse("role_changed_meanwhile")
		} else if err != nil {
			return err
		}
		if err := w.auditWhole(writer, me, action, orgEntity(person), map[string]any{"previous_role": person.Role}); err != nil {
			return err
		}
		// Each workspace's owners find in their own log who looks after it no more.
		for _, one := range lowered {
			if err := w.audit(writer, me, action, orgEntity(person), map[string]any{"previous_role": one.Role, "team_id": one.Workspace}); err != nil {
				return err
			}
		}
		_, err = w.adminEnded(writer, me)
		return err
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.orgRoleChanged(ctx, me, person)
}

func orgEntity(one *store.OrgPerson) map[string]any {
	return auditedUser(store.AuditedPerson{ID: one.ID, Name: one.Name(), Email: one.Email})
}

// auditWhole records something done to the caller's organization, which those
// who look after all of it read.
func (w *web) auditWhole(writer *store.Writer, me caller, action string, entity, details map[string]any) error {
	who, err := me.doer(writer)
	if err != nil {
		return err
	}
	details["org_level"] = true
	return auditAs(writer, me.workspace.Org, "", who, action, entity, details, w.now())
}

// orgRoleChanged has every screen know what someone is now in each workspace
// they are in, theirs first, with its @admins and @owners.
func (w *web) orgRoleChanged(ctx context.Context, me caller, person *store.OrgPerson) error {
	w.people.forget(person.AccountID)
	w.canvases.recheckPerson(person.PK)
	w.live.Send([]string{person.AccountID}, workspaceChanged(workspaceChangedEventWire{}))
	places, _, err := orgPlaces(ctx, me)
	if err != nil {
		return err
	}
	for _, place := range places {
		if person.Roles[place.ID] == "" {
			continue
		}
		there := me
		there.workspace = place
		if err := w.rolesFollowed(ctx, there); err != nil {
			return err
		}
		if _, err := w.personChanged(ctx, there, person.PK); err != nil {
			return err
		}
	}
	return nil
}

// orgRole words what a call that makes someone something in the whole
// organization does, and asks about it each time.
func (asked *question) orgRole(to string) error {
	me, person, err := asked.web.orgMembered(asked.ctx, asked.call, to)
	if err != nil {
		return err
	}
	if person.Role == to {
		return errNothingToAsk
	}
	one, err := me.data.PersonByID(asked.ctx, me.workspace, person.ID)
	if err != nil {
		return found(err, "user_not_found")
	}
	if err := asked.toward(one); err != nil {
		return err
	}
	asked.once = true
	switch to {
	case "owner":
		asked.does("조직 소유자로 지정", "Make someone an organization owner")
		asked.add("조직 전체의 소유자가 되어 모든 워크스페이스를 관리합니다. 조직의 주 소유자만 되돌릴 수 있습니다.",
			"They become an owner of the whole organization, in each of its workspaces. Only its primary owner can take that back.")
	case "admin":
		asked.does("조직 관리자로 지정", "Make someone an organization administrator")
		asked.add("조직 전체의 관리자가 되어 모든 워크스페이스를 관리합니다.", "They become an administrator of the whole organization, in each of its workspaces.")
	default:
		asked.does("조직의 일반 멤버로 바꾸기", "Make someone a regular member of the organization")
		asked.add("조직과 모든 워크스페이스에서 소유자나 관리자 역할을 잃습니다. 주 소유자인 워크스페이스만 남습니다.",
			"They lose their role as an owner or administrator in the organization and in every workspace of it, but one whose primary owner they are.")
	}
	return nil
}
