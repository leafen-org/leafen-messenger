package messenger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/store"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// broughtRef is what finds a channel that came in again, and all that came with it.
type broughtRef struct {
	Workspace string   `json:"workspace"`
	Channel   string   `json:"channel"`
	Files     []string `json:"files,omitempty"`
	Workflows []string `json:"workflows,omitempty"`
}

// last makes the channel, puts at its top what stood there, keeps its workflows
// as drafts nothing starts, and has all of it seen: in one write.
func (a *arriving) last() (*bringin.Brought, error) {
	channel := a.part.channel
	id := channelIDComing(a.of.ID, a.of.Part.N)
	ref := broughtRef{Workspace: a.me.workspace.ID, Channel: id}
	for _, name := range a.part.allNames() {
		if !slices.Contains(a.state.Out, name) {
			ref.Files = append(ref.Files, a.id(name))
		}
	}
	for _, one := range channel.Workflows {
		ref.Workflows = append(ref.Workflows, workflowIDComing(a.of.ID, a.of.Part.N, one.Name))
	}
	kept, err := json.Marshal(ref)
	if err != nil {
		return nil, err
	}
	brought := &bringin.Brought{N: a.of.Part.N, Kind: bringin.KindChannel, Opens: Prefix + "client/" + a.me.workspace.ID + "/" + id, Ref: kept}
	there, err := a.madeBefore(id)
	if err != nil {
		return nil, err
	}
	flows, err := a.flows()
	if err != nil {
		return nil, err
	}
	if there {
		// Made as this turn was taken before: what it said then is said again.
		made, err := a.me.data.ConversationByID(a.ctx, a.me.user.PK, a.me.workspace, id)
		if err != nil {
			return nil, err
		}
		a.renamed(made.Name)
		brought.LeftOut = a.state.Left
		return brought, a.failed
	}
	one, err := a.making(id)
	if err != nil {
		return nil, err
	}
	if a.failed != nil {
		return nil, a.failed
	}
	if err := a.me.data.Write(a.ctx, func(writer *store.Writer) error { return a.keep(writer, &one, flows) }); err != nil {
		return nil, err
	}
	if _, err := a.web.tellMade(a.ctx, a.me, one); err != nil && !isRefusal(err) {
		return nil, err
	}
	for _, list := range channel.Lists {
		if !slices.Contains(a.state.Out, list.Name) {
			a.web.lists.settleSoon(a.id(list.Name))
		}
	}
	a.web.announceWorkflows(a.ctx, a.me)
	brought.LeftOut = a.state.Left
	return brought, nil
}

func (part *openPart) allNames() []string {
	names := []string{}
	for _, one := range part.channel.Files {
		names = append(names, one.Name)
	}
	for _, one := range part.channel.Canvases {
		names = append(names, one.Name)
	}
	for _, one := range part.channel.Lists {
		names = append(names, one.Name)
	}
	return names
}

func (a *arriving) madeBefore(id string) (bool, error) {
	there := false
	err := a.me.data.Write(a.ctx, func(writer *store.Writer) error {
		_, err := writer.ConversationThere(id)
		if there = err == nil; errors.Is(err, store.ErrNotFound) {
			err = nil
		}
		return err
	})
	return there, err
}

// making is the channel to make: by its name, or by one after it where the
// workspace has one of that name.
func (a *arriving) making(id string) (making, error) {
	channel := a.part.channel
	one := making{id: id, place: a.me.workspace, kind: "public"}
	if channel.Private {
		one.kind = "private"
	}
	name := []rune(strings.Join(strings.Fields(strings.ToLower(channel.Name)), "-"))
	name = slices.DeleteFunc(name, func(letter rune) bool { return !channelNameRule.MatchString(string(letter)) })
	if name = name[:min(len(name), mostChannelName)]; len(name) == 0 {
		name = []rune("channel")
	}
	for at := 1; ; at++ {
		end := ""
		if at > 1 {
			end = "-" + strconv.Itoa(at)
		}
		one.name = string(name[:min(len(name), mostChannelName-len(end))]) + end
		taken, err := a.me.data.NameTakenIn(a.ctx, a.me.workspace.Org, one.name, []string{a.me.workspace.ID}, 0)
		if err != nil {
			return one, err
		}
		if !taken {
			break
		}
	}
	a.renamed(one.name)
	one.about = cutTo(a.text(channel.Purpose), maxTopic)
	return one, nil
}

