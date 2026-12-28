// The window asking before everyone in a large channel is called (askCall.ts):
// how many are there, and which words call them. Closed, nothing went and what
// was written stays where it was.
import { useState } from "react";
import { createPortal } from "react-dom";

import { answerCall, type CallAsked } from "./askCall";
import { Confirm } from "./Confirm";
import { letEnterGo } from "./focusPlaces";
import { useLive } from "./liveBus";
import type { Words } from "./words";

export function CallAsk({ t }: { t: Words }) {
  const [asked, setAsked] = useState<CallAsked | null>(null);
  useLive((event) => {
    if (event.type !== "ask_call_all") return;
    // The Enter that sent the words doesn't press the button the keys are on.
    letEnterGo();
    setAsked(event as unknown as CallAsked);
  });
  if (!asked) return null;
  const done = (go: boolean) => (setAsked(null), answerCall(go));
  // Drawn after every window, in front of whichever is open.
  return createPortal(
    <Confirm
      t={t}
      title={t("callAskTitle")}
      help={t("callAskHelp", { channel: `#${asked.name}`, count: asked.members, calls: asked.calls.join(", ") })}
      yes={t(asked.later ? "scheduleMessage" : "sendWord")}
      onClose={() => done(false)}
      onYes={() => done(true)}
    />,
    document.body,
  );
}
