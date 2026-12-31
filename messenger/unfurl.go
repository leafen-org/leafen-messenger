package messenger

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// LinkPreview is what the server read of a public page for its preview: the
// address it ended at, its title, description, site name, icon and picture.
type LinkPreview struct {
	URL, Title, Description, SiteName, IconURL, ImageURL string
}

// LinkPreviews reads a public page's preview for a person (their account),
// under the server's rules for reaching outside addresses — public ones
// only, within its size and time limits, a person's reads at a time.
type LinkPreviews func(ctx context.Context, userID, link string) (LinkPreview, error)

// UseLinkPreviews hands the messenger the server's way of reading a page's
// preview; until it does, links show no preview.
func (service *Service) UseLinkPreviews(read LinkPreviews) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.previews = read
}

func (service *Service) linkPreviews() LinkPreviews {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.previews
}

// maxUnfurls is how many of a message's links get a preview.
const maxUnfurls = 5

var linkInText = regexp.MustCompile(`<(https?://[^|>\s]+)(?:\|[^>]*)?>`)

// messageLinks are a message's web links in order, each once, the first
// few: its rich text's link elements, then the <links> of its text.
func messageLinks(text, blocks string) []string {
	found := []string{}
	add := func(link string) {
		if len(found) < maxUnfurls && (strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://")) && !slices.Contains(found, link) {
			found = append(found, link)
		}
	}
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, child := range value {
				walk(child)
			}
		case map[string]any:
			if value["type"] == "link" {
				if link, ok := value["url"].(string); ok {
					add(link)
				}
			}
			walk(value["elements"])
		}
	}
	var parsed any
	if blocks != "" && json.Unmarshal([]byte(blocks), &parsed) == nil {
		walk(parsed)
	}
	for _, match := range linkInText.FindAllStringSubmatch(text, -1) {
		add(match[1])
	}
	return found
}

// withoutCards are the links in a message's rich text whose card its writer took
// away as they wrote it (card: false): their pages aren't read, and nothing an app
// says of them is shown.
func withoutCards(blocks string) map[string]bool {
	without := map[string]bool{}
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, child := range value {
				walk(child)
			}
		case map[string]any:
			if link, ok := value["url"].(string); ok && value["type"] == "link" && value["card"] == false {
				without[link] = true
			}
			walk(value["elements"])
		}
	}
	var parsed any
	if strings.Contains(blocks, `"card"`) && json.Unmarshal([]byte(blocks), &parsed) == nil {
		walk(parsed)
	}
	return without
}

// unfurlLater reads a message's link previews after it is posted or edited: the
// message goes first, the previews then join it as the Web API's unfurl
// attachments and its people hear it changed. An edit that took a link out
// takes its preview away at once. asked is the request's context, whose address
// is the server's own (servicelinks.CameAt).
func (w *web) unfurlLater(asked context.Context, me caller, channel store.Channel, ts int64, text, blocks string, edited bool) {
	read, reader := w.service.linkPreviews(), me.linksReader()
	links := messageLinks(text, blocks)
	if len(links) > 0 && !edited {
		guard.Go("links shared told", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if posted, err := me.data.Message(ctx, channel.PK, ts); err == nil {
				w.linksShared(ctx, me, channel, ts, posted.ThreadTS, links)
			}
		})
	}
	if !edited && (read == nil || len(links) == 0) {
		return
	}
	pages, without := []string{}, withoutCards(blocks)
	for _, link := range links {
		if !without[link] && !without[unescaped.Replace(link)] {
			pages = append(pages, link)
		}
	}
	guard.Go("links previewed", func() {
		ctx, cancel := context.WithTimeout(servicelinks.CarryCameAt(context.Background(), asked), 30*time.Second)
		defer cancel()
		if edited {
			w.putPreviews(ctx, me, channel, ts, nil)
		}
		if read == nil || len(pages) == 0 {
			return
		}
		w.unfurl(ctx, me, channel, ts, pages, w.previews.reading(w.now, func(ctx context.Context, link string) (LinkPreview, error) { return read(ctx, reader, link) }))
	})
}

// linksReader is whose reads the links of what someone says count with: their
// account's, a few at a time; another server's people, who have none here,
// read together as their server.
func (me caller) linksReader() string {
	if me.remote != "" {
		return me.remote
	}
	return me.account.UserID
}