// renamed says that the channel goes by another name here.
func (a *arriving) renamed(name string) {
	if name != a.part.channel.Name {
		a.leave("channel", plainName(a.part.channel.Name), meant.MessengerBringInRenamed(meant.Name("#"+name)))
	}
}

// flow is a workflow as it comes in.
type flow struct {
	workflow        store.Workflow
	inTab, featured bool
}

// flows are the workflows, as their builder has them before they are published.
func (a *arriving) flows() ([]flow, error) {
	flows := []flow{}
	for _, one := range a.part.channel.Workflows {
		does, left := a.workflow(one.Does, a.me.user.ID)
		text, err := json.Marshal(does)
		if err != nil {
			return nil, err
		}
		title := cutTo(strings.TrimSpace(meant.OneLine(a.text(one.Title), workflowdoc.MostTitle)), workflowdoc.MostTitle)
		if title == "" {
			title = plainName(a.part.channel.Name)
		}
		if len(text) > 1<<20 {
			a.leave("workflows", title, meant.MessengerBringInUnreadable)
			continue
		}
		if left > 0 {
			a.leave("workflows", title, meant.MessengerBringInAppSteps)
		}
		workflow := store.Workflow{ID: workflowIDComing(a.of.ID, a.of.Part.N, one.Name), Org: a.me.workspace.Org, Workspace: a.me.workspace.ID,
			Title: title, About: cutTo(meant.OneLine(a.text(one.About), workflowdoc.MostAbout), workflowdoc.MostAbout), Draft: string(text),
			CreatedBy: a.me.user.PK, CreatedAt: a.web.now().Unix(), Brought: store.Brought{Of: broughtAs(a.of.ID, a.of.Part.N), Key: one.Name, Did: didAs(string(text))}.Mark()}
		if workflow.Link, err = ids.Named("Ft", 10); err != nil {
			return nil, err
		}
		if workflow.Secret, err = hookSecret(a.me.data); err != nil {
			return nil, err
		}
		flows = append(flows, flow{workflow: workflow, inTab: one.InTab, featured: one.Featured})
	}
	return flows, nil
}

// broughtAs is a bringing in and its part, as a workflow's mark has them.
func broughtAs(bringing string, part int) string {
	return strings.ReplaceAll(bringing, " ", "") + "/" + strconv.Itoa(part)
}

func didAs(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func (a *arriving) keep(writer *store.Writer, one *making, flows []flow) error {
	now := a.web.now()
	if err := a.web.keepMade(writer, a.me, one); err != nil {
		return err
	}
	channel := store.Channel{PK: one.made.PK, ID: one.made.ID, Kind: one.kind, Org: a.me.workspace.Org, Name: one.name}
	if topic := cutTo(a.text(a.part.channel.Topic), maxTopic); topic != "" {
		if err := writer.SetTopic(channel.PK, topic, a.me.user.PK, now); err != nil {
			return err
		}
	}
	files := map[string]store.File{}
	shown := []int64{}
	for _, name := range a.part.allNames() {
		if slices.Contains(a.state.Out, name) {
			continue
		}
		pk, err := writer.FileThere(a.id(name))
		if err != nil {
			return err
		}
		files[name] = store.File{PK: pk, ID: a.id(name), User: a.me.user.PK, Org: a.me.workspace.Org}
		shown = append(shown, pk)
	}
	if err := writer.ShowFiles(shown, now); err != nil {
		return err
	}
	if err := a.giveAll(writer, channel, files); err != nil {
		return err
	}
	if err := a.tabs(writer, channel, files, one.joined); err != nil {
		return err
	}
	lists := map[store.ChannelList][]string{}
	for _, flow := range flows {
		bot, err := ids.New(ids.User)
		if err != nil {
			return err
		}
		if flow.workflow.Bot, err = writer.NewBot(bot, flow.workflow.Org, flow.workflow.Title, now); err != nil {
			return err
		}
		if err := writer.NewWorkflow(flow.workflow); err != nil {
			return err
		}
		if err := auditWorkflow(writer, a.me, flow.workflow, "workflow_created", nil, now); err != nil {
			return err
		}
		if flow.inTab {
			lists[store.BookmarkedList] = append(lists[store.BookmarkedList], flow.workflow.ID)
		}
		if flow.featured {
			lists[store.FeaturedList] = append(lists[store.FeaturedList], flow.workflow.ID)
		}
	}
	for _, list := range []store.ChannelList{store.BookmarkedList, store.FeaturedList} {
		if err := writer.SetChannelWorkflows(channel.PK, list, lists[list]); err != nil {
			return err
		}
	}
	return nil
}

// giveAll gives the channel its canvases and lists, one of them its own.
func (a *arriving) giveAll(writer *store.Writer, channel store.Channel, files map[string]store.File) error {
	own := false
	for _, one := range a.part.channel.Canvases {
		file := files[one.Name]
		if one.Own && !own {
			own = true
			if err := writer.CanvasOfChannel(file.PK, channel.PK); err != nil {
				return err
			}
			continue
		}
		if err := writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK, Access: "write"}); err != nil {
			return err
		}
	}
	for _, one := range a.part.channel.Lists {
		if file, there := files[one.Name]; there {
			if err := writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK, Access: "write"}); err != nil {
				return err
			}
		}
	}
	return nil
}

