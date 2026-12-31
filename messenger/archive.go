package messenger

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

func (w *web) registerArchive(api *slackapi.API) {
	api.Handle(conversationsArchiveMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsArchive})
	api.Handle(conversationsStartOverMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsStartOver})
	api.Handle(conversationsUnarchiveMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsUnarchive})
	w.registerChannelPrivacy(api)
}

// conversationsArchive archives a channel for everyone: anyone in it but a
// guest may (the workspace's setting as it comes), or who manages it alone by
// its rules, never the workspace's general channel; it says so in the channel, nothing more can be posted there,
// it leaves everyone's sidebar, and its people hear of it.
func (w *web) conversationsArchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, true)
}

// conversationsUnarchive brings an archived channel back, its people as
// they were; anyone in it but a guest may.
func (w *web) conversationsUnarchive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setArchived(ctx, call, false)
}

func (w *web) setArchived(ctx context.Context, call *slackapi.Call, archive bool) (slackapi.Result, error) {
	me, channel, err := w.archivable(ctx, call, archive)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.archiveChannel(ctx, me, channel, archive)
}

// archivable is the channel a call archives or brings back; a refusal where
// it can't.
func (w *web) archivable(ctx context.Context, call *slackapi.Call, archive bool) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return me, channel, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		err = slackapi.Refuse("method_not_supported_for_channel_type")
	case archive && channel.General:
		err = slackapi.Refuse("cant_archive_general")
	case archive && channel.Archived:
		err = slackapi.Refuse("already_archived")
	case !archive && !channel.Archived:
		err = slackapi.Refuse("not_archived")
	case !channel.IsMember:
		err = slackapi.Refuse("not_in_channel")
	case !archive:
		err = mayComeBack(channel)
	default:
		err = w.refuseAct(ctx, me, channel, "can_archive")
	}
	return me, channel, err
}

// mayComeBack refuses to bring back a copy of another server's channel that is
// archived by more than someone here: as its sharing ended, frozen, never
// brought back here, or by its keeper, which alone brings it back.
func mayComeBack(channel store.Channel) error {
	switch {
	case channel.Frozen:
		return slackapi.Refuse("channel_frozen")
	case channel.ArchivedThere != "":
		return slackapi.Refuse("archived_by_its_keeper")
	}
	return nil
}

// archiveChannel archives a channel or brings it back, and tells whoever
// sees it.
func (w *web) archiveChannel(ctx context.Context, me caller, channel store.Channel, archive bool) error {
	return w.archiveBy(ctx, me, channel, archive, "", false)
}

// freezeCopy ends the sharing of a copy of another server's channel here —
// its host took this server off it, or one of the two organizations
// disconnected — and archives it, frozen: never brought back here. Its line
// names the organization that did it, or whoever here did.
func (w *web) freezeCopy(ctx context.Context, me caller, channel store.Channel, organization string) error {
	host, err := me.data.HostOf(ctx, channel.PK)
	if err != nil {
		return err
	}
	// One that only waited on its host's approval was never shared here.
	team, shared, err := me.data.CopyShared(ctx, channel.PK)
	if err != nil {
		return err
	}
	// Ended and archived together: one no more shared here is never left open.
	one := w.archiving(me, channel, true, organization, true)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.EndCopy(channel.PK, w.now()); err != nil {
			return err
		}
		if err := auditShared(writer, me, channel.PK, "external_shared_channel_disconnected", host, nil, w.now()); err != nil || channel.Archived {
			return err
		}
		return w.keepSet(writer, me, &one)
	}); err != nil {
		return err
	}
	// Files of people here still only at the host are asked for at once.
	w.own.look()
	if !channel.Archived {
		if err := w.tellArchived(ctx, me, one, true, true); err != nil || !shared {
			return err
		}
	}
	// One archived here before is frozen now: screens on it read it again.
	w.tellUnshared(ctx, me.data, channel, team, false)
	return nil
}

// endedLine says whether a message is the line of a conversation archived as its
// sharing ended.
func endedLine(message store.Stored) bool {
	fields := struct{ Frozen string }{}
	return message.Subtype == "channel_archive" && json.Unmarshal([]byte(message.Metadata), &fields) == nil && fields.Frozen != ""
}

// archiveBy is archiveChannel by whom its line names: someone here, or
// another server's organization by its name; freezing, as its sharing ended:
// a copy's, or that of a direct message kept here.
func (w *web) archiveBy(ctx context.Context, me caller, channel store.Channel, archive bool, organization string, freezing bool) error {
	if !archive {
		if err := mayComeBack(channel); err != nil {
			return err
		}
	}
	one := w.archiving(me, channel, archive, organization, freezing)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return w.keepSet(writer, me, &one) }); err != nil {
		return err
	}
	return w.tellArchived(ctx, me, one, archive, freezing)
}

// archiving is a channel archived or brought back, with the line that says so.
func (w *web) archiving(me caller, channel store.Channel, archive bool, organization string, freezing bool) saidSet {
	one := saidSet{channel: channel, subtype: "channel_archive", text: "archived the channel", fields: map[string]string{}}
	if !archive {
		one.subtype, one.text = "channel_unarchive", "un-archived the channel"
	}
	// Its line says so: it is no more to be brought back.
	if archive && freezing {
		one.fields["frozen"] = "1"
	}
	if organization != "" {
		one.fields["username"] = organization
	}
	one.change = func(writer *store.Writer) error {
		if err := writer.SetArchived(channel.PK, archive, w.now()); err != nil {
			return err
		}
		// A copy brought back here, still shared, heard nothing of its host
		// while archived: what was said meanwhile comes, as when it is shared
		// again.
		if !archive && channel.Copy {
			if err := writer.Fill(channel.PK); err != nil {
				return err
			}
		}
		if !isChannel(channel.Kind) {
			return nil
		}
		details := map[string]any{}
		if organization != "" {
			details["organization_name"] = organization
		}
		return w.audit(writer, me, one.subtype, channelEntity(channel), details)
	}
	return one
}

// tellArchived tells whoever sees a channel that it is archived, or back.
func (w *web) tellArchived(ctx context.Context, me caller, one saidSet, archive, freezing bool) error {
	if _, err := w.tellSet(ctx, me, one); err != nil {
		return err
	}
	said := realtime.Event{"type": archiveEvent(one.channel, archive), "channel": one.channel.ID, "user": me.user.ID}
	if archive && freezing {
		said["is_frozen"] = true
	}
	w.tellChannel(ctx, me, one.channel, said)
	if !archive && one.channel.Copy {
		w.federation.fill(one.channel.PK)
	}
	return nil
}