// itsLink says whether a link names a thing of the messenger's here — a
// message, a canvas, a list —, which the screens draw for each reader.
func (w *web) itsLink(ctx context.Context, link string) bool {
	if path, ours := w.service.serviceLinks().Here(ctx, link); ours && strings.HasPrefix(path, Prefix) {
		return true
	}
	origin := w.origin()
	return origin != "" && strings.HasPrefix(link, origin+Prefix)
}

// unread says whether no page is read of a link for all: a thing of the server's
// own services shows each reader its card as its service lets them (links.go),
// one of the messenger's own is drawn for them, and a website the workspace
// blocked shows nothing.
func (w *web) unread(ctx context.Context, blocked settings, link string) bool {
	return w.service.ownLink(ctx, link) || w.itsLink(ctx, link) || blocked.previewBlocked(link)
}

// previewsBlocked are the websites no previews are shown of in a conversation,
// nil for one not said: all that any of the caller's workspaces it is in blocked.
func (w *web) previewsBlocked(ctx context.Context, me caller, channel *store.Channel) (settings, error) {
	together, places := settings{}, me.heldBy(nil)
	if channel != nil {
		var err error
		if places, err = channelHolds(ctx, me, *channel); err != nil {
			return together, err
		}
	}
	for _, place := range places {
		set, err := settingsOf(ctx, me.data, place)
		if err != nil {
			return together, err
		}
		together.BlockedPreviews = append(together.BlockedPreviews, set.BlockedPreviews...)
	}
	return together, nil
}

// hasCard says whether a message shows a card of the page: not of one that says
// nothing of itself, nor of one with neither a picture nor an icon (a title the
// server always gives, a first paragraph standing in for a description).
func (preview LinkPreview) hasCard() bool {
	return (preview.Title != "" || preview.Description != "") && (preview.ImageURL != "" || preview.IconURL != "")
}

// siteOf is what a page's website is called: as it calls itself, or its address.
func (preview LinkPreview) siteOf(link string) string {
	parsed, err := url.Parse(link)
	if preview.SiteName != "" || err != nil {
		return preview.SiteName
	}
	return strings.TrimPrefix(parsed.Hostname(), "www.")
}

func (w *web) unfurl(ctx context.Context, me caller, channel store.Channel, ts int64, links []string, read func(context.Context, string) (LinkPreview, error)) {
	cards := map[string]map[string]any{}
	blocked, err := w.previewsBlocked(ctx, me, &channel)
	if err != nil {
		return
	}
	for _, link := range links {
		if w.unread(ctx, blocked, link) {
			continue
		}
		// One that couldn't be read now leaves the preview the message has.
		preview, err := read(ctx, link)
		if err != nil || !preview.hasCard() {
			continue
		}
		cards[link] = unfurlAttachment(link, preview)
	}
	if len(cards) > 0 {
		w.putPreviews(ctx, me, channel, ts, cards)
	}
}

// putPreviews puts previews just read on a message as it is now: of the
// links it still has, in their order, each with the card just read or the
// one it had, but for those someone took off. What was read for words the
// message no longer says is let go.
func (w *web) putPreviews(ctx context.Context, me caller, channel store.Channel, ts int64, cards map[string]map[string]any) {
	var before store.Stored
	changed := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if before, err = me.data.Message(ctx, channel.PK, ts); err != nil || before.Deleted {
			return err
		}
		removed, err := me.data.RemovedUnfurls(ctx, channel.PK, ts)
		if err != nil {
			return err
		}
		had, without := unfurlsOf(before.Attachments), withoutCards(before.Blocks)
		shown, kept := []map[string]any{}, []store.Unfurl{}
		for _, link := range messageLinks(before.Text, before.Blocks) {
			card, fresh := cards[link]
			// What the link's own app says of it stays over what its page
			// says.
			if !fresh || had[link]["is_app_unfurl"] == true && card["is_app_unfurl"] != true {
				card, fresh = had[link], false
			}
			if card == nil || removed[link] || without[link] {
				continue
			}
			shown = append(shown, card)
			if fresh {
				result, err := json.Marshal(card)
				if err != nil {
					return err
				}
				kept = append(kept, store.Unfurl{URL: link, Result: string(result)})
			}
		}
		merged := withUnfurls(before.Attachments, shown)
		if changed = merged != before.Attachments; !changed {
			return nil
		}
		if len(kept) > 0 {
			if err := writer.KeepUnfurls(channel.PK, ts, kept, w.now()); err != nil {
				return err
			}
		}
		return writer.SetAttachments(channel.PK, ts, merged)
	}); err != nil || !changed {
		return
	}
	if after, err := me.data.Message(ctx, channel.PK, ts); err == nil {
		w.announceChanged(ctx, me, channel, before, after)
	}
}

