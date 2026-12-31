package messenger

import (
	"context"
	"errors"
	"fmt"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An organization's primary owner handing it on to another of its full
// members, proven again to be them, as one of its workspaces is
// (ownership_transfer.go) and apart from those: each stays whose it is. There
// is one always; whoever was is one of its owners from then on, and only the new
// one can give it back.

// orgTransferAction is what a proof for handing an organization on names.
func orgTransferAction(org string) string { return "messenger.organization.transfer:" + org }

// orgHeir is whom a call hands the caller's organization on to (user_id): a
// full member of it whose account may act.
func (w *web) orgHeir(ctx context.Context, call *slackapi.Call) (caller, *store.OrgPerson, error) {
	me, _, err := w.ofSeveral(ctx, call)
	if err != nil {
		return me, nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return me, nil, err
	}
	if mine := people[me.user.PK]; mine == nil || mine.LeftAt != 0 || mine.Role != "primary_owner" {
		return me, nil, slackapi.Refuse("not_org_primary_owner")
	}
	for _, one := range people {
		if one.ID != arg(call, "user_id") || one.LeftAt != 0 {
			continue
		}
		if one.PK == me.user.PK {
			return me, nil, slackapi.Refuse("cannot_be_self")
		}
		acts, err := w.acting(ctx, []store.Person{{PK: one.PK, AccountID: one.AccountID}}, 1)
		if err == nil && (len(acts) == 0 || !fullIn(one)) {
			err = slackapi.Refuse("not_a_full_member")
		}
		return me, one, err
	}
	return me, nil, slackapi.Refuse("user_not_found")
}

func (w *web) orgTransfer(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, to, err := w.orgHeir(ctx, call)
	if err != nil {
		return nil, err
	}
	if call.Token != nil || w.checks.TakeReauth == nil || call.Request == nil {
		return nil, slackapi.Refuse(account.ReauthRequired)
	}
	if err := w.checks.TakeReauth(call.Request, orgTransferAction(me.workspace.Org)); errors.Is(err, account.ErrReauthRequired) {
		return nil, slackapi.Refuse(account.ReauthRequired)
	} else if err != nil {
		return nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	from := people[me.user.PK]
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.HandOrganizationOn(me.workspace.Org, me.user.PK, to.PK); errors.Is(err, store.ErrNotFound) {
			return slackapi.Refuse("role_changed_meanwhile")
		} else if err != nil {
			return err
		}
		details := map[string]any{"previous_role": to.Role}
		apps, err := w.adminEnded(writer, me)
		if err != nil {
			return err
		}
		if len(apps) > 0 {
			details["apps_no_longer_administering"] = apps
		}
		return w.auditWhole(writer, me, "owner_transferred", orgEntity(to), details)
	}); err != nil {
		return nil, err
	}
	err = errors.Join(w.orgRoleChanged(ctx, me, to), w.orgRoleChanged(ctx, me, from))
	for _, told := range []struct {
		who, by *store.OrgPerson
		line    string
	}{{to, from, "to"}, {from, to, "from"}} {
		words := orgOwnedWords[w.writtenFor(ctx, told.who.AccountID)]
		theirs := caller{data: me.data, user: store.User{PK: told.who.PK, ID: told.who.ID}, workspace: me.workspace}
		if in, err := me.data.MemberOf(ctx, told.who.PK); err == nil && len(in) > 0 {
			theirs.workspace = in[0]
		}
		name, err := w.orgName(ctx, me.data, me.workspace.Org, w.readerLanguage(ctx, caller{account: account.Identity{UserID: told.who.AccountID}}))
		if err != nil || name == "" {
			name = w.orgNamed(ctx, me)
		}
		w.tellOwn(ctx, theirs, fmt.Sprintf(words[told.line], told.by.Name(), name), w.origin()+adminAddress(theirs.workspace.ID, "orgPeople"), words["open"])
	}
	return slackapi.Result{}, err
}

// orgOwnedWords are the lines both hear, in their own direct messages: who it
// is by (%[1]s) and of which organization (%[2]s).
var orgOwnedWords = map[string]map[string]string{
	delivery.Korean: {"to": "%[1]s님이 %[2]s 조직의 소유권을 넘겨 이제 조직의 주 소유자입니다.", "from": "%[2]s 조직의 소유권을 %[1]s님에게 넘겼습니다. 이제 조직의 소유자입니다.",
		"open": "조직 멤버"},
	delivery.English: {"to": "%[1]s transferred the organization %[2]s to you: you are its primary owner now.", "from": "You transferred the organization %[2]s to %[1]s. You are one of its owners now.",
		"open": "Organization members"},
}

func (asked *question) orgOwnership() error {
	// Its primary owner's alone: nobody else is asked for a yes it refuses.
	me, to, err := asked.web.orgHeir(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	one, err := me.data.PersonByID(asked.ctx, me.workspace, to.ID)
	if err != nil {
		return found(err, "user_not_found")
	}
	if err := asked.toward(one); err != nil {
		return err
	}
	asked.add("조직 전체의 주 소유자가 되고, 지금 주 소유자는 조직의 소유자가 됩니다. 새 주 소유자만 되돌릴 수 있습니다.",
		"They become the whole organization’s primary owner, and the one there is now an owner of it. Only the new one can transfer it again.")
	return nil
}
