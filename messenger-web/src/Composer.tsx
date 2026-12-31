// The box a message is written in: its formatting tools above (Aa hides them),
// *bold* _italic_ ~struck~ `code` turning into their style as the closing mark
// is typed (a line's own marks: lineMarks.ts), its other tools below, Enter to
// send (never while a Korean, Chinese or Japanese word is still being put
// together), Shift+Enter for a new line or list item, and @ to call on someone
// — a list under the caret, ↑↓ to move, Enter or Tab to pick, Esc to close. It
// sends Block Kit's rich text with its text beside it (richtext.ts).
import { Boxes } from "@leafen/shared-web/boxFault";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import { useContext, useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type MutableRefObject, type ReactNode } from "react";

import { useBoxAddresses } from "./boxAddresses";
import { useBoxMentions } from "./boxMentions";
import { overLimit } from "./boxLimit";
import { useBoxLink } from "./boxLink";
import { pasted, typedIn } from "./boxPaste";
import { blankPressed, boxTaken, cardTaken, caretToEnd, giveBack, useComposing } from "./boxWords";
import { useChannelPlaced } from "./channelNames";
import type { Conversation, Person } from "./Frame";
import { ClipRecorder } from "./ClipRecorder";
import * as I from "./icons";
import { blockAt, caretInto, choose, emptyBox, ensureLines, insertWhole, kindOf, lineAt, markdown, textBeforeCaret, upFromField, type LineKind } from "./editing";
import { addDivider, lineKeys, setLineKind } from "./composerLines";
import { lineAfterWord, linesAtWord } from "./lineBreaks";
import { lineMark, undoneMark } from "./lineMarks";
import { plainOnceEmpty, toggleCode } from "./inlineCode";
import { CustomTime } from "./CustomTime";
import { clearOfCard } from "./earlyCard";
import { useBoxEmoji } from "./BoxEmoji";
import { FormatTools } from "./FormatTools";
import { LinksInBox } from "./LinksInBox";
import { upFromBox } from "./focusPlaces";
import { FailedLine } from "./FailedLine";
import { MostFiles } from "./MostFiles";
import { UploadPill } from "./UploadPill";
import { fromEditor, richBlocks, toEditor, toText } from "./richtext";
import { ComposerSend } from "./ComposerSend";
import type { Said } from "./scheduled";
import { ScheduledBar } from "./ScheduledBar";
import { IconButton } from "./ui";
import { AttachMenu } from "./AttachMenu";
import { useAttachments, type WaitingFile } from "./useAttachments";
import { InParts } from "./MenuParts";
import { BOX_TOOLS } from "./menuOrder";
import { TypingLine } from "./TypingLine";
import { CutLine, cutOff, sayCutOff } from "./CutLine";
import { asTyped } from "./composeTyping";
import { sayTyping } from "./typing";
import { UnsureNames } from "./UnsureNames";
import { useSuggestions } from "./useSuggestions";
import type { SentFile, ShownFile } from "./sendFiles";
import type { SlashBox } from "./slash";
import { SoundRecorder } from "./SoundRecorder";
import { PeopleContext } from "./usePeople";
import { phoneKeys, useNarrow } from "./phone";
import { useLine } from "./reach";
import type { Words } from "./words";
import type { Left } from "./wordsLeft";
import { useAlsoChannel } from "./useAlsoChannel";
import { useBoxDraft } from "./useBoxDraft";
import { failedAt, useBoxSend, type Failed, type MessageEdits, type ScheduledEdits, type Taken } from "./useBoxSend";
import { snippetKey } from "./snippetKeys";
import { prefNow, useMyPref } from "./myPrefs";
import { NewLineHint } from "./NewLineHint";
import { chipPressed, copyWhole } from "./simpleLink";
import { ShareGreeting } from "./ShareLink";
import { useBoxPlaceholder } from "./boxPlaceholder";

export type { Taken } from "./useBoxSend";

