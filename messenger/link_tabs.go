package messenger

import (
	"context"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/richtext"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Links at a conversation's top — a tab of its own, or one in a folder there —
// and the icons of the sites they lead to.

// addLinkTab puts a link at a conversation's top as a tab of its own, called as
// whoever puts it there says (label). With none it goes by its address, and each
// reader's screen calls it what they may know it by: the name of a thing of this
// server's is told to those alone who can open it.
func (w *web) addLinkTab(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) (slackapi.Result, error) {
	link, label := arg(call, "link"), arg(call, "label")
	if !richtext.Opens(link) {
		return nil, slackapi.Refuse("invalid_link")
	} else if utf8.RuneCountInString(label) > mostFolderName {
		return nil, slackapi.Refuse("name_too_long")
	}
	if err := roomAtTop(ctx, me, channel); err != nil {
		return nil, err
	}
	id, err := tabID()
	if err != nil {
		return nil, err
	}
	leaves, err := w.leavesIcon(ctx, call, link)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if id, err = addTab(writer, me, store.Tab{ID: id, Kind: fileTab, Target: link, Label: label}, cmpOr(label, link), channel, w.now()); err != nil || !leaves {
			return err
		}
		return writer.LeaveLinkIcon(channel.PK, link)
	}); err != nil {
		return nil, err
	}
	w.announceTabs(ctx, me, channel)
	w.iconsLater(ctx, me, channel)
	return slackapi.Answer(tabsAddAnswer{Tab: conversationTabAddedWire{ID: id}}), nil
}

// iconsAgain is how long a link whose icon couldn't be read is left before it is
// looked for again.
const iconsAgain = time.Hour

// iconsLater reads the icons of the sites that the links at a conversation's top
// lead to, where nobody did yet — of one just put there, and of those kept from
// before icons were —, after what asked is answered: under the rules a message's
// previews are read by (linksPreview), as a read of the caller's. Its people's
// screens then read its top anew.
func (w *web) iconsLater(asked context.Context, me caller, channel store.Channel) {
	read, reader := w.service.linkPreviews(), me.linksReader()
	if read == nil {
		return
	}
	unread, err := me.data.LinksUnread(asked, channel.PK)
	if err != nil {
		return
	}
	links := []string{}
	for _, link := range unread {
		// One at a time for each: who opens it as it is read reads it no second time.
		at, was := w.iconsAsked.Swap(iconAt{channel.PK, link}, w.now())
		if last, _ := at.(time.Time); was && w.now().Sub(last) < iconsAgain {
			w.iconsAsked.Store(iconAt{channel.PK, link}, last)
			continue
		}
		links = append(links, link)
	}
	if len(links) == 0 {
		return
	}
	guard.Go("links' icons read", func() {
		ctx, cancel := context.WithTimeout(servicelinks.CarryCameAt(context.Background(), asked), 2*time.Minute)
		defer cancel()
		blocked, err := w.previewsBlocked(ctx, me, &channel)
		if err != nil {
			return
		}
		page := w.previews.reading(w.now, func(ctx context.Context, link string) (LinkPreview, error) { return read(ctx, reader, link) })
		icons, shown := map[string]string{}, false
		for _, link := range links {
			if w.unread(ctx, blocked, link) {
				continue
			}
			if preview, err := page(ctx, link); err == nil {
				icons[link], shown = preview.IconURL, shown || preview.IconURL != ""
			}
		}
		if len(icons) == 0 {
			return
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			for link, icon := range icons {
				if err := writer.KeepLinkIcon(channel.PK, link, icon); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return
		}
		for link := range icons {
			w.iconsAsked.Delete(iconAt{channel.PK, link})
		}
		if shown {
			w.bookmarksChanged(ctx, me, channel)
		}
	})
}

// iconAt is a link at the top of a conversation.
type iconAt struct {
	conversation int64
	link         string
}

// iconOf is where the icon is of the site a bookmark leads to; nil for none known.
func iconOf(one store.Bookmark) *string {
	if one.Icon == "" {
		return nil
	}
	return &one.Icon
}
