// Files dragged over a conversation: the whole of it says where they go, and
// they are put in its box wherever on it they are let go — with Shift held,
// they are shared there as they are, by a message of their own. Over the box
// itself the box takes them as it did.
import { useContext, useEffect, useState } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { broadcast } from "./liveBus";
import { takesFiles } from "./useAttachments";
import type { Words } from "./words";

export function DropBand({ t, workspace, channelName }: { t: Words; workspace: string; channelName: (id: string) => string | undefined }) {
  const place = useContext(KitPlaceContext), channel = place?.channel ?? "";
  // Its box, not a thread's of it (Frame.tsx names them).
  const box = `${channel}|`;
  const [over, setOver] = useState<{ top: number; left: number; width: number; height: number } | null>(null);
  useEffect(() => {
    if (!channel) return;
    // The conversation under the files, where its box takes them now.
    const under = (event: DragEvent) =>
      event.dataTransfer?.types.includes("Files") && takesFiles(box) && event.target instanceof Element && !event.target.closest("[role=dialog]") ? event.target.closest("main") : null;
    const move = (event: DragEvent) => {
      const main = under(event);
      if (!main) return setOver(null);
      event.preventDefault();
      const { top, left, width, height } = main.getBoundingClientRect();
      setOver((now) => (now && now.top === top && now.left === left && now.width === width && now.height === height ? now : { top, left, width, height }));
    };
    const leave = (event: DragEvent) => event.relatedTarget === null && setOver(null);
    const drop = (event: DragEvent) => {
      setOver(null);
      const files = [...(event.dataTransfer?.files ?? [])];
      // One let go on the box was taken by it.
      if (event.defaultPrevented || files.length === 0 || !under(event)) return;
      event.preventDefault();
      broadcast({ type: "files_dropped", place: box, files, atOnce: event.shiftKey });
    };
    window.addEventListener("dragover", move);
    window.addEventListener("dragleave", leave);
    window.addEventListener("drop", drop);
    return () => {
      window.removeEventListener("dragover", move);
      window.removeEventListener("dragleave", leave);
      window.removeEventListener("drop", drop);
    };
  }, [channel]);
  if (!over) return null;
  const name = channelName(channel) ?? "";
  return (
    <div className="m-drop-band" role="status" style={over}>
      <span className="m-drop-files" aria-hidden="true">
        <span><I.File size={44} /></span>
        <span><I.Picture size={44} /></span>
        <span><I.Upload size={24} /></span>
      </span>
      <strong>{t("dropToUpload", { workspace })}</strong>
      <span>{sentencePlaces({ shift: <kbd>Shift</kbd>, place: place?.channels.some((one) => one.id === channel) ? `#${name}` : name }, (at) => t("dropAtOnce", at))}</span>
    </div>
  );
}
