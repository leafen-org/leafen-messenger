// What a picture or a video opened large (FileViewer.tsx) stands in: drawn by
// its own stage (children) and, where it doesn't come, in its place why, where
// the server that keeps it — another organization's — is the reason
// (hostRefusal.ts), and trying again.
import { Fragment, useState, type ReactNode } from "react";

import { ReadFailed } from "./FailedLine";
import { whyFileWontOpen } from "./hostRefusal";
import type { ShownFile } from "./MessageFiles";
import type { Words } from "./words";

export function MediaStage({ t, file, video, children }: { t: Words; file: ShownFile; video: boolean; children: (missed: () => void) => ReactNode }) {
  // Why it didn't come, "" for no reason known, and how many times it was asked for.
  const [why, setWhy] = useState<string | null>(null);
  const [times, setTimes] = useState(0);
  // A video this browser can't play keeps its still and its tools.
  const missed = () => void whyFileWontOpen(file.url).then((said) => (said || !video) && setWhy(said));
  if (why === null) return <Fragment key={times}>{children(missed)}</Fragment>;
  const again = () => (setWhy(null), setTimes(times + 1));
  return (
    <div className="m-viewer-stage">
      {why ? <ReadFailed t={t} why={why} words={t("filePreviewFailed")} onRetry={again} /> : (
        <div className="m-read-failed" role="alert">
          <strong>{t("filePreviewFailed")}</strong>
          <button type="button" className="m-outline m-small" onClick={again}>{t("tryAgain")}</button>
        </div>
      )}
    </div>
  );
}
