package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// goByRules has a channel go by rules from now on, those it went by before
// beside them, as the log, its people and, where they show in it, a line say.
func (w *web) goByRules(ctx context.Context, me caller, channel store.Channel, before, rules store.ChannelRules) error {
	change := func(writer *store.Writer) error {
		if err := writer.SetChannelRules(channel.PK, before, rules); err != nil {
			return err
		}
		return w.audit(writer, me, "channel_posting_pref_changed", channelEntity(channel), map[string]any{"prefs": rules})
	}
	// A change says so in the channel, once for what was saved together
	// (channel_posting_permissions): who posts, answers and calls everyone, and
	// whether huddles begin; the rest goes unsaid.
	said := before
	said.Post, said.Thread, said.Huddle, said.Here, said.Channel = rules.Post, rules.Thread, rules.Huddle, rules.Here, rules.Channel
	var err error
	if was, now := jsonOf(before), jsonOf(said); was == now {
		err = me.data.Write(ctx, change)
	} else {
		_, err = w.saySet(ctx, me, channel, change, "channel_posting_permissions", "changed the channel posting permissions", map[string]string{})
	}
	if err != nil {
		return err
	}
	w.tellRules(ctx, me.data, channel)
	return nil
}