export function Composer(props: {
  t: Words;
  // Where it sends; none for a to-do's box.
  current?: Conversation;
  people: Person[];
  // Each answers what went wrong (null when it went), so what was written
  // comes back into the box when it didn't.
  onSend?: (text: string, alsoChannel: boolean, blocks?: string) => Promise<string | null> | void;
  // Sends a message with files put in the box (useAttachments); none: the
  // box takes no files.
  onSendFiles?: (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[], alsoChannel?: boolean) => Promise<string | null>;
  onSchedule?: (said: Said, at: Date) => Promise<string | null> | void;
  // What "/" lists and runs; none: a box that takes no commands.
  slash?: SlashBox;
  scheduled?: { at: Date; count: number };
  language?: string;
  thread?: boolean;
  // Opened to be written in: it has the caret at once.
  opensToWrite?: boolean;
  // What the empty box says, when not the conversation's own words.
  placeholder?: string;
  // The draft left here before (its rich text blocks), and where to keep
  // what is written as it changes — kept only once the drafts are known
  // (draftsKnown), so a draft not read yet is never written over.
  draft?: unknown;
  // The files the draft was left with, waiting in the box.
  draftFiles?: WaitingFile[];
  draftsKnown?: boolean;
  // Where the box writes (its conversation and thread), for what is told there later.
  place?: string;
  names?: Record<string, string>;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  /** Where this device keeps the words of a box that isn't a conversation's or a thread's, as they are typed. */
  onTyped?: (text: string, blocks: string, files: WaitingFile[]) => void;
  /** It writes a to-do its window saves: no headings or divider among its tools, and one that wasn't kept is said as that. */
  todo?: boolean;
  /** It is a window's field: onDraft is told as its words change, for the window's button to take. */
  field?: boolean;
  onSeeScheduled?: () => void;
  // ⌘Z in the empty box: the last message sent unsent.
  onUndoSend?: () => boolean;
  // A to-do's box: no headings or divider, below it only Aa, emoji and @, and
  // this word on its button in place of sending's.
  addLabel?: string;
  // A note sent by its window's own button (a forward's): below it only Aa,
  // emoji and @, and what it holds taken from here.
  takeRef?: MutableRefObject<(() => Taken) | null>;
  // More tools of the box's window's own (a workflow's values, a code
  // channel's files), each putting what it makes (HTML) where the caret
  // was, or files in the box; and whether the box opens with its formatting
  // tools away (Aa brings them).
  tools?: (insert: (html: string | string[]) => void, addFiles: (files: File[]) => void) => ReactNode;
  toolsAway?: boolean;
  // A message a workflow sends: no underline, headings or divider, nor @ below it, its window's own tools at the end there.
  lean?: boolean;
  // A scheduled message being edited: its button saves the changes (✓, Enter
  // too), its ▾ sends it now or keeps it as a draft.
  editing?: { onSave: ScheduledEdits; onSendNow: ScheduledEdits; onToDraft?: ScheduledEdits };
  // Whether a reply begins as one that goes to the channel too: a scheduled one, or an edit come back, does as it was
  // left.
  startsAlso?: boolean;
  // A sent message edited in place: the caret at its end, Cancel and Save
  // (Enter) on the right, its files in the box (draftFiles); a reply's, the
  // words that offer to send it to its channel too. wordsOnly: it is words
  // alone, and takes no files. onWords hears what it holds as that changes;
  // again: come back with what was left in it, it leaves the caret where it is.
  inlineEdit?: { onSave: MessageEdits; onCancel: () => void; also?: ReactNode; wordsOnly?: boolean; onWords?: (what: Left) => void; again?: boolean };
}) {
  const { t, current, people, onSend, onSchedule, scheduled, thread } = props;
  const language = props.language ?? "en";
  const [custom, setCustom] = useState(false);
  const also = useAlsoChannel(onSend, props.onSendFiles, props.onSchedule, props.startsAlso);
  // 환경설정 › 고급 "태그로 메시지 서식 지정": the tools away, the box's words
  // written with mrkdwn's marks (*bold*, _italic_…) as they are.
  const markup = useMyPref("format_markup") === "true";
  // The tools shown or not, as last asked for at this width: a phone's screen starts without them, a wider one with.
  const width = useNarrow() ? "phone" : "wide";
  const [asked, setAsked] = useState<{ phone?: boolean; wide?: boolean }>({});
  const showTools = asked[width] ?? (width === "wide" && !props.toolsAway && prefNow("format_markup") !== "true");
  const toolRange = useRef<Range | null>(null);

  const editor = useRef<HTMLDivElement>(null);
  // Whether a Korean, Chinese or Japanese word is being put together in the
  // box: its letters are the input method's until the word is done.
  const composing = useComposing();
  // The box's lines as the word now put together was begun, the caret's first.
  const wordLines = useRef<HTMLElement[]>([]);
  const [ready, setReady] = useState(false);
  // The first word is being put together: the box changes nothing about itself yet, but its button sends it. An
  // Android keyboard has all of a word so until a space.
  const [begun, setBegun] = useState(false);
  // How far over the most a message holds what is written is (0: not), said at the
  // box's corner.
  const [over, setOver] = useState(0);
  // Why the last send or schedule failed, what was written back in the box.
  const [failed, setFailed] = useState<Failed | null>(() => (props.place ? (failedAt.get(props.place) ?? null) : null));
  useEffect(() => {
    if (props.place) failedAt.delete(props.place);
  }, []);
  const suggest = useSuggestions({ t, editor, people, current, slash: props.slash, language, changed: (gone) => (setReady(!gone || hasContent()), keepDraft()) });
  const { picked, setPicked, pickedNow: pickedRef } = suggest;
  // 환경설정 › 언어 및 지역 "맞춤법 검사" (on as it comes).
  const spelled = useMyPref("spellcheck") !== "false";
  const editsFiles = Boolean(props.inlineEdit && !props.inlineEdit.wordsOnly);
  const attach = useAttachments({
    t, enabled: Boolean(props.onSendFiles || props.editing || editsFiles), place: props.place, draft: props.draftFiles, draftsKnown: props.draftsKnown, onKept: keepDraft,
    where: useChannelPlaced(current?.id ?? "") || undefined,
    onMost: () => setMost((times) => times + 1), onLeft: leftHere, onAtOnce: (files) => void shareNow(files),
  });
  // More files than a message takes were put in: said over Send for a moment, those before them in the box.
  const [most, setMost] = useState(0);
  // One that wasn't up is by now, or was taken out: there is nothing to say of it.
  useEffect(() => {
    if (!attach.failed) setFailed((now) => (now?.why === "upload_failed" ? null : now));
  }, [attach.failed]);
  const filesRef = useRef(attach.waiting);
  filesRef.current = attach.waiting;
  const kept = useBoxDraft({
    editor,
    composing,
    draft: props.draft,
    draftsKnown: props.draftsKnown,
    onDraft: props.onDraft, onTyped: props.onTyped, atOnce: props.field,
    place: props.place,
    names: props.names ?? {},
    picked: pickedRef,
    onPicked: (more) => setPicked((now) => ({ ...now, ...more })),
    files: () => filesRef.current(),
    hasContent,
    onFilled: () => (setReady(true), setOver(overLimit(editor.current, pickedRef.current))),
    onGone: emptied,
  });
  useBoxAddresses(editor);
  useBoxMentions(editor, picked);
  // A box gone with a word unfinished: what waited for it is done, as with a box gone.
  useEffect(() => () => composing.settled(), []);
  // Said by name where the box's other hooks, made before this one, call it.
  function keepDraft() {
    kept.keep();
    saysWords();
  }
  function saysWords() {
    if (!props.inlineEdit?.onWords || !editor.current) return;
    const elements = fromEditor(editor.current, pickedRef.current), text = toText(elements);
    props.inlineEdit.onWords({ text, blocks: text.trim() ? JSON.stringify([{ type: "rich_text", elements }]) : "", files: filesRef.current(), also: also.on });
  }
  // The words of a message that waited for its files as the page closed, above what is written since.
  function leftHere(blocks: string) {
    if (!editor.current) return;
    const { html, picked: more } = toEditor(richBlocks(JSON.parse(blocks)).flatMap((block) => block.elements), props.names ?? {});
    giveBack(editor.current, html, false);
    setPicked((now) => ({ ...more, ...now }));
    setReady(true);
    keepDraft();
  }
  // The box as its words are taken: sent from it, or gone from its draft elsewhere.
  function emptied() {
    const box = editor.current;
    setPicked({});
    suggest.clear();
    setReady(false);
    setBegun(false);
    setOver(0);
    setFailed(null);
    if (!box) return;
    boxTaken(box);
    emptyBox(box);
    keyboardAnew(box);
  }
  // The box as it opens: a message edited in place, or one opened to write in, takes the caret at its end.
  useEffect(() => {
    const box = editor.current;
    if (!box || !(props.inlineEdit || props.opensToWrite) || props.inlineEdit?.again) return;
    box.focus();
    ensureLines(box);
    caretToEnd(box);
  }, []);
  // The video clip's window, and why a sound couldn't be recorded.
  const [clipping, setClipping] = useState(false);
  const [recordWhy, setRecordWhy] = useState("");
  const everyone = useContext(PeopleContext).users;
  const me = everyone[people.find((person) => person.me)?.id ?? ""];
  // The empty box's words, a private channel's drawn with its lock (boxPlaceholder.tsx).
  const blank = useBoxPlaceholder({ t, language, current, thread: Boolean(thread), own: props.placeholder });
  const placeholder = blank.text;
  const alsoWords = props.inlineEdit ? props.inlineEdit.also : thread && current?.kind === "channel" && blank.also;
  // A conversation's own box, not a to-do's, a note's or a message's edited in place.
  const talks = !props.addLabel && !props.takeRef && !props.inlineEdit;
  // It writes in a conversation or a thread, whose message goes on without it.
  const waits = Boolean(props.place?.includes("|"));
  // What is written there can't be sent while the server isn't reached: it stays in the box.
  const stays = useLine() === "away" && talks && !props.editing;
  const emoji = useBoxEmoji({ t, editor, onPicked: () => (setReady(true), keepDraft()) });
  const { send, schedule, shareNow, giveRef, snippet } = useBoxSend({
    editor,
    settled: suggest.settled,
    setPicked,
    emptied,
    hasContent,
    composing,
    kept,
    keepDraft,
    files: () => filesRef.current(),
    attach,
    me: me?.id ?? "",
    alsoChannel: also.on,
    setReady,
    setOver,
    setFailed,
    setCustom,
    current,
    comment: thread && !current,
    place: props.place, waits,
    onSend: also.send,
    onSendFiles: also.sendFiles,
    onSchedule: also.schedule,
    onDraft: props.onDraft,
    slash: props.slash,
    takeRef: props.takeRef,
    field: props.field,
    editing: props.editing,
    inlineEdit: props.inlineEdit,
  });

  // Canvases and lists stand as cards under the words of a box that writes in a conversation (GivenInBox.tsx).
  const givesHere = onSend && !props.inlineEdit && current;

  // Asked under every key and letter: by the box's words as they are, never its layout, which would be laid out
  // there and then while an input method is between two keys (on Windows the first letter after a space or a break was lost).
  function hasContent(): boolean {
    const box = editor.current;
    return Boolean(box && ((box.textContent ?? "").replace(/\u200b/g, "").trim() || box.querySelector('[data-kind="divider"]')));
  }

  // One of the box's formatting commands, on what is chosen.
  function format(command: string, value?: string) {
    editor.current?.focus();
    document.execCommand(command, false, value);
    setReady(hasContent());
  }

  const link = useBoxLink({ t, editor, changed: () => setReady(hasContent()) });

  // Where the caret was as the box was left, for what its window's tools put in (several: a line each).
  function insertTool(html: string | string[]) {
    const box = editor.current;
    if (!box) return;
    const left = toolRange.current;
    box.focus();
    ensureLines(box);
    if (left && box.contains(left.startContainer)) choose(left);
    else if (box.lastElementChild instanceof HTMLElement) caretInto(box.lastElementChild);
    [html].flat().forEach((one, at) => (at > 0 && document.execCommand("insertParagraph"), insertWhole(one)));
    setReady(true);
    keepDraft();
  }

  // The box's "/" button: what it lists, when nothing is written yet.
  function slashHere() {
    const box = editor.current;
    if (!box || hasContent()) return;
    box.focus();
    ensureLines(box);
    document.execCommand("insertText", false, "/");
  }

  // The caret's line made a kind (or plain again), a divider under it,
  // inline code around what is chosen (composerLines.ts).
  function setKind(kind: LineKind) {
    if (!editor.current) return;
    setLineKind(editor.current, kind);
    setReady(hasContent());
  }
  function divider() {
    if (!editor.current) return;
    addDivider(editor.current);
    setReady(true);
  }
  function inlineCode() {
    if (!editor.current) return;
    toggleCode(editor.current);
    setReady(hasContent());
    keepDraft();
  }

  // put: what the input method put in, its word done.
  function lookForMention(event?: FormEvent<HTMLDivElement>, put?: string) {
    const box = editor.current, typed = event?.nativeEvent as InputEvent | undefined;
    if (!box) return;
    if (!props.editing && !props.inlineEdit) sayTyping(props.place);
    // While a word is being put together, nothing about the box changes:
    // its letters stay where the input method has them, and the screen
    // around it stays as it is — moved, styled or redrawn, the word would end
    // half made (안녕 coming out as ㅇ ㅏ녕). All of it catches up once the
    // word is done (compositionend). This device alone has it as it is,
    // for a browser killed in the middle of it.
    if (composing.now() || imeComposing(typed)) return (kept.making(), saysWords(), setBegun(hasContent()));
    setBegun(false);
    if (event) composing.settled();
    ensureLines(box);
    lineAfterWord(box, wordLines.current.splice(0));
    if (/^delete/.test(typed?.inputType ?? "")) plainOnceEmpty(box);
    if (!markup && !lineMark(box, typed)) markdown(box, typed);
    asTyped(box, typed);
    setReady(hasContent());
    setOver(overLimit(box, pickedRef.current));
    keepDraft();
    suggest.look(textBeforeCaret(box), typedIn(typed) ?? put);
  }

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    // Enter while a Korean, Chinese or Japanese word is still being put
    // together ends the word; it does not send (keyCode 229 is a browser's
    // "the input method has this key").
    if (imeComposing(event)) return;
    if (suggest.keyDown(event) || undoneMark(event, editor.current)) return;
    if (snippet && snippetKey(event.nativeEvent)) return void (event.preventDefault(), snippet());
    // Which Enter sends (환경설정 › 고급): in a code block, ⇧Enter when the
    // reader chose so; with Enter for a new line, ⌘Enter; else Enter alone —
    // ⌥Enter starts a new line as ⇧Enter does —, none on a phone, whose return
    // starts a new line (phoneKeys).
    const inCode = prefNow("code_enter_newline") === "true" && editor.current !== null && kindOf(lineAt(editor.current)) === "pre";
    const sends = fieldEnter(event) && !phoneKeys() && (inCode ? event.shiftKey : prefNow("enter_newline") === "true" ? event.metaKey || event.ctrlKey : !event.shiftKey && !event.altKey);
    if (sends) {
      event.preventDefault();
      // Asked anew: the server may be reached since the box was drawn, or not be any more.
      if (talks && !props.editing && cutOff()) return hasContent() || attach.has ? sayCutOff(t) : undefined;
      send();
      return;
    }
    if ((event.metaKey || event.ctrlKey) && !event.shiftKey && (event.code === "KeyZ" || event.key === "z") && !hasContent() && props.onUndoSend?.()) return void event.preventDefault();
    // ↑ in the empty box of a conversation or a thread: the last message gets the focus; ⌘↑: one's own last is edited.
    const up = current && (props.editing || props.place?.includes("|")) ? upFromField(event, hasContent(), editor.current) : null;
    if (up !== null && upFromBox(editor.current, up)) return void event.preventDefault();
    lineKeys(event, editor.current, { format, setKind, inlineCode, link: link.open, kept: keepDraft });
  }

  return (
    <>
    {scheduled && <ScheduledBar t={t} language={language} {...scheduled} onSee={props.onSeeScheduled} />}
    <div
      className="m-composer"
      ref={clearOfCard} onMouseDown={(event) => blankPressed(event, editor.current)}
      onDragOver={(event) => attach.enabled && event.dataTransfer.types.includes("Files") && event.preventDefault()}
      onDrop={(event) => {
        suggest.given();
        if (!attach.enabled || event.dataTransfer.files.length === 0) return;
        event.preventDefault();
        const files = [...event.dataTransfer.files];
        if (event.shiftKey && talks && !thread && props.onSendFiles) void shareNow(files);
        else attach.add(files);
      }}
    >
      {failed && <FailedLine t={t} {...failed} todo={Boolean(props.addLabel || props.todo)} onClose={() => setFailed(null)} />}
      <Boxes>
        {suggest.list}
        <FormatTools
          t={t}
          hidden={!showTools} plain={Boolean(props.addLabel || props.todo || props.lean)} lean={props.lean}
          kind={() => (editor.current ? blockAt(editor.current) : "p")}
          format={format} setKind={setKind}
          inlineCode={inlineCode}
          divider={divider}
          link={link.open}
        />
      </Boxes>
      {current?.kind === "channel" && !thread && !ready && !props.editing && !props.inlineEdit && (
        <ShareGreeting t={t} channel={current.id} box={editor} onFilled={() => (setReady(true), keepDraft())} />
      )}
      <div
        ref={editor}
        dir={ready ? "auto" : undefined}
        className={`m-editor${ready ? "" : " m-blank"}`}
        contentEditable
        spellCheck={spelled}
        role="textbox"
        aria-multiline="true"
        aria-label={placeholder}
        data-placeholder={blank.drawn ? undefined : placeholder}
        onKeyDown={onKeyDown}
        onMouseDown={(event) => chipPressed(event.nativeEvent, event.currentTarget)} onClick={(event) => chipPressed(event.nativeEvent, event.currentTarget)}
        onFocus={() => editor.current && ensureLines(editor.current)}
        onInput={lookForMention}
        onCompositionStart={() => ((wordLines.current = linesAtWord(editor.current)), composing.begun())}
        onCompositionEnd={(event) => {
          composing.done(event.data);
          lookForMention(undefined, event.data);
        }}
        onBlur={() => {
          const selection = window.getSelection();
          if (props.tools && selection?.rangeCount && editor.current?.contains(selection.anchorNode)) toolRange.current = selection.getRangeAt(0).cloneRange();
        }}
        onCopy={(event) => copyWhole(event.clipboardData, pickedRef.current) && event.preventDefault()}
        onCut={(event) => {
          if (!copyWhole(event.clipboardData, pickedRef.current)) return;
          event.preventDefault();
          document.execCommand("delete");
        }}
        onPaste={(event) => pasted(event, { markup, given: suggest.given, bring: suggest.bring, files: attach.enabled ? attach.add : undefined })}
      />
      <UnsureNames t={t} editor={editor} names={suggest.unsure} onAsk={suggest.askAgain} />
      {blank.drawn}
      {recordWhy && (
        <p className="m-record-why" role="alert">
          {recordWhy} <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setRecordWhy("")}><I.Close size={12} /></button>
        </p>
      )}
      <UploadPill t={t} place={attach.place} box={editor} />
      {most > 0 && <MostFiles key={most} t={t} box={editor} onGone={() => setMost(0)} />}
      <div className="m-box-cards" {...cardTaken(editor)}>
        {attach.cards}
        <LinksInBox t={t} box={editor} current={givesHere || undefined} names={props.names ?? {}} me={me?.id ?? ""} put={attach.given} giveRef={giveRef} onChanged={keepDraft} />
      </div>
      {alsoWords && (
        <label className="m-also">
          <input type="checkbox" checked={also.on} onChange={(event) => also.set(event.target.checked)} />
          <span>{alsoWords}</span>
        </label>
      )}
      {over > 0 && <span className="m-over" role="status">-{over.toLocaleString(language)}</span>}
      <div className="m-composer-bottom" role="toolbar" aria-label={t("toolsBox")}>
        <InParts list={BOX_TOOLS} between={<span className="m-composer-sep" />} shown={{
          attach: (snippet || props.editing || editsFiles) && (
            <AttachMenu {...{ t, language, attach }} names={props.names ?? {}} me={me?.id ?? ""} box={editor} asCards={Boolean(givesHere)}
              onSnippet={snippet} filesOnly={Boolean(props.inlineEdit)} onPut={() => (setReady(true), keepDraft())} />
          ),
          format: !markup && <IconButton label={t("formatting")} onClick={() => setAsked({ ...asked, [width]: !showTools })}><I.Formatting size={18} /></IconButton>,
          emoji: emoji.button,
          mention: !props.inlineEdit && !props.lean && (
            <IconButton
              label={t("mention")}
              onClick={() => {
                const box = editor.current;
                if (!box) return;
                box.focus();
                ensureLines(box);
                // "@" where the caret is, after a space if it follows a word.
                const before = window.getSelection()?.anchorNode?.textContent?.slice(0, window.getSelection()?.anchorOffset) ?? "";
                document.execCommand("insertText", false, before && !/\s$/.test(before) ? " @" : "@");
              }}
            >
              <I.At size={18} />
            </IconButton>
          ),
          own: props.tools?.(insertTool, attach.add),
          slash: talks && <IconButton label={t("shortcuts")} onClick={props.slash && slashHere}><I.Slash size={18} /></IconButton>,
          video: talks && <IconButton label={t("clip")} onClick={props.onSendFiles && (() => setClipping(true))}><I.Video size={18} /></IconButton>,
          audio: talks && (props.onSendFiles ? <SoundRecorder t={t} onDone={attach.addClip} onFailed={setRecordWhy} /> : <IconButton label={t("audioClip")}><I.Mic size={18} /></IconButton>),
        }} />
        <ComposerSend
          t={t}
          language={language}
          kind={props.inlineEdit ? "inline" : props.addLabel ? "todo" : props.takeRef ? "note" : props.editing ? "scheduled" : "message"}
          ready={(ready || begun || attach.has) && (!attach.busy || waits) && over === 0 && !stays}
          addLabel={props.addLabel}
          canSchedule={Boolean(onSchedule)} canDraft={Boolean(props.editing?.onToDraft)}
          onSend={(how) => void send(how)}
          onSchedule={(at) => void schedule(at)}
          onCustomTime={() => setCustom(true)} picking={custom}
          onCancel={props.inlineEdit?.onCancel}
        />
      </div>
      {!props.editing && !props.inlineEdit && <TypingLine t={t} place={props.place} names={props.names ?? {}} />}
      {talks && <CutLine t={t} written={ready || begun || attach.has} />}
      {(ready || props.editing) && !thread && talks && <NewLineHint t={t} />}
      <Boxes>
        {emoji.picker}
        {link.dialog}
        {clipping && <ClipRecorder t={t} me={{ name: me?.profile?.real_name ?? "", photo: me?.profile?.image_512 }} onClose={() => setClipping(false)} onDone={attach.addClip} />}
        {custom && (
          <CustomTime
            t={t}
            language={language}
            maxDays={120}
            onClose={() => setCustom(false)}
            onPick={(at) => schedule(at)}
          />
        )}
      </Boxes>
    </div>
    </>
  );
}
