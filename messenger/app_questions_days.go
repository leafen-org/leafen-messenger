package messenger

import (
	"fmt"
	"strconv"

	"leafen.org/leafen/internal/meant"
)

// addDays is add for a line that says so many days: the Korean one holds the
// number (%d), the English one the number with its word (%s), "1 day".
func (asked *question) addDays(ko, en string, days int) {
	said := fmt.Sprintf("%d days", days)
	if days == 1 {
		said = "1 day"
	}
	asked.add(ko, en, map[bool]any{true: days, false: said}[asked.ko])
}

// history says what a conversation's messages are to be kept for. Kept for a
// shorter time than now, those past it go for good, as an administrator is
// told of the same.
func (asked *question) history() error {
	would := 0
	switch days := arg(asked.call, "duration_days"); {
	case arg(asked.call, "use_default") == "true":
		asked.tell(meant.MessengerKeepsAsWorkspace)
		would = -1
	case days == "0":
		asked.tell(meant.MessengerKeepsAll)
	default:
		if count, err := strconv.Atoi(days); err == nil {
			asked.tell(meant.MessengerDeletedAfter(count))
			would = count
		} else {
			asked.add("%s일 후 메시지 삭제", "Messages deleted after %s days", short(days, 8))
		}
	}
	if err := asked.channel(); err != nil || would == 0 {
		return err
	}
	return asked.keptShorter(would)
}

// keptShorter has a question be of what can't be undone where a conversation's
// messages, kept for so many days or for as long as its workspace keeps them
// (-1), go sooner than now.
func (asked *question) keptShorter(would int) error {
	me, channel, _, err := asked.web.retentionOf(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	now, own, workspaces, err := messageHistory(asked.ctx, me, channel)
	if err != nil {
		return err
	}
	if !own {
		now = workspaces
	}
	asWorkspace := would < 0
	if asWorkspace {
		would = workspaces
	}
	if would == 0 || now > 0 && would >= now {
		return nil
	}
	if asWorkspace {
		asked.addDays("워크스페이스 설정대로 %d일이 지난 메시지는 영구 삭제됩니다.", "As the workspace’s setting says, messages older than %s are deleted for good.", would)
	}
	asked.final = true
	return nil
}
