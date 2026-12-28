// Taking a tab off a conversation's top. A canvas or a list its people have by
// that tab alone may be taken from them with it: whoever may share it is asked
// first, in a channel and in a direct message with others alike. Anything else
// goes at once, and stays with those it is shared with.
import { useState } from "react";

import { act } from "./act";
import { Confirm } from "./Confirm";
import { byTabAlone, withOthers } from "./givenAtTop";
import { useSignedInID } from "./kept";
import { broadcast } from "./liveBus";
import type { Tab } from "./useTabs";
import type { Words } from "./words";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

/** remove takes a tab off, asking about its people first where that is asked; window is that question. ruled: a channel, which
 * where names; else a direct message. */
export function useTabRemove(o: { t: Words; channel: string; ruled: boolean; where: string }) {
  const { t, channel } = o;
  const me = useSignedInID();
  const [asked, setAsked] = useState<Tab | null>(null);
  const [going, setGoing] = useState("");
  const take = async (tab: Tab, people: boolean) => {
    setAsked(null);
    if (!(await act("conversations.tabs.remove", { channel, tab_id: tab.id }))) return;
    broadcast({ type: "tab_gone", channel, view: `${tab.type}:${tab.file}` });
    if (people && tab.type === "canvas") await act("canvases.access.delete", { canvas_id: tab.file, channel_ids: channel });
    else if (people) await act("slackLists.access.delete", { list_id: tab.file, channel_ids: channel });
  };
  const remove = async (tab: Tab) => {
    setGoing(tab.id);
    const ask = tab.type !== "file" && (await byTabAlone({ kind: tab.type, id: tab.file }, channel)) && (o.ruled || (await withOthers(channel, me)));
    setGoing("");
    if (ask) setAsked(tab);
    else await take(tab, false);
  };
  const window = asked && (
    <Confirm t={t} title={t(asked.type === "list" ? "tabPeopleListAsk" : "tabPeopleCanvasAsk")} yes={t("tabPeopleTake")} no={t("tabPeopleKeep")}
      onNo={() => void take(asked, false)} onYes={() => void take(asked, true)} onClose={() => setAsked(null)}>
      <p>{o.ruled ? sentencePlaces({ where: <strong>{o.where}</strong> }, (at) => t("tabPeopleHelp", at)) : t("tabPeopleTalkHelp")}</p>
    </Confirm>
  );
  return { remove, going, window };
}
