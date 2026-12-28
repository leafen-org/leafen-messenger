package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A channel archived or brought back by the server that keeps it is so in every
// copy, by the line that says it: any server tells that line, one of before
// too. A copy archived by its keeper goes on hearing it, so that it has all
// that was said as it comes back, and only its keeper brings it back.

// archived has a copy archived, or back, as the line of its host says; false
// where it stays as it is here.
func (said hostSays) archived(writer *store.Writer, subtype string) (bool, error) {
	// A server that gave way to this one keeps nothing of it.
	if said.as != "" {
		return false, nil
	}
	return writer.KeeperArchived(said.channel.PK, subtype == "channel_archive", said.web.now())
}

// archivedToo notes what the host of a copy archived here says of its own
// archiving: the copy stays put away, but comes back once neither has it so.
func (said hostSays) archivedToo(ctx context.Context, event realtime.Event) error {
	subtype := mcpArg(event, "subtype")
	if said.channel.Frozen || mcpArg(event, "type") != "message" || subtype != "channel_archive" && subtype != "channel_unarchive" {
		return nil
	}
	return said.data.Write(ctx, func(writer *store.Writer) error {
		_, err := said.archived(writer, subtype)
		return err
	})
}

// tellArchivedThere has the screens of a copy's people show it archived by its
// host, or back.
func (w *web) tellArchivedThere(ctx context.Context, me caller, channel store.Channel, by string, archive bool) {
	event := realtime.Event{"type": archiveEvent(channel, archive), "channel": channel.ID}
	if by != "" {
		event["user"] = by
	}
	if archive {
		event["is_archived_by_host"] = true
	}
	w.tellChannel(ctx, me, channel, event)
}

// archiveEvent is the event of a conversation archived or brought back.
func archiveEvent(channel store.Channel, archive bool) string {
	kind := "channel"
	if channel.Kind == "private" {
		kind = "group"
	}
	if archive {
		return kind + "_archive"
	}
	return kind + "_unarchive"
}

// foundArchived has a copy archived whose host refuses what is done in it as
// archived there: one that said so before copies were archived with it.
func (w *web) foundArchived(ctx context.Context, me caller, channel store.Channel) {
	if last, err := me.data.LastArchiveLine(ctx, channel.PK); err != nil || last != "channel_archive" {
		return
	}
	turned := false
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		turned, err = writer.KeeperArchived(channel.PK, true, w.now())
		return err
	})
	guard.Failed("a copy archived at its keeper", err)
	if turned {
		w.tellArchivedThere(ctx, me, channel, "", true)
	}
}
