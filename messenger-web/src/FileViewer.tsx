// A file opened large (its frame, ViewerFrame.tsx): a picture (PictureStage.tsx),
// a video that plays (VideoStage.tsx), or a document's pages
// (DocumentStage.tsx); and, between them, the message's other files that open so.
import { useState, type ReactNode } from "react";

import type { Playing } from "./corner";
import { OfficeStage, PdfStage } from "./DocumentStage";
import { isPdf, openingOf } from "./fileOpening";
import { broadcast } from "./liveBus";
import { MediaStage } from "./MediaStage";
import type { ShownFile } from "./MessageFiles";
import { PictureControls, PictureStage, useLook } from "./PictureStage";
import { useFresh } from "./useFresh";
import { ViewerFrame, type ViewerSide } from "./ViewerFrame";
import { VideoStage } from "./VideoStage";
import type { Words } from "./words";

export function FileViewer(props: {
  t: Words;
  language: string;
  // The files it goes between, and the one opened.
  files: ShownFile[];
  start: number;
  sender: string;
  at?: Date;
  where?: string;
  onClose: () => void;
  // Whether the message's thread is read here, which goes with it.
  onThreaded: (on: boolean) => void;
  // Has a video held at the corner as it plays here; none where its message isn't known.
  onHold?: (file: ShownFile, how: Playing) => void;
  // Has the message's thread read for the side; none without one.
  onThread?: () => void;
  words: (file: ShownFile) => ReactNode;
  // onThread: shows the message's thread at the side.
  menu: (file: ShownFile, onThread?: () => void) => ReactNode;
  details: (file: ShownFile) => ReactNode;
}) {
  const { t } = props;
  const files = useFresh(props.files);
  const [at, setAt] = useState(props.start);
  const looking = useLook();
  const [side, setSide] = useState<ViewerSide>("");
  // The part of the bar a video's controls stand in.
  const [bar, setBar] = useState<HTMLElement | null>(null);
  const file = files[at] ?? files[0]!;
  const opening = openingOf(file);
  const go = (to: number) => (setAt(to), looking.whole());
  // The thread read for the side goes with it, not to stand behind the file.
  const show = (next: ViewerSide) => {
    if (next === side) return;
    if (next === "thread") props.onThread?.();
    else if (side === "thread") broadcast({ type: "close_thread" });
    props.onThreaded(next === "thread");
    setSide(next);
  };
  return (
    <ViewerFrame
      t={t}
      language={props.language}
      file={file}
      sender={props.sender}
      at={props.at}
      where={props.where}
      onClose={props.onClose}
      onBefore={at > 0 ? () => go(at - 1) : undefined}
      onAfter={at < files.length - 1 ? () => go(at + 1) : undefined}
      side={side}
      onSide={show}
      threaded={Boolean(props.onThread)}
      words={props.words(file)}
      menu={props.menu(file, props.onThread && (() => show("thread")))}
      details={props.details(file)}
      plays={opening === "video"}
      left={opening === "video" ? <div className="m-viewer-play" ref={setBar} /> : opening === "picture" && <PictureControls t={t} looking={looking} />}
    >
      {opening === "picture" || opening === "video" ? (
        <MediaStage key={file.id} t={t} file={file} video={opening === "video"}>
          {(missed) => opening === "video" ? (
            <VideoStage t={t} file={file} bar={bar} onHold={props.onHold && ((how) => props.onHold!(file, how))} onMissed={missed} />
          ) : (
            <PictureStage file={file} looking={looking} onClose={props.onClose} onMissed={missed} />
          )}
        </MediaStage>
      ) : isPdf(file) ? (
        <PdfStage key={file.id} t={t} file={file} />
      ) : (
        <OfficeStage key={file.id} t={t} language={props.language} file={file} />
      )}
    </ViewerFrame>
  );
}
