package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// adminChannels are channels as the admin methods list them, each with what the
// channel management counts of it.
func (w *web) adminChannels(ctx context.Context, me caller, channels []store.Channel) ([]adminChannelWire, error) {
	keys := make([]int64, 0, len(channels))
	for _, channel := range channels {
		keys = append(keys, channel.PK)
	}
	counts, err := me.data.CountsOfChannels(ctx, keys)
	if err != nil {
		return nil, err
	}
	objects := []adminChannelWire{}
	// Whether the administrator reading them makes one of a kind the other: it
	// goes by the kind alone, asked once for each.
	turns := map[string]bool{}
	for _, channel := range channels {
		if _, asked := turns[channel.Kind]; !asked {
			if turns[channel.Kind], err = w.mayChangePrivacy(ctx, me, channel); err != nil {
				return nil, err
			}
		}
		object := adminChannel(channel, counts[channel.PK])
		object.CanChangePrivacy = turns[channel.Kind]
		objects = append(objects, object)
	}
	return objects, nil
}

// adminChannel is a channel as these methods list it.
func adminChannel(channel store.Channel, counts store.ChannelCounts) adminChannelWire {
	// Beyond the Web API's own fields, what the channel management shows of
	// each: those from other servers and their servers, managers, canvases,
	// lists.
	return adminChannelWire{ExternalUserCount: counts.Outside, ExternalServerNames: filled(counts.Servers), ChannelManagerCount: counts.Managers,
		CanvasCount: counts.Canvases, ListCount: counts.Lists,
		ID: channel.ID, Name: channel.Name, Purpose: channel.Purpose, Topic: channel.Topic, MemberCount: channel.Members, Created: channel.CreatedAt, CreatorID: channel.Creator,
		IsPrivate: channel.Kind == "private", IsArchived: channel.Archived, IsGeneral: channel.General, IsMember: channel.IsMember, LastActivityTS: channel.Latest / 1_000_000,
		IsExtShared: channel.ExtShared, NobodyMoreByHost: channel.NobodyMore && !channel.Frozen,
		IsOrgShared: channel.OrgWide || len(channel.Workspaces) > 1, InternalTeamIDs: filled(channel.Workspaces), IsOrgWide: channel.OrgWide}
}
