// The sidebar's "대화 일괄 관리" (its gear's bulk management): every
// conversation row gets a box, a press ticks it, and a bar at the sidebar's
// foot says how many are ticked — "선택 지우기" unticks them —, moves them
// together to Starred or a section (or a new one), leaves or closes them, and
// its ✓ or Esc ends it. Leaving ends it too, the sidebar's notice saying how many
// went, with an undo of those there is a way back to.
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { useEffect, useRef, useState } from "react";

import "./bulk.css";

import { act } from "./act";
import { callMethod } from "./api";
import { bringBack, closeConversation, leaveConversation, type WayOff } from "./channelDrawn";
import { channelLockedNow, isDirect } from "./channelNames";
import type { FrameProps } from "./Frame";
import { MoveLines } from "./HeaderMenus";
import * as I from "./icons";
import { useBackToTree } from "./SidebarTree";
import type { NotifyPref } from "./useNotifyPrefs";
import type { Sections } from "./useSections";
import { writing } from "./useShortcuts";
import { Catch } from "./Under";
import type { Word, Words } from "./words";

/** A ticked row's conversation: a person shown with no direct message yet
 * is ticked by their ID, and theirs is opened to move it. */
async function conversationOf(id: string): Promise<string> {
  if (!id.startsWith("U")) return id;
  const answer = await callMethod("conversations.open", { users: id });
  return answer.ok ? (answer.channel?.id ?? "") : "";
}

type Notify = NonNullable<FrameProps["notify"]>;
/** A conversation gone off the list, and how it was heard of, which leaving it forgets. */
type Off = { id: string; way: WayOff; heard?: NotifyPref };
// How the notice says how many went each way.
const OFF = { "conversations.leave": "bulkLeft", "conversations.archive": "bulkArchived", "conversations.close": "bulkClosed" } as const satisfies Record<WayOff, Word>;

/** Leaves each, or closes it, as each row's own menu does — one after the other, as one may ask first —; those that went. */
async function takeOff(ids: string[], notify?: Notify): Promise<Off[]> {
  const off: Off[] = [];
  for (const id of ids) {
    const heard = notify?.prefs[id];
    const way = isDirect(id) ? (await closeConversation(id)) && "conversations.close" : await leaveConversation(id, "conversations.leave");
    if (way) off.push({ id, way, heard });
  }
  return off;
}

/** Takes that back: each where it was in the sidebar, and heard of as it was. */
async function putBack(off: Off[], sx: Sections, notify?: Notify) {
  for (const { id, way, heard } of off) {
    if (!(await bringBack(id, way)) || way !== "conversations.leave" || !heard || !notify) continue;
    // What is heard of first: choosing it starts over what goes with it.
    if (heard.desktop && heard.desktop !== "default") await notify.set(id, "desktop", heard.desktop);
    for (const name of ["desktop_push", "mobile_push", "badge_all", "follow_threads"] as const) if (heard[name] !== undefined) await notify.set(id, name, String(heard[name]));
    if (heard.mobile) await notify.set(id, "mobile", heard.mobile);
    if (heard.no_broadcasts) await notify.set(id, "broadcasts", "false");
    if (heard.muted) await notify.set(id, "muted", "true", heard.muted_until || undefined);
  }
  await sx.load();
}

