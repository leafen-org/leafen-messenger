package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// collect gathers what a repeat is to go through: people, channels or words
// picked for it — each written, or a value's —, the people of a user group as
// they are now, or, with no kind said, the values of steps before it. A
// channel its publisher can't see is none it gathers.
func (turn *turn) collect(ctx context.Context, step workflowdoc.Step) error {
	kind := step.Word("kind")
	given, gathered := []string{}, []any{}
	step.Input("values", &given)
	switch kind {
	case workflowdoc.User:
		turn.give(step, "items", workflowdoc.Users, asAny(turn.people(step, "values")))
		return nil
	case workflowdoc.Channel:
		ids := turn.people(step, "values")
		for _, id := range ids {
			channel, err := turn.me.data.ConversationByID(ctx, turn.me.user.PK, turn.me.workspace, id)
			if err != nil {
				return found(err, "channel_not_found")
			}
			if !channel.IsMember && channel.Kind != "public" {
				return slackapi.Refuse("channel_not_found")
			}
		}
		turn.give(step, "items", workflowdoc.Channels, asAny(ids))
		return nil
	case workflowdoc.Group:
		people := []string{}
		for _, id := range turn.people(step, "values") {
			in, err := turn.call(ctx, usergroupsUsersListMethod, map[string]any{"usergroup": id})
			if err != nil {
				return err
			}
			members, _ := in["users"].([]string)
			for _, one := range members {
				if !slices.Contains(people, one) {
					people = append(people, one)
				}
			}
		}
		turn.give(step, "items", workflowdoc.Users, asAny(people))
		return nil
	case workflowdoc.Text:
		for _, one := range given {
			if words := turn.state.Vars.Fill(one); words != "" {
				gathered = append(gathered, words)
			}
		}
		turn.give(step, "items", workflowdoc.Texts, gathered)
		return nil
	}
	for _, one := range given {
		for _, value := range turn.state.Vars.One(one).Each() {
			gathered = append(gathered, map[string]any{"type": value.Type, "is": value.Is})
		}
	}
	turn.give(step, "items", workflowdoc.Values, gathered)
	return nil
}
