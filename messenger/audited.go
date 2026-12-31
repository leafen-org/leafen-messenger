package messenger

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/ids"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records: who did what, to what. Every one is written here, in
// the write that does what it says, by the function each way to do it goes
// through — a screen, an app, an agent, a workflow, an administrator's page —,
// so none does it unrecorded; audited_methods_test.go says of every method that
// changes something which records it leaves, or why none. The names are the Audit
// Logs API's where it has one.
//
// A record names people, channels, files and settings. It never holds what
// someone wrote in a message, a secret, a token, the part of an address that may
// hold one, nor where on the network someone was.

// audit records what an administrator, or anyone at something that counts,
// did, as the Audit Logs API words it.
func (w *web) audit(writer *store.Writer, me caller, action string, entity, details map[string]any) error {
	return auditAt(writer, me, action, entity, details, w.now())
}

// auditAt is audit where the time of what was done is known already.
func auditAt(writer *store.Writer, me caller, action string, entity, details map[string]any, at time.Time) error {
	who, err := me.doer(writer)
	if err != nil {
		return err
	}
	return auditAs(writer, me.workspace.Org, me.doneIn(), who, action, entity, details, at)
}

// audited is a caller as a record names who did something.
func (me caller) audited() store.AuditedPerson {
	return store.AuditedPerson{ID: me.user.ID, Name: me.account.Name, Email: me.account.Email}
}

// doer is audited, an app's bot, a workflow's or someone it was done for
// among them.
func (me caller) doer(writer *store.Writer) (store.AuditedPerson, error) {
	if who := me.audited(); who.Name != "" || me.user.PK == 0 {
		return who, nil
	}
	return writer.AuditedPerson(me.workspace.Org, me.user.PK)
}

// doneIn is the workspace something the caller does is done in, "" where only
// their organization is known: a person in several signs in to all of them, and a
// call that names none (team_id) is made in their first, wherever they are.
func (me caller) doneIn() string {
	if all := me.places(); len(all) > 1 && !me.named && me.workspace.ID == all[0].ID {
		return ""
	}
	return me.workspace.ID
}

// orgOnly are the records of what an organization's owners alone do and see
// (orgOwnerOf), by how each begins: what is held, looked for, gathered and kept
// apart. The name of a hold, or whose messages were gathered, tells whom the
// organization looks into, who may own the workspace it was done in.
var orgOnly = []string{"legal_hold_", "dlp_", "discovery_export_", "barrier_"}

// auditAs writes one record, by whom it says, of the workspace the thing it
// names is in or else of the one it was done in (from): whoever owns that one
// alone reads no other's (auditReach), nor the organization's own (orgOnly).
func auditAs(writer *store.Writer, org, from string, who store.AuditedPerson, action string, entity, details map[string]any, at time.Time) error {
	id, err := ids.Named("", 16)
	if err != nil {
		return err
	}
	actor, err := json.Marshal(auditedUser(who))
	if err != nil {
		return err
	}
	what, err := json.Marshal(entity)
	if err != nil {
		return err
	}
	if details == nil {
		details = map[string]any{}
	}
	more, err := json.Marshal(details)
	if err != nil {
		return err
	}
	place := ""
	if !slices.ContainsFunc(orgOnly, func(begins string) bool { return strings.HasPrefix(action, begins) }) {
		if place, err = auditPlace(writer, org, from, entity, details); err != nil {
			return err
		}
	}
	return writer.Audit(org, store.Audited{ID: strings.ToLower(id), Action: action, Actor: string(actor), Entity: string(what), Details: string(more), Place: place, At: at.Unix()})
}

