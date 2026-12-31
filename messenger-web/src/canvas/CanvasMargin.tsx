// A canvas's right margin: at the end of a block the emoji put on it and how
// many — pressed, each with who put it there, and putting on another —, and how
// many comments it has — a clock where only one of the reader's own waits to be
// made —; or, the pointer or the caret on it, a button for each that puts the
// first. Nothing comes in at the right of what is there already: a button stays
// where it was reached for.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useRef, useState, type RefObject } from "react";

import type { Talk } from "../Comments";
import { EmojiFace } from "../EmojiFace";
import * as I from "../icons";
import { narrow } from "../phone";
import { ReactionPill } from "../Reactions";
import { InPlace } from "../Under";
import type { Words } from "../words";
import { caretNow } from "./caretNow";
import type { Talking } from "./CanvasTalks";
import { saidKey, type Said } from "./talkWords";
import { toolsOver } from "./TextTools";
import { caretBlock, wordsOf, type Over } from "./useBlockOver";
import type { Reacted } from "./useCanvasReactions";

/** Words an emoji is being picked for, and where the pick stands. */
export type Reacting = { anchor: string; quote: string; at: DOMRect } | null;

export function CanvasMargin(props: {
  t: Words;
  editor: Editor;
  box: RefObject<HTMLDivElement | null>;
  over: Over | null;
  me: string;
  // Whether the reader may comment and react, not only look.
  says: boolean;
  talks: Talk[];
  // The threads with something the reader hasn't read.
  unread: string[];
  // The comments of the reader's own waiting to begin a thread.
  waiting: { anchor: string; quote?: string }[];
  talking: Talking;
  onOpen: (talking: Talking) => void;
  reactions: Reacted[];
  onReact: (one: { anchor: string; name: string; quote: string }) => void;
  reacting: Reacting;
  onReacting: (reacting: Reacting) => void;
}) {
  const { t, editor, box, over, reactions, reacting } = props;
  const open = props.talks.filter((talk) => !talk.first.resolved && talk.first.anchor);
  const [places, setPlaces] = useState<Record<string, number>>({});
  const [seeing, setSeeing] = useState("");
  // The line written on, still while a button beside it has the focus.
  const written = useRef("");
  const caret = useEditorState({
    editor,
    selector: ({ editor: now }) => {
      if (now.isFocused || !now.state.selection.empty) written.current = now.isEditable ? caretBlock(now) : "";
      return written.current;
    },
  });
  // The bar over the words chosen has the same, and lies over what is near it.
  const choosing = useEditorState({ editor, selector: ({ editor: now }) => toolsOver(now) }) || undefined;
  const held = [...open.map((talk) => talk.first.anchor), ...reactions.map((one) => one.anchor), ...props.waiting.map((one) => one.anchor).filter(Boolean)];
  const anchors = [...new Set([...held, ...(caret && props.says ? [caret] : [])])].join(",");
  // Where each such block stands, as the canvas changes under them.
  useEffect(() => {
    const page = box.current;
    if (!page || !anchors) return setPlaces({});
    const look = () => {
      const from = page.getBoundingClientRect().top - page.scrollTop;
      const next: Record<string, number> = {};
      for (const anchor of anchors.split(",")) {
        const block = page.querySelector(`[data-id="${CSS.escape(anchor)}"]`);
        if (block) next[anchor] = block.getBoundingClientRect().top - from;
      }
      setPlaces(next);
    };
    look();
    const sized = new ResizeObserver(look);
    sized.observe(editor.view.dom);
    editor.on("update", look);
    return () => {
      sized.disconnect();
      editor.off("update", look);
    };
  }, [editor, box, anchors]);
  // The words commented or reacted on, and those a comment is being written or an emoji picked for.
  const { talking } = props;
  const lit = talking && typeof talking === "object" && "talk" in talking ? talking.talk : "";
  const said: Said[] = [
    ...open.map(({ first }) => ({ anchor: first.anchor!, quote: first.quote ?? "", talk: first.id, rest: first.id !== lit })),
    ...reactions.map((one) => ({ anchor: one.anchor, quote: one.quote, talk: "", reacted: one.anchor !== seeing })),
  ];
  if (talking && typeof talking === "object" && "anchor" in talking) said.push({ anchor: talking.anchor, quote: talking.quote, talk: "" });
  if (reacting) said.push({ anchor: reacting.anchor, quote: reacting.quote, talk: "" });
  const saying = JSON.stringify(said);
  useEffect(() => {
    if (!editor.isDestroyed) editor.view.dispatch(editor.state.tr.setMeta(saidKey, JSON.parse(saying)).setMeta("addToHistory", false));
  }, [editor, saying]);
  const opening = useRef(props.onOpen);
  opening.current = props.onOpen;
  useEffect(() => {
    const page = box.current;
    const press = (event: MouseEvent) => {
      const talk = (event.target as HTMLElement).closest<HTMLElement>("[data-talk]")?.dataset.talk;
      // Whoever writes there writes on where they pressed — but where the thread stands over the words (a phone).
      if (!talk || !window.getSelection()?.isCollapsed) return;
      caretNow(editor.view);
      opening.current({ talk, beside: editor.isEditable && !narrow() });
    };
    page?.addEventListener("click", press);
    return () => page?.removeEventListener("click", press);
  }, [box, editor]);
  const pick = (button: HTMLElement, anchor: string, quote: string) => (setSeeing(""), props.onReacting({ anchor, quote, at: button.getBoundingClientRect() }));
  // What a line says as one of its buttons is pressed.
  const wordsAt = (anchor: string) => {
    let words = "";
    editor.state.doc.descendants((node) => (node.attrs.id === anchor && (words = wordsOf(node)), !words && !node.isInline));
    return words;
  };
  const lines = { ...places, ...(over?.id && !(over.id in places) ? { [over.id]: over.top } : {}) };
  return (
    <>
      {Object.entries(lines).map(([anchor, top]) => {
        const here = open.filter((talk) => talk.first.anchor === anchor);
        const count = here.reduce((sum, talk) => sum + 1 + talk.replies.length, 0);
        const put = reactions.filter((one) => one.anchor === anchor);
        const total = put.reduce((sum, one) => sum + one.users.length, 0);
        const fresh = here.some((talk) => props.unread.includes(talk.first.id)) || undefined;
        const pointed = !choosing && (over?.id === anchor || caret === anchor);
        const later = props.waiting.find((one) => one.anchor === anchor);
        return (
          <div key={anchor} className="m-canvas-margin" data-choosing={choosing} style={{ top }}>
            {total > 0 ? (
              <button type="button" className="m-canvas-talk m-canvas-put" aria-label={t("seeReactions")} title={t("seeReactions")} aria-expanded={seeing === anchor} onClick={() => setSeeing(seeing === anchor ? "" : anchor)}>
                {put.slice(0, 3).map((one) => <EmojiFace key={one.name} name={one.name} />)} {total}
              </button>
            ) : pointed && props.says && count === 0 && (
              <button type="button" className="m-canvas-talk" aria-label={t("reactToSection")} title={t("reactToSection")} onClick={(event) => pick(event.currentTarget, anchor, wordsAt(anchor))}><I.Smile size={16} /></button>
            )}
            {count > 0 ? (
              <button type="button" className="m-canvas-talk" data-unread={fresh} aria-label={t(fresh ? "commentCountUnread" : "commentCount", { count })} title={t("commentCount", { count })} onClick={() => props.onOpen(here.length === 1 ? { talk: here[0]!.first.id } : "all")}>
                <I.Thread size={16} filled={fresh} /> {count}
              </button>
            ) : later ? (
              <button type="button" className="m-canvas-talk" aria-label={t("tabScheduled")} title={t("tabScheduled")} onClick={() => props.onOpen({ anchor, quote: later.quote ?? "" })}><I.Clock size={16} /></button>
            ) : pointed && props.says && total === 0 && (
              <button type="button" className="m-canvas-talk" aria-label={t("addComment")} title={t("addComment")} onClick={() => props.onOpen({ anchor, quote: wordsAt(anchor) })}><I.Thread size={16} /></button>
            )}
            {seeing === anchor && total > 0 && (
              <InPlace onClose={() => setSeeing("")}>{() => (
                <div className="m-canvas-pills" role="dialog" aria-label={t("seeReactions")}>
                  {put.map((one) => (
                    <ReactionPill key={one.name} t={t} reaction={one} count={one.users.length} me={props.me} disabled={!props.says && !one.users.includes(props.me)} onPress={() => props.onReact(one)} />
                  ))}
                  {props.says && <button type="button" className="m-reaction" aria-label={t("addReaction")} title={t("addReaction")} onClick={(event) => pick(event.currentTarget, anchor, put[0]!.quote)}><I.Smile size={14} /></button>}
                </div>
              )}</InPlace>
            )}
          </div>
        );
      })}
    </>
  );
}
