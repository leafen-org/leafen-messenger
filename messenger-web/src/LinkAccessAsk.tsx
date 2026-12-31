// Asked of whoever put a link to a thing of the server's services in a
// conversation, seen by them alone, where someone there can't open it: "It
// looks like <title> isn't viewable by everyone here…", who that is and who of
// them it brings in as guests, then "Choose an option:" — what everyone here may do with it, given at once as chosen — or
// "Skip this", each answered in a line of its own. Access is given within the
// asker's own rights, by the holding service's rules (links.share); whom it
// couldn't be given says why. It is given to the people of the conversation,
// never to anyone with the link. The question stays where the link was put
// (linkAsks.ts), right after the message it asks of, its answer in its place.
import type { ReactNode } from "react";

import { callMethod } from "./api";
import { changeLinkAsk, useLinkAsksIn, type LinkAsk } from "./linkAsks";
import { OnlyYou } from "./MessageMarker";
import { SelectField } from "./SelectField";
import { readAgain } from "./serviceLinks";
import { namedPlaces } from "./particles";
import { listed, namesTogether } from "./namesSaid";
import type { Word, Words } from "./words";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";

const roleWords: Record<string, Word> = { reader: "linkEveryoneView", commenter: "linkEveryoneComment", writer: "linkEveryoneEdit" };
// What the thing is called in the lines about its access.
const thingWords: Record<string, Word> = { page: "linkThingPage", database: "linkThingDatabase", folder: "linkThingFolder", shared_drive: "linkThingFolder" };
const reasonWords: Record<string, Word> = {
  unasked: "linkRefusedUnasked",
  not_permitted: "linkRefusedNotPermitted",
  policy: "linkRefusedPolicy",
  full: "linkRefusedFull",
  no_account: "linkRefusedNoAccount",
  deleted: "linkRefusedDeleted",
};

// How many of the people it asks of it names.
const NAMED = 8;

/** The questions of the links the reader put in a conversation, by the
 * message each asks of (its ts), to show right after it: in the
 * conversation's list or in its thread, wherever that message stands. */
export function useLinkAsks({ t, channel, names, clock }: { t: Words; channel: string; names: Record<string, string>; clock: Intl.DateTimeFormat }): Map<string, ReactNode[]> {
  const asks = useLinkAsksIn(channel);
  const name = (id: string) => names[id] || id;
  const named = (ids: string[]) => {
    const names = ids.slice(0, NAMED).map(name);
    return ids.length > NAMED ? t("linkNamesMore", { names: listed(names), count: ids.length - NAMED }) : namesTogether(names);
  };
  const thing = (ask: LinkAsk) => t(thingWords[ask.kind] ?? "linkThingFile");
  const give = async (ask: LinkAsk, role: string) => {
    changeLinkAsk(ask, { state: "giving" });
    // Everyone where the link was put, as they are now: whoever came in since
    // the question was asked is among them (the server counts them as it gives).
    const answer = await callMethod("links.share", { channel: ask.channel, link: ask.link, role });
    if (!answer.ok) {
      const why = reasonWords[answer.error];
      return changeLinkAsk(ask, { state: "done", said: t("linkNotGiven", { why: why ? t(why) : answer.error }) });
    }
    readAgain(ask.link);
    const { given } = answer;
    const refused = Object.entries(answer.refused);
    const lines = [given.length > 0 ? t("linkUpdated", { thing: thing(ask) }) : ""];
    for (const [id, why] of refused) {
      const word = reasonWords[why.reason];
      lines.push(t("linkRefusedOne", { name: name(id), why: word ? t(word) : why.reason }));
    }
    // Given to nobody and refused to nobody: whoever is here can open it by now.
    changeLinkAsk(ask, { state: "done", said: lines.filter(Boolean).join("\n") || t("linkNobody") });
  };
  const shown = new Map<string, ReactNode[]>();
  for (const ask of asks) {
    shown.set(ask.ts, [
      ...(shown.get(ask.ts) ?? []),
      <div key={ask.key} className="m-message m-ephemeral m-link-ask" role="listitem">
        <OnlyYou t={t} />
        <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
        <div>
          <span className="m-sender">{t("systemName")}</span>
          <span className="m-time">{clock.format(ask.at)}</span>
          {ask.state === "done" ? (
            <div className="m-text m-link-ask-said">{ask.said}</div>
          ) : (
            <>
              <div className="m-text">
                {namedPlaces({ title: <strong>{ask.title}</strong> }, (at) => t("linkNotViewable", { thing: thing(ask), ...at }))}
              </div>
              <div className="m-text m-link-ask-who">
                <div>{t("linkCantOpen", { names: named(ask.cant) })}</div>
                {ask.guests.length > 0 && <div>{t("linkComeAsGuests", { names: named(ask.guests) })}</div>}
              </div>
              <div className="m-link-ask-choices">
                <span>{t("linkChooseOption")}</span>
                <div>
                  <SelectField small inMessage label={t("linkChooseOption")} placeholder={t("linkSelectOne")} value="" disabled={ask.state === "giving"}
                    onChange={(value) => void give(ask, value)}
                    options={ask.roles.map((role) => ({ value: role, label: t(roleWords[role]!), part: t("linkShareHere") }))} />
                  <button type="button" className="m-outline" disabled={ask.state === "giving"} onClick={() => changeLinkAsk(ask, { state: "done", said: t("linkSkipped") })}>
                    {t("linkSkip")}
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>,
    ]);
  }
  return shown;
}
