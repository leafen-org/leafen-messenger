// What starts a workflow, said in one line: on its builder's card, in the window
// publishing it and once it is published.
import type { ReactNode } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { EmojiFace } from "../EmojiFace";
import { listed } from "../namesSaid";
import { whenLabel } from "../schedule";
import type { Words } from "../words";
import type { Trigger } from "./model";
import { nextStart, sayOften } from "./often";

/** The emojis whose reactions start it: the first, then the others. */
export const emojisOf = (trigger: Trigger): string[] => [trigger.emoji, ...(trigger.emojis ?? [])].flatMap((one) => (one ? [one.replace(/^:|:$/g, "")] : []));

const two = (part: number) => String(part).padStart(2, "0");
/** A day as a workflow keeps it. */
export const dateOf = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
/** A day and a clock as one keeps them, by the clock of a time zone it keeps beside them. */
export const clockOf = (at: Date) => `${dateOf(at)}T${two(at.getHours())}:${two(at.getMinutes())}`;

/** The day and clock a schedule first starts it at, as they are written. */
export const firstStart = (trigger: Trigger): Date | null => {
  const at = new Date(trigger.start ?? "");
  return Number.isNaN(at.getTime()) ? null : at;
};

/** What the clock of a time zone says at a moment, as if it were the reader's own. */
const clockThere = (at: Date, zone?: string): Date => {
  try {
    return zone ? new Date(at.toLocaleString("en-US", { timeZone: zone })) : at;
  } catch {
    return at;
  }
};

/** The moment a day and a clock of a time zone are, said by the reader's: at has them as the reader's own. */
export const momentIn = (at: Date, zone?: string): Date => new Date(2 * at.getTime() - clockThere(at, zone).getTime());

/** What that zone's time is called, where its clock isn't the reader's at a day and a clock of it; "" where it is. */
const zoneThere = (language: string, at: Date, zone?: string): string => {
  if (!zone || momentIn(at, zone).getTime() === at.getTime()) return "";
  return new Intl.DateTimeFormat(language, { timeZone: zone, timeZoneName: "longGeneric" }).formatToParts(momentIn(at, zone)).find((part) => part.type === "timeZoneName")?.value ?? zone;
};

/** The moment that is: a clock of the schedule's own time zone, said by the reader's. */
export const startMoment = (trigger: Trigger): Date | null => {
  const at = firstStart(trigger);
  return at && momentIn(at, trigger.tz);
};

/** Whether a schedule starts it no more: the one time gone by, or the last of those it had. */
export const startPassed = (trigger: Trigger): boolean => {
  const first = trigger.type === "schedule" && firstStart(trigger);
  return Boolean(first) && !nextStart(trigger, first as Date, clockThere(new Date(), trigger.tz));
};

export function startLine(t: Words, language: string, trigger: Trigger, named: (value: string) => string): ReactNode {
  const places = listed((trigger.channels ?? []).map(named));
  switch (trigger.type) {
    case "link":
      return t("wfLineLink");
    case "webhook":
      return t("wfLineWebhook");
    case "schedule": {
      // All of it by the schedule's own clock, whose days its weeks and its last day go by; whose that is said where it isn't the reader's.
      const first = firstStart(trigger), zone = first ? zoneThere(language, first, trigger.tz) : "";
      const when = first ? `${whenLabel(t, language, first, clockThere(new Date(), trigger.tz))}${zone && ` (${zone})`}` : "";
      return first && (trigger.every ?? "once") !== "once" ? t("wfLineScheduleEvery", { when, every: sayOften(t, trigger, first) }) : t("wfLineSchedule", { when });
    }
    case "reaction":
      return sentencePlaces({ emojis: <span className="m-wf-line-emojis">{emojisOf(trigger).map((name) => <EmojiFace key={name} name={name} />)}</span>, places }, (at) => t("wfLineReaction", at));
    case "keyword":
      return t("wfLineKeyword", { places, words: (trigger.groups ?? []).map((group) => group.join(" + ")).join(" / ") });
    case "joined":
      return t("wfLineJoined", { places });
    case "list_item":
      return t(trigger.on === "created" ? "wfLineListMade" : "wfLineList", { list: named(trigger.list ?? "") });
  }
  return "";
}
