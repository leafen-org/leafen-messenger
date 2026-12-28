// The conversation shown under a new message goes on as it is written: what the
// live line says of it is drawn there, and what was missed is read as the line
// comes back. It is only looked at: nothing in it is read by that.
import type { MutableRefObject } from "react";

import { applyLive, type EventScope } from "./events";
import type { Person } from "./Frame";
import { useLive } from "./liveBus";
import type { ShownMessage } from "./Message";
import type { RawMessage } from "./raw";
import { SAID, unheard } from "./unheard";
import type { useHistory } from "./useHistory";
import { useMessageChange } from "./useMessageChange";

const none = () => undefined;
const noneYet = async () => undefined;
// What is pinned or saved isn't listed beside it.
const NO_MARKS = { change: none, putBack: none };

export function useLookedAtLive(history: ReturnType<typeof useHistory>, looked: MutableRefObject<string | null>, me: Person, shown: (raw: RawMessage) => ShownMessage) {
  const { change } = useMessageChange(history.change, none, NO_MARKS);
  useLive((event) => {
    const channel = looked.current;
    if (!channel) return;
    if (event.type === "hello") return void (unheard(event, SAID) && history.catchUp());
    const item = event.item as { channel?: string } | undefined;
    if (event.channel !== channel && item?.channel !== channel && event.type !== "file_deleted") return;
    const scope: EventScope = {
      current: () => ({ kind: "channel", id: channel, name: "", members: 0 }), known: () => true, me, shown, change, setMessages: history.change, append: history.append,
      setThread: none, setCurrent: none, counts: null, touchChannel: none, patchChannel: none, setRead: none, reload: none, drafts: none, todos: none, sections: none,
      activity: none, prefs: none, marked: none, historyChanged: (changed) => void history.changed(changed), loadPins: noneYet, loadSaved: noneYet,
    };
    applyLive(event, scope);
  });
}