// unfurlsOf are the previews a message has, by their links.
func unfurlsOf(attachments string) map[string]map[string]any {
	had := map[string]map[string]any{}
	var list []map[string]any
	if attachments != "" && json.Unmarshal([]byte(attachments), &list) == nil {
		for _, one := range list {
			if link, ok := one["from_url"].(string); ok {
				had[link] = one
			}
		}
	}
	return had
}

// unfurlAttachment is a link's preview as the Web API's unfurl attachment.
func unfurlAttachment(link string, preview LinkPreview) map[string]any {
	site, target := preview.siteOf(link), preview.URL
	if target == "" {
		target = link
	}
	card := map[string]any{"from_url": link, "original_url": link, "fallback": site + ": " + preview.Title,
		"title": preview.Title, "title_link": target, "text": preview.Description, "service_name": site}
	if preview.IconURL != "" {
		card["service_icon"] = preview.IconURL
	}
	if preview.ImageURL != "" {
		card["thumb_url"] = preview.ImageURL
	}
	return card
}

// withUnfurls is a message's attachments with its previews put in place of
// those it had (a forward's original kept first), each numbered.
func withUnfurls(attachments string, cards []map[string]any) string {
	kept := []map[string]any{}
	if attachments != "" {
		var old []map[string]any
		if json.Unmarshal([]byte(attachments), &old) == nil {
			for _, one := range old {
				if _, unfurl := one["from_url"]; !unfurl {
					kept = append(kept, one)
				}
			}
		}
	}
	all := append(kept, cards...)
	if len(all) == 0 {
		return ""
	}
	for i, one := range all {
		one["id"] = i + 1
	}
	out, err := json.Marshal(all)
	if err != nil {
		return attachments
	}
	return string(out)
}

// announceChanged tells a conversation's people a message changed, as
// chat.update does.
func (w *web) announceChanged(ctx context.Context, me caller, channel store.Channel, before, after store.Stored) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{after, before}))
	if err != nil {
		return
	}
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return
	}
	now, was := messageRecord(after, people, me.workspace.ID), messageRecord(before, people, me.workspace.ID)
	w.filesChanged(ctx, after, before, &now, &was, people)
	w.live.Send(accounts, me.telling(messageChanged(channel, now, &was, store.TS(w.now().UnixMicro()))))
}

// chatDeleteAttachment removes a link's preview from a message (the messenger's
// own; attachment is its number): its writer alone may, and an edit does not
// bring it back.
func (w *web) chatDeleteAttachment(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if message.User != me.user.PK {
		return nil, slackapi.Refuse("cant_update_message")
	}
	// The card of a message it links to, named by the link (chat_infos.go).
	if link := arg(call, "link"); link != "" {
		return slackapi.Result{}, w.takeCardAway(ctx, me, channel, message, link)
	}
	// Its website's previews blocked too, by an administrator, or this link's
	// alone (block=link).
	alone := arg(call, "block") == "link"
	block := alone || flag(call, "block")
	// Theirs to block where it stands: the channel's workspace's.
	there := me
	if block {
		role := ""
		if there, role, err = asIn(ctx, me, channel); err != nil {
			return nil, err
		} else if !isAdmin(role) {
			return nil, slackapi.Refuse("not_an_admin")
		}
	}
	id, err := strconv.Atoi(arg(call, "attachment"))
	var all []map[string]any
	if err != nil || message.Attachments == "" || json.Unmarshal([]byte(message.Attachments), &all) != nil {
		return nil, slackapi.Refuse("attachment_not_found")
	}
	link := ""
	left := []map[string]any{}
	for _, one := range all {
		number, _ := one["id"].(float64)
		if from, ok := one["from_url"].(string); ok && int(number) == id {
			link = from
			continue
		}
		left = append(left, one)
	}
	if link == "" {
		return nil, slackapi.Refuse("attachment_not_found")
	}
	remaining := ""
	if len(left) > 0 {
		out, err := json.Marshal(left)
		if err != nil {
			return nil, err
		}
		remaining = string(out)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.RemoveUnfurl(channel.PK, message.TS, link, w.now()); err != nil {
			return err
		}
		return writer.SetAttachments(channel.PK, message.TS, remaining)
	}); err != nil {
		return nil, err
	}
	if after, err := me.data.Message(ctx, channel.PK, message.TS); err == nil {
		w.announceChanged(ctx, me, channel, message, after)
	}
	if block {
		if err := w.blockPreviews(ctx, there, link, alone); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{}, nil
}
