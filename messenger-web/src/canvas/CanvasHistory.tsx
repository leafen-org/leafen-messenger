// A canvas's versions, "버전 내역 보기": the canvas as it stood at the one
// chosen, in its own place and drawn by its own parts; beside it each day's
// edits and comments, with who made them and when; and under it whose version
// is shown, with putting it back, which asks first and says it was done. The
// newest, how the canvas stands now, has its comments and reactions as the
// canvas does.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { EditorContent, useEditor, type JSONContent } from "@tiptap/react";
import type { Editor } from "@tiptap/core";
import { useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";

import { act } from "../act";
import { callMethod, cursorOf } from "../api";
import type { Talk } from "../Comments";
import { Confirm } from "../Confirm";
import { clearOfCard } from "../earlyCard";
import { ReadFailed } from "../FailedLine";
import type { FileVersion } from "../listsWire.generated";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { useEscCloses, VersionDays, versionWhen, type Entry } from "../VersionDays";
import type { Words } from "../words";
import { canvasExtensions } from "./schema";
import { useSideUnder } from "./sideUnder";
import { WithTalks } from "./talkWords";
import { noted } from "../namesSaid";

type Version = FileVersion;
/** The history's lines, the newest first: whole says the oldest version is
 * among those read, so an older comment has no line for want of one. */
function entriesOf(versions: Version[], talks: Talk[], whole: boolean): Entry[] {
  const oldest = versions[versions.length - 1];
  if (!oldest) return [];
  const entries = versions.map((one): Entry => ({ key: `v${one.version}`, version: one.version, user: one.user ?? "", at: new Date(one.edited * 1000), said: false }));
  const told = new Set<string>();
  for (const { first } of talks) {
    const stood = versions.find((one) => one.edited * 1000 <= first.created) ?? (whole ? oldest : null);
    // Several by one person in a minute are one line.
    const key = `c${first.user}${Math.floor(first.created / 60_000)}`;
    if (!stood || told.has(key)) continue;
    told.add(key);
    entries.push({ key, version: stood.version, user: first.user, at: new Date(first.created), said: true });
  }
  return entries.sort((a, b) => b.at.getTime() - a.at.getTime());
}

type Margin = (editor: Editor, box: RefObject<HTMLDivElement | null>) => ReactNode;

/** A canvas as it stood, to read: its own parts, nothing to write in. */
function Past({ t, doc, box, margin }: { t: Words; doc: JSONContent; box: RefObject<HTMLDivElement | null>; margin?: Margin }) {
  const extensions = useMemo(() => [...canvasExtensions(false), WithTalks], []);
  const editor = useEditor({ extensions, content: doc, editable: false, immediatelyRender: true, editorProps: { attributes: { class: "m-canvas-words", "aria-label": t("canvas") } } });
  return <><EditorContent editor={editor} />{margin?.(editor, box)}</>;
}

export function CanvasHistory(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  id: string;
  writes: boolean;
  talks: Talk[];
  // What stands over the canvas, given whose version is shown.
  head?: (shown: string) => ReactNode;
  // What stands over its words as over the canvas's: its cover, or the room of the button that sets one.
  over: ReactNode;
  // What is at the ends of its lines, on the newest alone.
  margin: Margin;
  say: (text: string) => void;
  // The reader puts a version back: what comes of it is their own edit.
  onRestoring: () => void;
  onClose: () => void;
}) {
  const { t, language, names } = props;
  const read = useRead<Version>(props.id, async (cursor) => {
    const answer = await callMethod("canvases.versions.list", { canvas_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: (answer.versions as Version[]) ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  const entries = useMemo(() => entriesOf(read.items, props.talks, read.known && !read.left), [read.items, props.talks, read.known, read.left]);
  const [chosen, setChosen] = useState("");
  const entry = entries.find((one) => one.key === chosen) ?? entries[0];
  const at = entry?.version;
  const [shown, setShown] = useState<{ version: number; doc: JSONContent } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  const [asking, setAsking] = useState(false);
  const page = useRef<HTMLDivElement>(null);
  useEscCloses(props.onClose);
  useEffect(() => {
    if (at === undefined) return;
    let alive = true;
    setWhy("");
    void callMethod("canvases.versions.get", { canvas_id: props.id, version: String(at) }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      setShown({ version: at, doc: { type: "doc", content: [{ type: "title", content: answer.title_blocks as JSONContent[] }, ...(answer.blocks as JSONContent[])] } });
    });
    return () => {
      alive = false;
    };
  }, [at, props.id, turn]);
  const whose = entry && { name: names[entry.user] ?? "", when: versionWhen(t, language, entry.at) };
  // The newest is how it stands now: nothing to put back.
  const newest = read.items[0]?.version;
  const past = at !== undefined && at !== newest, under = useSideUnder();
  const version = whose && noted(whose.name, whose.when);
  const restore = async () => {
    setAsking(false);
    props.onRestoring();
    if (!(await act("canvases.versions.restore", { canvas_id: props.id, version: String(at) }))) return;
    props.say(t("versionRestored", { version }));
    props.onClose();
  };
  return (
    <div className="m-canvas-whole">
      {props.head?.(whose ? `${whose.name}, ${whose.when}` : "")}
      <div className="m-canvas-with" {...under}>
        <div className="m-canvas m-canvas-past">
          <div className="m-canvas-page" ref={page} aria-busy={!why && at !== undefined && shown?.version !== at}>
            {props.over}
            {why
              ? <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={() => setTurn((n) => n + 1)} />
              : shown && <Past key={shown.version} t={t} doc={shown.doc} box={page} margin={shown.version === newest ? props.margin : undefined} />}
          </div>
          {whose && (
            <div className="m-canvas-whose" ref={clearOfCard}>
              <p>{sentencePlaces({ version: <strong>{version}</strong> }, (at) => t("versionShown", at))}</p>
              {past && props.writes && (
                <button type="button" className="m-green" onClick={() => setAsking(true)}>{t("restoreVersion")}</button>
              )}
            </div>
          )}
        </div>
        <aside className="m-canvas-side" aria-label={t("versionHistory")}>
          <div className="m-canvas-side-head">
            <h2>{t("versionHistory")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
          </div>
          <div className="m-canvas-side-body">
            <VersionDays {...{ t, language, names, entries }} shown={entry} onChoose={setChosen} />
            <ReadEnd t={t} read={read} words={t("versionsFailed")} />
            {read.known && read.items.length === 0 && <p className="m-empty">{t("noVersions")}</p>}
          </div>
        </aside>
      </div>
      {asking && <Confirm t={t} title={t("restoreVersionAsk")} help={t("restoreVersionHelp")} yes={t("restoreVersionYes")} onYes={() => void restore()} onClose={() => setAsking(false)} />}
    </div>
  );
}
