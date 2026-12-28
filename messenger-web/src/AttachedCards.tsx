// The files in a box before it is sent, in one row however many there are, moved
// along by the round buttons at its ends where they don't all fit: a picture's or
// a video's small square, a sound with its play button, any other file's mark,
// name and kind, a ring at the corner of one going up. One that isn't up keeps
// its picture, ⚠ at its corner, with trying again on it; "파일 제거" on hover.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";

import { kindOf, kindWords, markOf } from "./fileKinds";
import { isSound, isVideo } from "./fileOpening";
import * as I from "./icons";
import { isSmall } from "./pictureSizes";
import { StagedSound, StagedVideo } from "./StagedMedia";
import type { Staged } from "./useAttachments";
import type { Words } from "./words";

type Does = { onLook: (key: string) => void; onRemove: (key: string) => void; onAnew: (key: string) => void; onBroken: (key: string) => void };

export function AttachedCards({ t, files, ...does }: { t: Words; files: Staged[] } & Does) {
  return (
    <Row t={t} last={files.at(-1)?.key}>
      {files.map((one) => <Card key={one.key} t={t} one={one} {...does} />)}
    </Row>
  );
}

// How much of a card shows still where the row is moved along by its width.
const KEEPS = 60;

/** One row, its last card (last) in sight as it is put in. */
function Row({ t, last, children }: { t: Words; last?: string; children: ReactNode }) {
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ before: false, after: false });
  const look = () => {
    const at = row.current;
    if (!at) return;
    // Written right to left, it is moved along the other way.
    const gone = Math.abs(at.scrollLeft), before = gone > 1, after = gone + at.clientWidth < at.scrollWidth - 1;
    setMore((now) => (now.before === before && now.after === after ? now : { before, after }));
  };
  useLayoutEffect(look);
  useEffect(() => {
    const sized = new ResizeObserver(look);
    sized.observe(row.current!);
    return () => sized.disconnect();
  }, []);
  const was = useRef(last);
  useEffect(() => {
    if (was.current !== last) row.current?.lastElementChild?.scrollIntoView({ block: "nearest", inline: "nearest" });
    was.current = last;
  }, [last]);
  const along = (way: 1 | -1) => {
    const at = row.current!, side = getComputedStyle(at).direction === "rtl" ? -1 : 1;
    at.scrollBy({ left: way * side * Math.max(KEEPS, at.clientWidth - KEEPS), behavior: "smooth" });
  };
  return (
    <div className="m-attached-row">
      <div className="m-attached" role="list" ref={row} onScroll={look}>{children}</div>
      {more.before && <button type="button" className="m-attached-along" data-end="before" aria-label={t("previousItem")} onClick={() => along(-1)}><I.ArrowLeft size={16} /></button>}
      {more.after && <button type="button" className="m-attached-along" data-end="after" aria-label={t("nextItem")} onClick={() => along(1)}><I.ArrowRight size={16} /></button>}
    </div>
  );
}

function Card({ t, one, onLook, onRemove, onAnew, onBroken }: { t: Words; one: Staged } & Does) {
  const failed = one.state === "failed", why = failed ? uploadWhy(t, one.why ?? "network") : "";
  const film = one.plays && isVideo(one.plays) ? one.plays.url : "";
  // A video that isn't up is told by its name, where there is no picture of it.
  const seen = Boolean(one.picture || film);
  const again = failed && one.again && one.why !== "file_too_large" ? one.again : undefined;
  const words = ["m-attached-card", seen && "m-attached-picture", failed && "m-attached-failed", !seen && !one.clip && (failed || !one.plays) && "m-attached-file"].filter(Boolean).join(" ");
  return (
    <div role="listitem" className={words}>
      {one.clip?.kind === "audio" && one.clip.url && !failed ? (
        <StagedSound t={t} url={one.clip.url} samples={one.clip.samples} given={one.clip.duration} />
      ) : one.plays && isSound(one.plays) && !failed ? (
        <StagedSound t={t} url={one.plays.url} onBroken={() => onBroken(one.key)} />
      ) : seen ? (
        <>
          <button type="button" className="m-attached-look" aria-label={t(one.clip || film ? "playWord" : "previewPicture")} onClick={() => onLook(one.key)}>
            {film ? <StagedVideo url={film} onBroken={() => onBroken(one.key)} /> : <img src={one.picture} alt={one.alt || one.title || one.name}
              onLoad={(event) => event.currentTarget.toggleAttribute("data-small", isSmall(event))} />}
          </button>
          {(one.clip || film) && !failed && <span className="m-attached-play" aria-hidden="true"><I.Play size={14} filled /></span>}
          {again && <button type="button" className="m-attached-again" aria-label={t("tryAgain")} title={`${t("tryAgain")}\n${why}`} onClick={again}><I.Refresh size={16} /></button>}
        </>
      ) : (
        <>
          <span className="m-file-mark" data-kind={kindOf(one)}>{markOf(one.name)}</span>
          <span className="m-attached-words">
            <strong>{one.name}</strong>
            {failed ? (
              <small role="alert">
                {why}{" "}
                {again && <button type="button" className="m-link-button" onClick={again}>{t("tryAgain")}</button>}
                {one.why === "left" && one.anew && <button type="button" className="m-link-button" onClick={() => onAnew(one.key)}>{t("chooseAnew")}</button>}
              </small>
            ) : (
              <small>{one.clip ? t(one.clip.kind === "audio" ? "clipAudio" : "clipVideo") : kindWords(t, one.name)}</small>
            )}
          </span>
        </>
      )}
      {one.state === "uploading" && <span className="m-attached-busy" aria-hidden="true"><span /></span>}
      {failed && <span className="m-attached-warn" title={why} {...(seen && { role: "img", "aria-label": why })}><I.Warning size={12} /></span>}
      <button type="button" className="m-attached-remove" aria-label={t("removeFile")} title={t("removeFile")} onClick={() => onRemove(one.key)}>
        <I.Close size={12} />
      </button>
    </div>
  );
}

/** Why a file isn't up, as its card says it. */
function uploadWhy(t: Words, why: string): string {
  if (why === "file_too_large") return t("uploadTooLarge");
  if (why === "no_space") return t("uploadNoSpace");
  if (why === "left") return t("uploadLeft");
  return t("uploadFailed");
}
