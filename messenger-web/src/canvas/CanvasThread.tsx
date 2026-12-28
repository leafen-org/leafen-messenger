// One thread of a canvas alone, beside the list that led to it (the
// activity's): the canvas stands at its head by its name, which opens it whole
// in the thread's place. Its editor isn't loaded for it.
import { useEffect, useState } from "react";

import "./canvas.css";
import "./canvasSide.css";
import { callMethod } from "../api";
import { AskAccess } from "../AskAccess";
import type { CanvasObject } from "../canvasesWire.generated";
import { useComments } from "../Comments";
import { EmojiWords } from "../EmojiFace";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { CanvasProps } from "./CanvasPane";
import { TalksPane } from "./CanvasTalks";

export default function CanvasThread(props: CanvasProps & { comment: string; onWhole: () => void }) {
  const { t, id, comment } = props;
  const [info, setInfo] = useState<CanvasObject | null>(null);
  const [turn, setTurn] = useState(0);
  const { talks, put, why, again } = useComments(id);
  useEffect(() => {
    let alive = true;
    void callMethod("canvases.info", { canvas_id: id }).then((answer) => alive && answer.ok && setInfo(answer.canvas));
    return () => void (alive = false);
  }, [id, turn]);
  useLive((event) => {
    if (event.type === "file_change" && event.file_id === id) setTurn((n) => n + 1);
    if (event.type === "file_deleted" && event.file_id === id) props.onGone();
  });
  if (!talks)
    return (
      <div className="m-canvas" aria-busy={!why}>
        {!why ? <div className="m-older" /> : why === "file_not_found" ? <AskAccess t={t} file={id} shut={t("canvasNotFound")} onOpen={again} /> : <ReadFailed t={t} why={why} words={t("commentsFailed")} onRetry={again} />}
      </div>
    );
  return (
    <div className="m-canvas m-canvas-thread">
      <TalksPane t={t} language={props.language} me={props.me} names={props.names} file={id} owner={info?.access === "owner"} talking={{ talk: comment }}
        talks={talks.filter((talk) => talk.first.id === comment)} put={put} onOpen={() => {}}
        of={info && <button type="button" className="m-mention m-given-mention" title={t("openWholeCanvas")} onClick={props.onWhole}><I.Canvas size={14} /><EmojiWords text={info.title || t("untitled")} /></button>} />
    </div>
  );
}