// auditPlace is the workspace a record is of, by what it names.
func auditPlace(writer *store.Writer, org, from string, entity, details map[string]any) (string, error) {
	kind, _ := entity["type"].(string)
	named := func(in map[string]any, what string) string {
		thing, _ := in[what].(map[string]any)
		id, _ := thing["id"].(string)
		return id
	}
	if place, _ := details["team_id"].(string); place != "" {
		return place, nil
	}
	thing := store.AuditedThing{Channel: named(details, "channel")}
	switch kind {
	case "workspace":
		return named(entity, kind), nil
	case "channel":
		thing.Channel = named(entity, kind)
	case "message":
		said, _ := entity[kind].(map[string]any)
		thing.Channel, _ = said["channel"].(string)
	case "file", "canvas", "list":
		if thing.Channel == "" {
			thing.File = named(entity, kind)
		}
	}
	if thing == (store.AuditedThing{}) {
		return from, nil
	}
	return writer.AuditedPlace(org, from, thing)
}

func auditedUser(who store.AuditedPerson) map[string]any {
	return map[string]any{"type": "user", "user": map[string]any{"id": who.ID, "name": who.Name, "email": who.Email}}
}

func userEntity(person store.Person) map[string]any {
	return auditedUser(store.AuditedPerson{ID: person.ID, Name: person.Name(), Email: person.Profile.Email})
}

func placeEntity(workspace store.Workspace) map[string]any {
	return map[string]any{"type": "workspace", "workspace": map[string]any{"id": workspace.ID, "name": workspace.Name}}
}

func channelEntity(channel store.Channel) map[string]any {
	return namedChannel(store.AuditedChannel{ID: channel.ID, Kind: channel.Kind, Name: channel.Name})
}

func namedChannel(channel store.AuditedChannel) map[string]any {
	return map[string]any{"type": "channel", "channel": map[string]any{"id": channel.ID, "name": channel.Name, "privacy": channel.Kind}}
}

func workflowEntity(workflow store.Workflow) map[string]any {
	return map[string]any{"type": "workflow", "workflow": map[string]any{"id": workflow.ID, "name": workflow.Title}}
}

// isChannel says whether a conversation is one a record names: a direct message
// is its people's own.
func isChannel(kind string) bool { return kind == "public" || kind == "private" }

// recordCame records that someone came into a channel: themselves, and who
// brought them in where another did (by, 0 for none).
func recordCame(writer *store.Writer, conversation, user, by int64, at time.Time) error {
	return recordMember(writer, conversation, user, by, "join", "inviter", at)
}

// recordLeft records that someone is out of a channel: themselves, and who took
// them out where another did (by, 0 for none).
func recordLeft(writer *store.Writer, conversation, user, by int64, at time.Time) error {
	return recordMember(writer, conversation, user, by, "leave", "remover", at)
}

// recordNotLetIn records that someone is out of the copy of a channel, as the server
// that keeps it doesn't let them in.
func recordNotLetIn(writer *store.Writer, conversation, user int64, at time.Time) error {
	return recordMemberWith(writer, conversation, user, 0, "leave", "", map[string]any{"alone": false, "not_let_in_by_host": true}, at)
}

func recordMember(writer *store.Writer, conversation, user, by int64, way, other string, at time.Time) error {
	// alone says they did it themselves, apart from the records of old that name
	// whoever put someone in as the one who joined.
	return recordMemberWith(writer, conversation, user, by, way, other, map[string]any{"alone": by == 0 || by == user}, at)
}

func recordMemberWith(writer *store.Writer, conversation, user, by int64, way, other string, details map[string]any, at time.Time) error {
	channel, err := writer.AuditedChannel(conversation)
	if err != nil || !isChannel(channel.Kind) {
		return err
	}
	who, err := writer.AuditedPerson(channel.Org, user)
	if err != nil {
		return err
	}
	if by != 0 && by != user {
		one, err := writer.AuditedPerson(channel.Org, by)
		if err != nil {
			return err
		}
		details[other] = auditedUser(one)
	}
	action := "user_channel_" + way
	if who.Guest {
		action = "guest_channel_" + way
	}
	return auditAs(writer, channel.Org, "", who, action, namedChannel(channel), details, at)
}