// tabs puts at the channel's top what stood there, in its order. A file there is
// one of the channel's, shared as whoever brought it in came into it.
func (a *arriving) tabs(writer *store.Writer, channel store.Channel, files map[string]store.File, joined int64) error {
	now := a.web.now()
	builtIn, err := builtInIDs()
	if err != nil {
		return err
	}
	order, links := []string{}, []string{}
	share := func(name string) (string, error) {
		file, there := files[name]
		if there && a.part.names[name] == "files/" {
			return file.ID, writer.ShareFile(file.PK, channel.PK, joined, a.me.user.PK, now)
		}
		return file.ID, nil
	}
	for _, tab := range a.part.channel.Tabs {
		id, err := tabID()
		if err != nil {
			return err
		}
		label := cutTo(plainName(a.text(tab.Label)), 80)
		switch tab.Kind {
		case "canvas", "list", "file":
			target, err := share(tab.Of)
			if err != nil {
				return err
			}
			if target == "" || a.part.names[tab.Of] != map[string]string{"canvas": "docs/", "list": "lists/", "file": "files/"}[tab.Kind] {
				continue
			}
			kind := tab.Kind
			if kind == "file" {
				kind = fileTab
			}
			if id, err = writer.AddTab(id, channel.PK, kind, target, label, a.me.user.PK, now); err != nil {
				return err
			}
			if tab.Kind == "canvas" && tab.Quiet {
				if err := writer.SetTabUpdates(channel.PK, id, false); err != nil {
					return err
				}
			}
		case "link":
			link := a.linkOf(tab.Link)
			if link == "" {
				continue
			}
			links = append(links, link)
			if id, err = writer.AddTab(id, channel.PK, fileTab, link, label, a.me.user.PK, now); err != nil {
				return err
			}
		case store.FolderTab:
			folder, err := addFolder(writer, a.me, channel, label, id, now)
			if err != nil {
				return err
			}
			for _, mark := range tab.Holds {
				one := store.Bookmark{Title: cutTo(plainName(a.text(mark.Title)), 255), Type: store.BookmarkLink, Parent: folder.ID, CreatedAt: now.Unix(), UpdatedAt: now.Unix()}
				if emojiWord.MatchString(mark.Emoji) {
					one.Emoji = mark.Emoji
				}
				if mark.Of != "" {
					if one.Entity, err = share(mark.Of); err != nil {
						return err
					}
					one.Type = store.BookmarkFile
				} else if one.Link = a.linkOf(mark.Link); one.Link != "" {
					links = append(links, one.Link)
				}
				if one.Entity == "" && one.Link == "" {
					continue
				}
				if _, err := writer.AddBookmark(channel.PK, a.me.user.PK, one); err != nil {
					return err
				}
			}
		default:
			if !slices.Contains(store.BuiltInTabs, tab.Kind) {
				continue
			}
			if tab.Hidden != nil {
				if err := writer.ShowTab(channel.PK, tab.Kind, builtIn, !*tab.Hidden, now); err != nil {
					return err
				}
			}
			if id, err = writer.BuiltInTab(channel.PK, tab.Kind, builtIn, now); err != nil {
				return err
			}
		}
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	// The sites they lead to are asked for no icon: nothing outside is read of
	// what came in until someone presses it.
	for _, link := range links {
		if err := writer.KeepLinkIcon(channel.PK, link, ""); err != nil {
			return err
		}
	}
	return writer.OrderTabs(channel.PK, order)
}

var emojiWord = regexp.MustCompile(`^:[^:\s]{1,100}:$`)
