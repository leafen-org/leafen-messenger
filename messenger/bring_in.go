package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// A channel shared by a link and brought in by one (internal/bringin): who may
// share it, what goes (bring_in_pack.go), where it may go here, what of it came
// in shut and who has it run (bring_in_held.go), and how it is put away again
// (bring_in_undo.go).

// neededLeafen is the oldest Leafen that brings in a channel as this one packs it.
const neededLeafen = "1.0.2"

// BringIn is what the server is given of it.
func (service *Service) BringIn() bringin.Service {
	return bringin.Service{
		Kinds: []bringin.Kind{{ID: bringin.KindChannel, Version: channelPartVersion, Placed: true, Follows: true}},
		Offer: service.offerChannel, Stands: service.channelStands, Pack: service.packChannel,
		Places: service.channelPlaces, Look: service.lookAtChannel, Bring: service.bringChannel,
		Held: service.channelHeld, Open: service.openHeld, Close: service.closeHeld, Undo: service.undoChannel,
		Came: service.came,
	}
}

// refuse is a no with its reason, as whoever asked reads it.
func refuse(code string, why meant.Line) error { return &bringin.Refusal{Code: code, Why: why} }

// asBringRefusal is a no of the messenger's own rules as such a one; anything else is
// tried again.
func asBringRefusal(err error, why meant.Line) error {
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
		return refuse(refusal.Code, why)
	}
	return err
}

// standingAs is someone as they stand in the messenger now, by their account:
// as the work goes on, no request of theirs is there to ask.
func (w *web) standingAs(ctx context.Context, by account.Identity) (caller, error) {
	return w.people.standing(ctx, by)
}

// sharable is a channel someone may let other Leafens take: one kept here that
// they manage, where the workspace lets its files be opened by a link to anyone.
func (service *Service) sharable(ctx context.Context, by account.Identity, thing bringin.Thing) (*web, caller, store.Channel, error) {
	w, _, err := service.opened()
	if err != nil {
		return nil, caller{}, store.Channel{}, err
	}
	me, err := w.standingAs(ctx, by)
	if err != nil {
		return nil, me, store.Channel{}, asBringRefusal(err, meant.MessengerSharesNone)
	}
	channel := store.Channel{}
	for _, place := range me.places() {
		channel, err = me.data.ConversationByID(ctx, me.user.PK, place, thing.ID)
		if err == nil {
			me = me.metIn(place)
			break
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, me, channel, err
		}
	}
	if err != nil || !readable(me, channel) || channel.Kind != "public" && channel.Kind != "private" {
		return nil, me, channel, refuse("channel_not_found", meant.MessengerSharesNone)
	}
	if manages, err := w.mayManage(ctx, me, channel); err != nil {
		return nil, me, channel, err
	} else if !manages {
		return nil, me, channel, refuse("not_channel_manager", meant.MessengerSharesManagers)
	}
	if channel.Copy {
		return nil, me, channel, refuse("kept_elsewhere", meant.MessengerSharesElsewhere)
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err == nil && !set.PublicFiles {
		err = refuse("public_links_off", meant.MessengerSharesOff)
	}
	return w, me, channel, err
}

// offerChannel is what the share window shows: what would go and what stays,
// gathered as it is packed. No one on the web sees a channel.
func (service *Service) offerChannel(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool) (bringin.Offer, error) {
	w, me, channel, err := service.sharable(ctx, by, thing)
	if err == nil && public {
		err = refuse("not_public", meant.MessengerSharesNotPublic)
	}
	if err != nil {
		return bringin.Offer{}, err
	}
	numbered := map[string]string{}
	parting := w.parting(ctx, me, channel, shapeOnly, func(userID string) string {
		if numbered[userID] == "" {
			numbered[userID] = "r" + strconv.Itoa(len(numbered)+1)
		}
		return numbered[userID]
	})
	if err := parting.gather(); err != nil {
		return bringin.Offer{}, err
	}
	holds, err := parting.holds()
	if err != nil {
		return bringin.Offer{}, err
	}
	offer := bringin.Offer{Title: channel.Name, Goes: holds, Stays: parting.stayed(), Shape: len(parting.doc.Lists) > 0, Needs: channelNeeds()}
	for _, account := range parting.accounts {
		role := parting.roles[account]
		offer.Roles = append(offer.Roles, bringin.OfferedRole{Role: bringin.Role{ID: role.id, Name: role.name}, UserID: account})
	}
	return offer, nil
}

func channelNeeds() []bringin.Need { return []bringin.Need{{Service: Name}} }

// channelPlaces are the workspaces someone may make a channel in, named by
// words where some are given.
func (service *Service) channelPlaces(ctx context.Context, by account.Identity, kind, words string) ([]bringin.Place, error) {
	w, _, err := service.opened()
	if err != nil {
		return nil, err
	}
	places := []bringin.Place{}
	me, err := w.standingAs(ctx, by)
	if err != nil {
		if isRefusal(err) {
			return places, nil
		}
		return nil, err
	}
	for _, place := range me.places() {
		if words != "" && !strings.Contains(strings.ToLower(place.Name), strings.ToLower(words)) {
			continue
		}
		if err := w.mayBring(ctx, me.metIn(place), false); err != nil {
			if refusal := (*bringin.Refusal)(nil); errors.As(err, &refusal) {
				continue
			}
			return nil, err
		}
		places = append(places, bringin.Place{ID: place.ID, Name: place.Name})
	}
	return places, nil
}

// mayBring refuses someone who may make no such channel in a workspace now.
func (w *web) mayBring(ctx context.Context, me caller, private bool) error {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if self.Role == "" || self.Deactivated || strings.HasSuffix(self.Role, "_guest") {
		return refuse("restricted_action", meant.MessengerBringInCannotMake)
	}
	if private {
		return nil
	}
	return asBringRefusal(w.accountMay(ctx, me, "create_public_channel"), meant.MessengerBringInCannotMake)
}

// bringer is whoever brings a channel in, in the workspace they chose, as they
// stand now: asked again each turn.
func (w *web) bringer(ctx context.Context, by, place string, private bool) (caller, error) {
	me, err := w.standingAs(ctx, account.Identity{UserID: by})
	if err != nil {
		return me, asBringRefusal(err, meant.MessengerBringInCannotMake)
	}
	at := slices.IndexFunc(me.places(), func(one store.Workspace) bool { return one.ID == place })
	if at < 0 {
		return me, refuse("team_not_found", meant.MessengerBringInCannotMake)
	}
	me = me.metIn(me.places()[at])
	err = w.mayBring(ctx, me, private)
	// What it makes, no screen of theirs asked for.
	me.itself = true
	return me, err
}
