// What a message says as it is edited, for the lists that show its words apart
// from its conversation — the to-dos, the activity, the direct messages — and
// were read before it was: they say its new words at once, as reading them
// again would.
import type { MessageChangedEvent } from "./chatWire.generated";
import { useLive } from "./liveBus";

export function useEdited(heard: (channel: string, message: MessageChangedEvent["message"]) => void) {
  useLive((event) => {
    if (event.type !== "message" || event.subtype !== "message_changed") return;
    const { channel, message } = event as unknown as MessageChangedEvent;
    heard(channel, message);
  });
}
