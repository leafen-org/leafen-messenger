package messenger

import (
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// The audit log's records of who is asked in, and of channels shared with other
// organizations.

// auditInvite records what became of an invitation to the workspace: whom it is
// for and as what — one that lets in whoever has it by neither —, never the
// address it is taken by.
func auditInvite(writer *store.Writer, me caller, invite store.Invite, action string, at time.Time) error {
	details := map[string]any{"role": invite.Role}
	if invite.GuestUntil != 0 {
		details["expiration_ts"] = invite.GuestUntil
	}
	me.named = true // It is to the workspace the call was made in, said or not.
	return auditAt(writer, me, action, map[string]any{"type": "invite", "invite": map[string]any{"id": invite.ID, "name": invite.Email}}, details, at)
}

// auditShared records what became of a channel's sharing with another
// organization, known here by its server; one not known yet is told by whom the
// invitation is for. Nobody here did what another organization's word did.
func auditShared(writer *store.Writer, me caller, conversation int64, action, server string, details map[string]any, at time.Time) error {
	channel, err := writer.AuditedChannel(conversation)
	if err != nil {
		return err
	}
	said := map[string]any{}
	for name, value := range details {
		if value != "" {
			said[name] = value
		}
	}
	if server != "" {
		name, err := writer.ServerName(server)
		if err != nil {
			return err
		}
		said["organization"] = map[string]any{"name": name}
	}
	return auditAt(writer, me, action, namedChannel(channel), said, at)
}
