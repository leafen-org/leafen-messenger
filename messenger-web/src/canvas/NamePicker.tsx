// "@" and some letters in a canvas list the workspace's people, "#" its
// channels, under the caret, as the box messages are written in lists them
// (SuggestList.tsx): ↑↓ move, Enter or Tab put one in, Esc closes. A name is
// written whole, its spaces too, and called on as there (peopleNames.ts); the
// list closes once it calls on nobody. Only one picked calls on somebody, who
// is told of it at once: one written to its end is words. Who can't see the
// canvas isn't told.
import type { Editor } from "@tiptap/core";
import { useContext, useEffect, useMemo, useState } from "react";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { foldedWords } from "@leafen/shared-web/soNamed";

import { useCallable } from "../callable";
import { FRESH, stepped } from "../chosenRow";
import { useSignedInID } from "../kept";
import { callsOn, personCalled, soCalledFirst } from "../peopleNames";
import { SuggestList, type Suggestion } from "../SuggestList";
import { placeUnder } from "../suggestPlace";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";
import { holdNames, isCode } from "./codeNames";

type Asked = { mark: "@" | "#"; typed: string; written: string; from: number; to: number; at: { start: number; top: number; bottom: number } };
type Found = { id: string; name: string };

// How high the line under the people is.
const FOOT = 43;

/** What is being typed before the caret: a name after "@" or "#". */
function askedAt(editor: Editor): Asked | null {
  const { $from, empty } = editor.state.selection;
  if (!empty || !editor.isFocused || imeComposing(editor.view) || $from.parent.type.name === "title") return null;
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, (leaf) => (leaf.type.name === "hardBreak" ? "\n" : "￼"));
  // The nearest mark is the one: a name after "@" may have spaces, and a "#" after them is a channel's.
  const channel = /(?:^|[\s([{"'“‘「『（])#([^\s@#￼]{0,30})$/u.exec(before), match = channel ?? /(?:^|[\s([{"'“‘「『（])@((?:[^\s@￼][^@\n￼]{0,60})?)$/u.exec(before);
  if (!match) return null;
  const mark = channel ? "#" : "@", typed = match[1] ?? "";
  const from = $from.pos - typed.length - 1;
  const at = editor.view.coordsAtPos(from);
  return { mark, typed: foldedWords(typed), written: typed, from, to: $from.pos, at: { start: sidesOf(at).start, top: at.top, bottom: at.bottom } };
}

export function NamePicker(props: { t: Words; editor: Editor; channels: Found[]; keys: { current: ((event: KeyboardEvent) => boolean) | null } }) {
  const { t, editor, keys } = props;
  const { users } = useContext(PeopleContext);
  const me = useSignedInID();
  const [asked, setAsked] = useState<Asked | null>(null);
  const [chosen, setChosen] = useState(FRESH);
  // Where the list was closed by Esc: it stays so until another is asked.
  const [shut, setShut] = useState(-1);
  const callable = useCallable(useMemo(() => Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ id: one.id, name: one.name || one.real_name || one.id })), [users]));
  useEffect(() => {
    const look = () => setAsked(askedAt(editor));
    const away = () => setAsked(null);
    editor.on("update", look);
    editor.on("selectionUpdate", look);
    editor.on("blur", away);
    return () => {
      editor.off("update", look);
      editor.off("selectionUpdate", look);
      editor.off("blur", away);
    };
  }, [editor]);
  useEffect(() => setChosen(FRESH), [asked?.typed, asked?.mark]);
  useEffect(() => void (asked || setShut(-1)), [asked]);
  const everyone: Found[] = asked?.mark === "#" ? props.channels : callable;
  // Whoever is so named, then those called on from a word's start, then from further on, then but for a letter.
  const called = (one: Found) => (asked!.mark === "#" ? callsOn([one.name], asked!.typed) : personCalled(one, asked!.typed));
  const found = !asked || asked.from === shut ? [] : soCalledFirst(([0, 1, 2] as const).flatMap((near) => everyone.filter((one) => called(one) === near)), asked.written).slice(0, 8);
  const take = (one: Found) => {
    if (!asked) return;
    const node = asked.mark === "#" ? { type: "channel", attrs: { channel: one.id } } : { type: "mention", attrs: { user: one.id } };
    // In code it stands as it is put; elsewhere the next word goes on after it.
    const code = isCode(editor.state.doc.resolve(asked.from).parent);
    editor.chain().focus().command(({ tr }) => (holdNames(tr, tr.doc.resolve(asked.from).before(), editor.state), true))
      .insertContentAt({ from: asked.from, to: asked.to }, code ? [node] : [node, { type: "text", text: " " }]).run();
  };
  keys.current = found.length === 0 ? null : (event) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") setChosen((now) => stepped(now, event.key === "ArrowDown" ? 1 : -1, found.length));
    else if (fieldEnter(event) || event.key === "Tab") take(found[Math.min(chosen.at, found.length - 1)]!);
    else if (event.key === "Escape") setShut(asked!.from);
    else return false;
    return true;
  };
  if (found.length === 0) return null;
  const people = asked!.mark === "@";
  const lines = found.map((one): Suggestion => ({ name: one.name, token: one.id, ...(people ? { person: { ...one, me: one.id === me } } : { channel: one }) }));
  return (
    <SuggestList t={t} suggestions={lines} chosen={chosen} place={placeUnder(asked!.at, found.length, people ? FOOT : 0)} label={t(people ? "mention" : "channels")}
      foot={people ? t("canvasMentionTells") : undefined} onChoose={(at) => setChosen({ at, lit: true })} onPick={(one) => take(found.find((it) => it.id === one.token)!)} />
  );
}
