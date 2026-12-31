package messenger

import (
	"cmp"
	"context"
	"regexp"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/slackexport"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Who wrote what an import brings, where it is no user of the export: the
// bots and apps, by the names they go by. A message of an incoming webhook
// says only its bot's ID; its name is where the webhook was put in the
// channel (a bot_add line's link), or in the export's list of apps put in.

// putIn is a line's link to an app put in a channel: its bot's ID and name.
var putIn = regexp.MustCompile(`<https?://[^|>]*/services/(B[A-Z0-9]+)[^|>]*\|([^>]+)>`)

// linkedName is the name of the app a bot_add line links to, "" for none.
func linkedName(message slackexport.Message) string {
	for _, words := range []string{message.Text, message.BotLink} {
		if at, label, ok := strings.Cut(words, "|"); ok && strings.Contains(at, "<http") {
			name, _, _ := strings.Cut(label, ">")
			return plainAgain(name)
		}
	}
	return ""
}

// plainAgain reads a name out of a message's text.
func plainAgain(name string) string {
	return strings.TrimSpace(strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(name))
}

// botNames learns the names of the bots a run of messages tells of, and
// gives them to those that came before under their ID alone.
func (imports *importer) botNames(ctx context.Context, data *store.Store, one store.Import, messages []slackexport.Message, carry *carrier) error {
	for _, message := range messages {
		for _, words := range []string{message.Text, message.BotLink} {
			if message.Subtype != "bot_add" {
				break
			}
			found := putIn.FindStringSubmatch(words)
			if found == nil || carry.bots[found[1]] != "" {
				continue
			}
			id, name := found[1], plainAgain(found[2])
			if carry.bots == nil {
				carry.bots = map[string]string{}
			}
			carry.bots[id] = name
			if err := data.Write(ctx, func(writer *store.Writer) error { return writer.NameBrought(one.SourceTeam, "bot:"+id, id, name) }); err != nil {
				return err
			}
		}
	}
	return nil
}

// ofWorkflow keeps that a bot is a workflow's, where what it wrote says so.
func ofWorkflow(writer *store.Writer, message slackexport.Message, bot int64) error {
	if !message.ByWorkflow() {
		return nil
	}
	return writer.BroughtWorkflow(bot)
}

// writers makes a name for each bot and app that wrote and is no user of
// the export, and learns which of the bots are workflows'.
func (imports *importer) writers(ctx context.Context, data *store.Store, one store.Import, messages []slackexport.Message, carry *carrier) error {
	if err := imports.botNames(ctx, data, one, messages, carry); err != nil {
		return err
	}
	for _, message := range messages {
		if user, ok := carry.writer(message); ok || message.User == slackbotID {
			if ok && message.ByWorkflow() && !carry.flows[user.PK] {
				if err := data.Write(ctx, func(writer *store.Writer) error { return writer.BroughtWorkflow(user.PK) }); err != nil {
					return err
				}
				if carry.flows == nil {
					carry.flows = map[int64]bool{}
				}
				carry.flows[user.PK] = true
			}
			continue
		}
		key, wanted, bot := message.User, message.User, false
		name := message.UserProfile.RealName
		if key == "" {
			bot = true
			for _, given := range []string{message.BotID, message.Username} {
				if key == "" && given != "" {
					key = "bot:" + given
				}
			}
			name = cmp.Or(message.BotProfile.Name, message.Username, carry.bots[message.BotID], carry.apps[message.AppID])
		}
		if key == "" {
			continue
		}
		if name == "" {
			name = strings.TrimPrefix(key, "bot:")
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			as, err := writer.Brought(one.SourceTeam, key)
			if err != nil {
				return err
			}
			if as != "" {
				if pk, err := writer.UserNumber(as); err == nil {
					carry.users[key] = store.User{PK: pk, ID: as}
					return ofWorkflow(writer, message, pk)
				}
			}
			user, err := writer.ImportedUser(one.Org, wanted, name, "", "", bot, imports.web.now())
			if err != nil {
				return err
			}
			carry.users[key] = user
			if err := ofWorkflow(writer, message, user.PK); err != nil {
				return err
			}
			return writer.Bring(one.SourceTeam, key, "user", user.ID, one.ID)
		}); err != nil {
			return err
		}
	}
	return nil
}