export function BulkBar(props: {
  t: Words;
  sections: Sections;
  chosen: string[];
  // The ticked channels the reader can't leave (the general one, an archived one).
  kept: (id: string) => boolean;
  notify?: Notify;
  onClear: () => void;
  onDone: () => void;
}) {
  const { t, sections: sx, chosen } = props;
  const [moving, setMoving] = useState(false);
  const own = sx.sections.filter((one) => one.type === "standard");
  const ids = async () => (await Promise.all(chosen.map(conversationOf))).filter(Boolean);
  const toSection = async (section: string | null) => {
    const all = await ids();
    props.onClear();
    const target = own.find((one) => one.id === section);
    if (target) return sx.move(target.id, all, isDirect, t("sectionMovedMany", { count: all.length, section: target.name }));
    // Ticking the section they are in takes them out of it, to their own.
    for (const type of ["channels", "direct_messages"] as const) {
      const back = all.filter((id) => isDirect(id) === (type === "direct_messages"));
      if (back.length > 0) await sx.move(sx.sections.find((one) => one.type === type)?.id ?? type, back, isDirect);
    }
  };
  const star = async (add: boolean) => {
    const all = await ids();
    props.onClear();
    for (const id of all) await act(add ? "stars.add" : "stars.remove", { channel: id });
  };
  const leave = async () => {
    const { notify } = props;
    const all = (await ids()).filter((id) => !props.kept(id));
    props.onDone();
    const off = await takeOff(all, notify);
    if (off.length === 0) return;
    // A private channel left is come back to by being invited alone, which the notice says.
    const back = off.filter((one) => one.way !== "conversations.leave" || !channelLockedNow(one.id));
    const lost = off.length - back.length;
    const went = (Object.keys(OFF) as WayOff[]).map((way) => ({ word: OFF[way], count: off.filter((one) => one.way === way).length }));
    sx.say({
      text: joinSentences([...went, { word: "bulkLeftPrivate" as const, count: lost }].filter((one) => one.count > 0).map((one) => t(one.word, { count: one.count }))),
      undo: back.length > 0 ? () => (sx.say(null), void putBack(back, sx, notify)) : undefined,
    });
  };
  // Esc ends it, but for what it does first: a menu or a window closed, words written let go.
  const done = useRef(props.onDone);
  done.current = props.onDone;
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.shiftKey || event.metaKey || event.ctrlKey || event.altKey || event.defaultPrevented) return;
      if (writing(event.target) || document.querySelector(".m-menu-catch, .m-modal-back")) return;
      event.preventDefault();
      done.current();
    };
    // Before the window's own (useShortcuts.ts), whose Esc reads the open conversation.
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  const here = (section: string) => chosen.length > 0 && chosen.every((id) => own.find((one) => one.id === section)?.ids.includes(id));
  const bar = useRef<HTMLDivElement>(null);
  useBackToTree(bar);
  return (
    <div ref={bar} className="m-bulk-bar" role="region" aria-label={t("bulkManage")}>
      <p>
        {t("bulkChosen", { count: chosen.length })}
        {chosen.length > 0 && (
          <>
            {" | "}
            <button type="button" className="m-link-button" onClick={props.onClear}>{t("bulkClear")}</button>
          </>
        )}
      </p>
      <div className="m-bulk-buttons">
        {chosen.length === 0 ? (
          <button type="button" className="m-outline" onClick={() => sx.setDialog({ kind: "new" })}>{t("bulkNewSection")}</button>
        ) : (
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={moving} onClick={() => setMoving(!moving)}>{t("moveTo")}</button>
            {moving && <Catch onClose={() => setMoving(false)} />}
            {moving && (
              <div className="m-menu m-move-menu m-bulk-move" role="menu">
                <MoveLines
                  t={t}
                  starred={false}
                  onStar={(add) => void star(add)}
                  onDone={() => setMoving(false)}
                  move={{
                    places: own.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: here(one.id) })),
                    onMove: (section) => void toSection(section),
                    onNewSection: () => void ids().then((all) => (props.onClear(), sx.setDialog({ kind: "new", moving: all }))),
                  }}
                />
              </div>
            )}
          </span>
        )}
        <button type="button" className="m-outline" onClick={() => chosen.length > 0 && void leave()}>{t("bulkLeave")}</button>
        <button type="button" className="m-green m-bulk-done" aria-label={t("bulkDone")} title={t("bulkDone")} onClick={props.onDone}>
          <I.Check size={18} />
        </button>
      </div>
    </div>
  );
}
