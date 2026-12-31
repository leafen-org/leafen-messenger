package messenger

// Channel managers, as Slack's admin.roles methods have them with the
// channel manager's role: made and unmade by those who may manage a
// channel's people, and listed with when each was made one.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// channelManagerRole is the Web API's role ID for a channel manager.
const channelManagerRole = "Rl0A"

func (w *web) registerChannelRoles(api *slackapi.API) {
	api.Handle(adminRolesAddAssignmentsMethod, changing(w.rolesAssign(true)))
	api.Handle(adminRolesRemoveAssignmentsMethod, changing(w.rolesAssign(false)))
	api.Handle(adminRolesListAssignmentsMethod, reading(w.rolesList))
}

// rolesAssign makes channel managers (add) or unmakes them, as Slack's
// admin.roles methods with the channel manager's role: of channels the
// caller may manage, people who are in them.
func (w *web) rolesAssign(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		copied := false
		if arg(call, "role_id") != channelManagerRole {
			return nil, slackapi.Refuse("invalid_role")
		}
		var channels []store.Channel
		for _, id := range strings.Split(arg(call, "entity_ids"), ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) || (err == nil && channel.Kind != "public" && channel.Kind != "private") {
				return nil, slackapi.Refuse("invalid_entity_id")
			} else if err != nil {
				return nil, err
			}
			if may, err := w.mayManage(ctx, me, channel); err != nil {
				return nil, err
			} else if !may {
				return nil, slackapi.Refuse("not_allowed")
			}
			if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
				copied = true
			}
			channels = append(channels, channel)
		}
		var users []store.Person
		for _, id := range strings.Split(arg(call, "user_ids"), ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			person, err := me.data.PersonByID(ctx, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				return nil, slackapi.Refuse("invalid_user_id")
			} else if err != nil {
				return nil, err
			}
			// The server that keeps a channel says what those of another
			// organization may do in it: made a manager of the copy here, they
			// would be none there.
			if add && copied && person.Kind == "remote" {
				return nil, slackapi.Refuse("channel_kept_elsewhere")
			}
			users = append(users, person)
		}
		if len(channels) == 0 || len(users) == 0 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		rejected := []roleRejectionWire{}
		type making struct {
			account string
			event   channelManagerMadeEventWire
		}
		var made []making
		changed := false
		err = me.data.Write(ctx, func(writer *store.Writer) error {
			for _, channel := range channels {
				for _, person := range users {
					in, err := writer.IsMember(channel.PK, person.PK)
					if err != nil {
						return err
					}
					if !in {
						rejected = append(rejected, roleRejectionWire{ID: person.ID, Error: "user_not_in_channel"})
						continue
					}
					was, err := writer.IsManager(channel.PK, person.PK)
					if err != nil {
						return err
					}
					changed = changed || was != add
					if err := setManager(writer, me, channel, person.PK, add, w.now()); err != nil {
						return err
					}
					if add && !was && person.AccountID != "" && person.PK != me.user.PK {
						made = append(made, making{person.AccountID, channelManagerMadeEventWire{Type: channelManagerMadeEvent, Channel: channel.ID, User: me.user.ID}})
					}
				}
			}
			if len(rejected) > 0 && !changed {
				return slackapi.Refuse("failed_for_some_users")
			}
			return nil
		})
		if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
			return slackapi.Answer(rolesRejectedAnswer{RejectedUsers: rejected}), err
		} else if err != nil {
			return nil, err
		}
		for _, channel := range channels {
			w.tellRules(ctx, me.data, channel)
		}
		for _, one := range made {
			w.live.Send([]string{one.account}, realtime.Event(slackapi.Fields(one.event)))
		}
		if len(rejected) > 0 {
			return slackapi.Answer(rolesRejectedAnswer{RejectedUsers: rejected}), slackapi.Refuse("failed_for_some_users")
		}
		return slackapi.Result{}, nil
	}
}

// rolesList is Slack's admin.roles.listAssignments: who holds the channel
// manager's role in which channels of the workspaces the caller looks after
// (entity_ids, when given), the latest made first (sort_dir asc for the earliest), a page at a
// time. It is the one role the messenger gives this way; asked only of
// others (role_ids), it lists none.
func (w *web) rolesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	answer := roleAssignmentsAnswer{RoleAssignments: []roleAssignmentWire{}}
	if roles := listed(call, "role_ids"); len(roles) > 0 && !slices.Contains(roles, channelManagerRole) {
		return slackapi.Answer(answer), nil
	}
	after, start := store.ManagerAssignment{}, true
	if cursor := arg(call, "cursor"); cursor != "" {
		parts := strings.Split(cursor, "|")
		if len(parts) != 3 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		for at, into := range []*int64{&after.Since, &after.Place[0], &after.Place[1]} {
			if *into, err = strconv.ParseInt(parts[at], 10, 64); err != nil {
				return nil, slackapi.Refuse("invalid_cursor")
			}
		}
		start = false
	}
	limit := more(call, 200)
	places, err := searchedIn(ctx, me, nil)
	if err != nil {
		return nil, err
	}
	found, err := me.data.ManagerAssignments(ctx, me.workspace.Org, listed(call, "entity_ids"), places, arg(call, "sort_dir") == "asc", after, start, limit+1)
	if err != nil {
		return nil, err
	}
	if len(found) > limit {
		last := found[limit-1]
		found = found[:limit]
		answer.ResponseMetadata.NextCursor = fmt.Sprintf("%d|%d|%d", last.Since, last.Place[0], last.Place[1])
	}
	for _, one := range found {
		answer.RoleAssignments = append(answer.RoleAssignments, roleAssignmentWire{RoleID: channelManagerRole, EntityID: one.Channel, UserID: one.User, DateCreate: one.Since})
	}
	return slackapi.Answer(answer), nil
}
