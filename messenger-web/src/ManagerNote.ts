import { useLive } from "./liveBus";
import { sayAlone } from "./remind";
import type { Words } from "./words";

/** Tells someone just made a manager of a channel so, and by whom, there and to them alone. */
export function useManagerNote(t: Words) {
  useLive((event) => {
    if (event.type === "channel_manager_made") sayAlone(String(event.channel), t("madeYouManager", { name: `<@${event.user}>`, channel: `<#${event.channel}>` }));
  });
}
