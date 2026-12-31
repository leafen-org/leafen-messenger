// The incoming webhooks that post in a channel: addresses an outside service sends to, which no list of
// who is in the channel holds, read for its details beside the apps in it.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import type { WebhookHere } from "./appsWire.generated";
import { useLive } from "./liveBus";

export type WebhooksHere = {
  list: WebhookHere[];
  // Why they couldn't be read, "" where they were.
  why: string;
  read: () => void;
};

/** Those of a channel, read again as one is added to it; none are read where the reader isn't shown a channel's apps. */
export function useWebhooksHere(channel: string, shown: boolean): WebhooksHere {
  const [here, setHere] = useState<Omit<WebhooksHere, "read">>({ list: [], why: "" });
  const asked = useRef(0);
  const read = () => {
    const ask = ++asked.current;
    if (!shown) return setHere({ list: [], why: "" });
    void callMethod("apps.webhooks.list", { channel }).then((answer) => {
      if (ask !== asked.current) return;
      setHere((now) => (answer.ok ? { list: answer.webhooks, why: "" } : { ...now, why: answer.error }));
    });
  };
  useEffect(read, [channel, shown]);
  useLive((event) => {
    if (event.channel === channel && event.type === "message" && event.subtype === "bot_add") read();
  });
  return { ...here, read };
}
