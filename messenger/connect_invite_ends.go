package messenger

import (
	"encoding/json"
	"time"

	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// An invitation to share a channel stands 14 days, however it was sent: a share
// link from when it was made (connect_links.go), one to an address or by name
// from when it went out — approved, where administrators look first. One sent
// before they ended counts from then too. The server that keeps the channel
// goes by it; another is told until when with one by name.

// inviteEnds is until when an invitation sent from here is taken, in Unix
// seconds; 0 for one not sent yet, or that is somebody's who took a link.
func inviteEnds(invite store.ConnectInvite) int64 {
	switch {
	case invite.ExpiresAt > 0:
		return invite.ExpiresAt
	case invite.Direction != "outgoing" || invite.Requested == 1 || invite.Requested == 3 || invite.Link != "":
		return 0
	case invite.Requested == 2:
		// Decided again as it is taken, it ended before that.
		if invite.Status != "pending" {
			return 0
		}
		return invite.DecidedAt + int64(shareLinkLife/time.Second)
	}
	return invite.CreatedAt + int64(shareLinkLife/time.Second)
}

// inviteOver says whether an invitation nobody took ran out.
func inviteOver(invite store.ConnectInvite, now time.Time) bool {
	ends := inviteEnds(invite)
	return invite.Status == "pending" && ends > 0 && now.Unix() >= ends
}

// inviteTook is an invitation that shared the channel as what became of it
// says: taken, and since when, though the sharing ended after (revoked).
func inviteTook(invite store.ConnectInvite) (bool, int64) {
	if invite.Status != "revoked" || invite.Accepting == "" {
		return false, 0
	}
	kept := struct {
		SharedAt *int64 `json:"shared_at"`
	}{}
	if json.Unmarshal([]byte(invite.Accepting), &kept) != nil {
		return false, 0
	}
	// One ended before that was noted: somebody took it.
	if kept.SharedAt == nil {
		return true, invite.DecidedAt
	}
	return *kept.SharedAt > 0, *kept.SharedAt
}
