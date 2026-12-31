// A file's picture where it stands among other things, not opened large
// (MediaStage.tsx): one that doesn't come — another organization's, whose server
// can't be reached, or damaged — says so in its place, not as a broken picture.
import { useState, type ReactNode } from "react";

import { whyWords } from "./FailedLine";
import { kindOf, markOf } from "./fileKinds";
import { whyFileWontOpen } from "./hostRefusal";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { words, type Words } from "./words";

/** One in a row or a tile: what stands for its kind where it doesn't come. */
export function SmallPicture({ file, alt = "", className }: { file: Pick<ShownFile, "name" | "mimetype" | "url">; alt?: string; className?: string }) {
  const [missed, setMissed] = useState("");
  if (missed && missed === file.url) return <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name, file.mimetype)}</span>;
  return <img className={className} src={file.url} alt={alt} loading="lazy" onError={() => setMissed(file.url)} />;
}

/** Why a file isn't opened, or only not downloaded, where the reader is (fileStays.ts). */
export const StaysLine = ({ t, file }: { t: Words; file: Pick<ShownFile, "stays"> }) => (
  <p className="m-file-stays"><I.Lock size={16} /> {t(file.stays === "all" ? "fileStays" : "fileStaysTaken")}</p>
);

/** One a message, a tab or a file's details shows, drawn by its own place
 * (children): where it doesn't come, a quiet box with its name, why — the
 * server that keeps it says (hostRefusal.ts) — and trying again. */
export function PictureOrWhy({ file, children }: { file: ShownFile; children: (missed: () => void) => ReactNode }) {
  const [missed, setMissed] = useState<{ url: string; why: string } | null>(null);
  if (missed?.url !== file.url) return children(() => void whyFileWontOpen(file.url).then((why) => setMissed({ url: file.url, why })));
  const t = words();
  return (
    <span className="m-picture-not-read" data-picture-not-read="">
      <I.BrokenPicture size={16} />
      <span>
        <strong>{file.title || file.name}</strong>
        <span>{missed.why ? whyWords(t, missed.why) : t("filePreviewFailed")}</span>
        <button type="button" className="m-link-button" onClick={(event) => (event.stopPropagation(), setMissed(null))}>{t("tryAgain")}</button>
      </span>
    </span>
  );
}
