// The box's suggestions: "/" at its start lists the workspace's workflows and
// the commands — what the reader may do (slashActions.ts) —; ":" and two
// letters of a name list emoji (a whole ":name:" typed becomes its emoji), "@"
// lists the workspace's people, its user groups — not to a guest, who may
// mention none, and to a frontline member those they are in (guest.ts) — and
// @here, @channel in a channel, said off where the reader may not call them (a
// pick then puts their words alone), in the order of mentionOrder.ts, "#" the
// channels one is in and those put away, opened last first (a name two go by with its workspace's after it); ↑↓ move,
// Enter or Tab pick, Esc closes. The names picked are kept for the rich text the box sends
// (picked: the words shown → the token sent); one typed whole is picked too, where it is one's alone (namesTyped.ts).
import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";
import { foldedWords, nameForm, nameHolds } from "@leafen/shared-web/soNamed";
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useRef, useState, type CSSProperties, type KeyboardEvent, type RefObject } from "react";

import { callMethod, list } from "./api";
import { channelNameNow } from "./channelNames";
import { FRESH, stepped } from "./chosenRow";
import { toneTyped } from "./composeTyping";
import { choose, insertEmoji, selectBefore } from "./editing";
import { emojiCalled, noteUsed, skinTone, tonedChar, tonedName } from "./emoji";
import { EMOJI_LETTER } from "./emojiNames";
import { nearEmoji } from "./emojiNear";
import { markBegun, nameTyped, type Called } from "./namesTyped";
import { useSignedInID } from "./kept";
import type { Conversation, Person } from "./Frame";
import { openedLast } from "./forwardOrder";
import { inMentionOrder, noteCalled, withCalls } from "./mentionOrder";
import type { SlashBox } from "./slash";
import { useSlashMay } from "./slashActions";
import { archivedPicks, channelPicks } from "./sidebar";
import type { Unsure } from "./UnsureNames";
import { SuggestList, type Suggestion } from "./SuggestList";
import { suggestPlace } from "./suggestPlace";
import { useChannelRules } from "./channelRules";
import { useFrontline, useGuest } from "./guest";
import { enabledGroups } from "./usergroups";
import type { Words } from "./words";
import { allNames, callsOn, personCalled, soCalledFirst } from "./peopleNames";
import { namesIn, pickedAs } from "./richtext";

// A ":name:" whole before the caret, and one begun with two letters or more.
const WHOLE_EMOJI = new RegExp(`(?:^|\\s):(${EMOJI_LETTER}{1,30})(?:::skin-tone-([2-6]))?:$`, "u");
const EMOJI_BEGUN = new RegExp(`(?:^|\\s):(${EMOJI_LETTER}{2,30})$`, "u");

// The most lines a list has; how wide it is, and how wide it grows for what its lines say.
const MOST_LINES = 25;
const WIDE = 420;
const WIDEST = 540;

