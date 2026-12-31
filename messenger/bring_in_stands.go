package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// How a channel shared by a link stands: asked each time someone takes it. Its
// own rows — its name, its tabs, its workflows — are few and are read; its
// canvases, lists and files are not, but by what is counted of the ones its last
// packing named (store.SharedFiles). What it goes with changes only as one of
// those does, and a packing after that names the others.

// channelStands says how a channel stands. No one on the web sees one.
func (service *Service) channelStands(ctx context.Context, by account.Identity, thing bringin.Thing) (bringin.Standing, error) {
	w, me, channel, err := service.sharable(ctx, by, thing)
	if err != nil {
		return bringin.Standing{}, err
	}
	files, err := me.data.SharedFiles(ctx, channel.PK)
	if err != nil {
		return bringin.Standing{}, err
	}
	if len(files) == 0 {
		// Never packed, or with nothing in it: what it names is read once.
		parting := w.parting(ctx, me, channel, false, func(string) string { return "" })
		if err := parting.gather(); err != nil {
			return bringin.Standing{}, err
		}
		if err := parting.keepNamed(); err != nil {
			return bringin.Standing{}, err
		}
		if files, err = me.data.SharedFiles(ctx, channel.PK); err != nil {
			return bringin.Standing{}, err
		}
	}
	reach, mark := newDigest(), newDigest()
	// Made private, archived, or left by whoever shares it, it was closed: a link
	// gives nothing it had made before that.
	reach.add(channel.Kind, channel.Archived, channel.IsMember)
	tabs, err := me.data.Tabs(ctx, channel.PK)
	if err != nil {
		return bringin.Standing{}, err
	}
	for _, tab := range tabs {
		reach.add(tab.Kind, tab.Target, tab.Had)
		tab.Icon = ""
		mark.add(tab)
	}
	marks, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return bringin.Standing{}, err
	}
	for _, one := range marks {
		reach.add(one.Type, one.Link, one.Entity, one.Parent)
		mark.add(one.ID, one.Title, one.Emoji)
	}
	own, empty, err := me.data.ChannelCanvas(ctx, channel.PK)
	if err != nil {
		return bringin.Standing{}, err
	}
	reach.add(own, empty)
	if err := w.workflowsStand(ctx, me, channel, reach, mark); err != nil {
		return bringin.Standing{}, err
	}
	for _, file := range files {
		reach.add(file.ID, file.Less, file.Had)
		mark.add(file.Changes)
	}
	// What its words and its roles are called by goes in the part too.
	mark.add(channel.Name, channel.Topic, channel.Purpose, w.callerLanguage(ctx, me), w.origins())
	standing := bringin.Standing{Reach: reach.said()}
	mark.add(standing.Reach)
	standing.Mark = mark.said()
	return standing, nil
}

// workflowsStand is what the channel's workflows do, and which of them go.
func (w *web) workflowsStand(ctx context.Context, me caller, channel store.Channel, reach, mark digest) error {
	found, err := me.data.WorkflowsAt(ctx, channel.PK)
	if err != nil {
		return err
	}
	for _, workflow := range found {
		role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
		if err != nil {
			return err
		}
		reach.add(workflow.ID, workflow.App, role == "manager" || workflow.Copyable == "everyone")
		mark.add(workflow.Title, workflow.About, workflow.Published)
	}
	for _, list := range []store.ChannelList{store.BookmarkedList, store.FeaturedList} {
		some, err := me.data.ChannelWorkflows(ctx, channel.PK, list)
		if err != nil {
			return err
		}
		for _, workflow := range some {
			mark.add(list, workflow.ID)
		}
		mark.add("")
	}
	return nil
}

// keepNamed keeps what the channel's things named as they were gathered: those
// that go, and those that don't, which may later. Gathered without its lists'
// items, what those name is not known to be gone.
func (p *parting) keepNamed() error {
	return p.me.data.Write(p.ctx, func(writer *store.Writer) error {
		return writer.KeepShared(p.channel.PK, inOrder(p.asked), !p.shape, p.web.now())
	})
}

// digest is one of all that is added to it, in its order, each told from the next.
type digest struct{ sum hash.Hash }

func newDigest() digest { return digest{sha256.New()} }

func (digest digest) add(parts ...any) {
	// Names, counts and what is kept as text: each is always written, and a sum takes all of it.
	_ = json.NewEncoder(digest.sum).Encode(parts)
}

func (digest digest) said() string { return hex.EncodeToString(digest.sum.Sum(nil)) }