export function useSuggestions(o: {
  t: Words;
  editor: RefObject<HTMLDivElement | null>;
  people: Person[];
  current?: Conversation;
  // The box changed by a pick: it holds something now, and keeps its draft.
  changed: (gone?: boolean) => void;
  // What "/" lists, and a workflow picked of it started; the screen's language it sorts by.
  slash?: SlashBox;
  language?: string;
}) {
  const [picked, setPicked] = useState<Record<string, string>>({});
  const [suggestions, setSuggestions] = useState<Suggestion[]>([]);
  const [chosen, setChosen] = useState(FRESH);
  const [place, setPlace] = useState<CSSProperties | undefined>();
  const query = useRef("");
  // The names picked as of now, between two drawings too; and whether one typed is being written as it is shown.
  const pickedNow = useRef(picked);
  pickedNow.current = picked;
  const placing = useRef(false);
  // The name being typed by hand, from its mark to the caret; null once something else is put in, or written elsewhere.
  const typed = useRef<Range | null>(null), giving = useRef(false);
  // Those typed that are several people's or channels', and the one whose list was opened again.
  const [unsure, setUnsure] = useState<Unsure[]>([]), asked = useRef<Unsure | null>(null);
  // What stands before the caret while somebody is being called on ("" while nobody is), and who the channel has.
  const calling = useRef("");
  const inside = useRef<{ channel: string; ids: Set<string> } | null>(null);
  const guest = useGuest();
  const frontline = useFrontline();
  // What "/" offers them, as their screens' menus do.
  const may = useSlashMay();
  const me = useSignedInID();
  const { mayCall } = useChannelRules(o.current?.kind === "channel" ? o.current.id : undefined);

  /** The list let go of: who is in the channel, answered later, doesn't bring it back. */
  function close() {
    calling.current = "";
    setSuggestions([]);
  }

  /** A list shown at the mark so many letters before the caret, its first line chosen. */
  function show(found: Suggestion[], typed: number) {
    setSuggestions(found);
    setChosen(FRESH);
    if (found.length > 0) setPlace(suggestPlace(typed, found.length, WIDE, WIDEST));
  }

  // Who and what the reader may call on here, as the list has them.
  const groupsHere = () => (guest ? [] : enabledGroups().filter((one) => !frontline || one.users?.includes(me)));
  const callsHere = () => (o.current?.kind !== "channel" ? [] : (["here", "channel"] as const));
  const called = (mark: "@" | "#"): Called[] => mark === "#"
    ? [...channelPicks(), ...archivedPicks()].map(({ id, name }) => ({ said: [name], name, token: `<#${id}>` }))
    : [
        ...o.people.map((person) => ({ said: allNames(person), name: person.name, token: `<@${person.id}>` })),
        ...groupsHere().map(({ id, handle, name }) => ({ said: [handle, name], name: handle, token: `<!subteam^${id}>` })),
        ...callsHere().filter((word) => mayCall[word] !== false).map((word) => ({ said: [word], name: word, token: `<!${word}>` })),
      ];

  /** Where the name being typed by hand stands, from its mark to the caret, null with the caret gone from it; put: what
   * typing just put in. */
  function typing(put?: string): { node: Text; at: number; caret: number } | null {
    const selection = window.getSelection(), node = selection?.anchorNode, box = o.editor.current;
    if (node && box?.contains(node)) {
      const caret = selection!.anchorOffset, words = node instanceof Text && selection!.isCollapsed && !node.parentElement?.closest('a, code, [data-kind="pre"]');
      const begun = put && words ? markBegun(put) : -1, was = typed.current;
      if (words && begun >= 0) markAt(node, caret - put!.length + begun, caret);
      else if (words && was?.startContainer === node && caret > was.startOffset) was.setEnd(node, caret);
      else if (put) typed.current = null;
      else return null;
    }
    const range = typed.current, there = range?.startContainer;
    return range && there instanceof Text && box?.contains(there) && /^[@#]/.test(range.toString()) ? { node: there, at: range.startOffset, caret: range.endOffset } : null;
  }
  function markAt(node: Text, at: number, caret: number) {
    typed.current = document.createRange();
    typed.current.setStart(node, Math.max(0, at));
    typed.current.setEnd(node, caret);
  }

  /** Picks the name typed whole before the caret, written as it is shown; the caret stays where it was. */
  function pickTyped(put: string) {
    const now = typing(put), words = now?.node.data.slice(0, now.caret) ?? "";
    const name = now && nameTyped(words, now.at, called);
    if (!now || !name) return;
    const { node, at, caret } = now, { end, one } = name;
    // Several people's or channels' is asked about where it stands.
    if (!one) return askOf(node, at, end);
    const hash = words[at] === "#", key = pickedAs(pickedNow.current, hash ? `#${one.name}` : one.name, one.token);
    const said = hash ? key : `@${key}`, was = words.slice(at, end);
    if (was === said && pickedNow.current[key] === one.token) return;
    if (was !== said) {
      const range = document.createRange(), after = caret - end;
      range.setStart(node, at);
      range.setEnd(node, end);
      choose(range);
      placing.current = true;
      document.execCommand("insertText", false, said);
      placing.current = false;
      const selection = window.getSelection(), there = selection?.anchorNode;
      if (there instanceof Text) {
        const caretNow = Math.min(selection!.anchorOffset + after, there.length);
        markAt(there, selection!.anchorOffset - said.length, caretNow);
        selection!.collapse(there, caretNow);
      }
    }
    add(key, one.token);
    o.changed();
  }
  function askOf(node: Text, at: number, end: number) {
    const range = document.createRange(), said = node.data.slice(at, end);
    range.setStart(node, at);
    range.setEnd(node, end);
    setUnsure((now) => (now.some((one) => one.range.startContainer === node && one.range.startOffset === at && one.said === said) ? now : [...now, { range, said }]));
  }
  /** One of them pressed: the list of whom it may be opens at it, the caret after it. */
  function askAgain(one: Unsure) {
    const { startContainer: node, startOffset: at, endOffset: end } = one.range;
    if (!(node instanceof Text)) return;
    o.editor.current?.focus();
    window.getSelection()?.collapse(node, end);
    markAt(node, at, end);
    look(one.said);
    asked.current = one;
  }
  function add(name: string, token: string) {
    pickedNow.current = { ...pickedNow.current, [name]: token };
    setPicked((now) => ({ ...now, [name]: token }));
  }

  /** What a mention copied stands as here, kept as picked: whom the reader may call on, as the list has them, and any
   * channel they see. null for another, whose words it stays. */
  function bring(token: string): string | null {
    const hash = token.startsWith("<#"), name = hash ? channelNameNow(token.slice(2, -1)) : called("@").find((one) => one.token === token)?.name;
    if (!name) return null;
    const key = pickedAs(pickedNow.current, hash ? `#${name}` : name, token);
    add(key, token);
    return hash ? key : `@${key}`;
  }

  /** Puts something in the box that nobody types: it calls on no one who isn't called on there already. */
  function given(put?: () => void) {
    typed.current = null;
    const there = new Set<string>(), walker = o.editor.current && document.createTreeWalker(o.editor.current, NodeFilter.SHOW_TEXT);
    for (let node = walker?.nextNode(); node; node = walker!.nextNode()) {
      const words = node.textContent ?? "";
      for (const { at, end } of namesIn(words, pickedNow.current)) there.add(words.slice(words[at] === "#" ? at : at + 1, end));
    }
    const standing = Object.fromEntries(Object.entries(pickedNow.current).filter(([name]) => there.has(name)));
    setPicked((pickedNow.current = standing));
    giving.current = true;
    put?.();
    giving.current = false;
  }

  /** Looks at the words before the caret after the box changed; put: what typing put in, null for any other change. */
  function look(before: string, put: string | null = null) {
    const box = o.editor.current;
    if (!box || placing.current) return;
    asked.current = null;
    if (put && !giving.current) pickTyped(put);
    // A whole ":name:" typed becomes its emoji as its closing colon is, and takes the skin tone typed right after it.
    const whole = WHOLE_EMOJI.exec(before), tone = Number(whole?.[2] ?? 1);
    const named = whole ? emojiCalled(whole[1]) : undefined;
    if (toneTyped(box)) {
      setSuggestions([]);
      o.changed();
      return;
    }
    if (whole && named && selectBefore(box, whole[0].trimStart().length)) {
      insertEmoji(tonedChar(named, tone), tonedName(named, tone), named.picture);
      noteUsed(named.name);
      setSuggestions([]);
      o.changed();
      return;
    }
    // ":" and two letters of a name list emoji: each in the reader's skin tone,
    // which a pick puts in (a whole ":name:" typed stays without); its name
    // shown, and noted as used, bare.
    const colon = EMOJI_BEGUN.exec(before);
    if (colon) {
      query.current = colon[1];
      const { tone } = skinTone();
      show(nearEmoji(colon[1], MOST_LINES).map(({ emoji, name, at }) => ({
        name, typed: at, token: emoji.name, emoji: { ...emoji, char: tonedChar(emoji, tone), name: tonedName(emoji, tone) },
      })), colon[1].length);
      return;
    }
    // "/" and the words of a line's name, which may be several.
    const command = o.slash && /^\u200b?\/((?:[^\s/][^\n/]{0,80})?)$/.exec(before);
    if (command) {
      query.current = command[1]!;
      setSuggestions(
        o.slash!.list(command[1]!, o.language ?? "en", may).map((slash) => {
          const { workflow, shortcut, name, action } = slash;
          if (shortcut) return { name, token: `${shortcut.app_id} ${shortcut.callback_id}`, slash };
          if (action) return { name, token: `do ${name}`, slash };
          return { name: workflow ? name : `/${name}`, token: workflow ?? `/${name}`, slash };
        }),
      );
      setChosen(FRESH);
      return;
    }
    const hash = /(?:^|[\s([{"'“‘「『（])#([^\s#]{0,80})$/u.exec(before);
    if (hash) {
      query.current = hash[1]!;
      const wanted = nameForm(hash[1]!);
      const found = openedLast([...channelPicks(), ...archivedPicks()].filter((one) => nameHolds(one.name, wanted)), (one) => one.id);
      const begins = (one: (typeof found)[number]) => nameForm(one.name).startsWith(wanted);
      const called = soCalledFirst([...found.filter(begins), ...found.filter((one) => !begins(one))], wanted).slice(0, MOST_LINES);
      show(called.map((channel) => ({ name: channel.name, token: `<#${channel.id}>`, channel })), hash[1]!.length);
      return;
    }
    // "@" and a name, its words too; one picked already, with what is written after it, isn't called on again.
    const match = /(?:^|[\s([{"'“‘「『（])@((?:[^\s@][^@\n]{0,60})?)$/u.exec(before);
    if (!match || Object.keys(pickedNow.current).some((name) => match[1]!.startsWith(`${name} `) && !longer(match[1]!))) return close();
    if (calling.current === "" && o.current) void readInside(o.current.id);
    calling.current = before;
    query.current = match[1]!;
    const wanted = foldedWords(match[1]!);
    const found = o.people.flatMap((person) => {
      const called = personCalled(person, wanted);
      return called === null ? [] : [{ person, called, outside: outside(person) }];
    });
    const people = inMentionOrder(found).map(({ person, outside }): Suggestion => ({ name: person.name, token: `<@${person.id}>`, person, outside }));
    const groups = groupsHere()
      .filter((group) => callsOn([group.handle, group.name], wanted) !== null)
      .map((group): Suggestion => ({ name: group.handle, token: `<!subteam^${group.id}>`, group }));
    const calls = callsHere()
      .filter((word) => callsOn([word], wanted) === 0)
      .map((word): Suggestion => ({ name: word, token: `<!${word}>`, call: { word, off: mayCall[word] === false } }));
    // What @here and @channel do is read whole where it fits.
    show(withCalls(people, calls, groups, match[1]!, MOST_LINES), match[1]!.length);
  }

  // Whether what is typed begins a longer name than one picked already: Tester, picked, is where Tester B begins.
  const longer = (typed: string) => called("@").some(({ said }) => said.some((name) => name.length > typed.trimEnd().length && name.toLowerCase().startsWith(typed.toLowerCase())));

  // Who is in the channel written to, read as a mention begins there: the list says who isn't, and has them last.
  async function readInside(channel: string) {
    const ids = list<string>(await callMethod("conversations.members", { channel }), "members");
    if (!ids) return;
    inside.current = { channel, ids: new Set(ids) };
    if (calling.current) look(calling.current);
  }
  const outside = (person: Person) => Boolean(o.current) && inside.current?.channel === o.current!.id && !inside.current.ids.has(person.id);

  function pick(suggestion: Suggestion) {
    const box = o.editor.current;
    if (!box) return;
    // A workflow or a shortcut picked starts; a command takes the place of what was typed,
    // for what it takes to be written after it.
    if (suggestion.slash) {
      const { workflow, shortcut, name, action } = suggestion.slash;
      if (selectBefore(box, query.current.length + 1)) {
        if (workflow || shortcut || action) document.execCommand("delete");
        // A command picked is followed by a space, whatever it takes after it.
        else document.execCommand("insertText", false, `/${name} `);
      }
      setSuggestions([]);
      o.changed(Boolean(workflow || shortcut || action));
      if (workflow) o.slash?.start(workflow);
      if (shortcut) o.slash?.shortcut(shortcut);
      action?.();
      return;
    }
    // Only "@" (or ":") and what was typed after it give way, so the line
    // keeps its styles.
    if (suggestion.emoji) {
      if (selectBefore(box, query.current.length + 1)) insertEmoji(suggestion.emoji.char, suggestion.emoji.name, suggestion.emoji.picture);
      noteUsed(suggestion.token);
      setSuggestions([]);
      o.changed();
      return;
    }
    // A channel is "#name" in the box, a person or a group "@name"; a call
    // that is off there its words alone, calling no one.
    const shown = suggestion.channel ? `#${suggestion.name}` : suggestion.name;
    const named = suggestion.call?.off ? shown : pickedAs(pickedNow.current, shown, suggestion.token);
    // A space there already is the one after it.
    const caret = window.getSelection(), spaced = caret?.anchorNode instanceof Text && /^[ \u00a0]/.test(caret.anchorNode.data.slice(caret.anchorOffset));
    if (selectBefore(box, query.current.length + 1)) document.execCommand("insertText", false, `${suggestion.channel ? "" : "@"}${named}${spaced ? "" : " "}`);
    if (spaced) window.getSelection()?.modify("move", "forward", "character");
    asked.current = null;
    keyboardAnew(box);
    if (!suggestion.call?.off) add(named, suggestion.token);
    if (suggestion.person) noteCalled(suggestion.person.id);
    close();
    o.changed();
  }

  /** Takes a key while the list is open; true when it did. */
  function keyDown(event: KeyboardEvent<HTMLDivElement>): boolean {
    if (suggestions.length === 0) return false;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : -1;
      // "/" lights its first line whole at once: an arrow goes on from it.
      setChosen((now) => stepped(suggestions[0]?.slash ? { ...now, lit: true } : now, step, suggestions.length));
      return true;
    }
    if (fieldEnter(event) || event.key === "Tab") {
      // A command written whole is run, not picked again.
      const slash = suggestions[chosen.at]?.slash;
      if (fieldEnter(event) && slash && !slash.workflow && !slash.shortcut && slash.name === query.current.toLowerCase()) {
        setSuggestions([]);
        return false;
      }
      event.preventDefault();
      pick(suggestions[chosen.at]!);
      return true;
    }
    if (event.key === "Escape") {
      event.preventDefault();
      close();
      // One asked again and let be is words.
      const letBe = asked.current;
      if (letBe) setUnsure((now) => now.filter((one) => one !== letBe));
      asked.current = null;
      return true;
    }
    return false;
  }

  /** The names picked, with the one typed whole right before the caret as it is sent. */
  function settled(): Record<string, string> {
    const now = typing(), words = now?.node.data ?? "";
    if (!now) return pickedNow.current;
    const after = document.createRange();
    after.setStart(now.node, now.caret);
    after.setEndAfter([...o.editor.current!.childNodes].find((line) => line.contains(now.node)) ?? now.node);
    const { end, one } = nameTyped(words.slice(0, now.caret), now.at, called, after.toString().replace(/\u200b/g, "")) ?? {};
    if (!one || end !== now.caret) return pickedNow.current;
    const key = words.slice(words[now.at] === "#" ? now.at : now.at + 1, end);
    return (pickedNow.current[key] ?? one.token) === one.token ? { ...pickedNow.current, [key]: one.token } : pickedNow.current;
  }

  const shown = suggestions.length > 0 ? <SuggestList t={o.t} suggestions={suggestions} chosen={chosen} place={place} onChoose={(at) => setChosen({ at, lit: true })} onPick={pick} /> : null;
  return { picked, pickedNow, setPicked, unsure, askAgain, settled, given, bring, look, keyDown, clear: () => (close(), setUnsure([])), list: shown };
}
