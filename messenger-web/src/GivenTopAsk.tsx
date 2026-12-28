// Asked before a canvas, a list or another file a conversation's people can't
// see yet is put at its top — as a tab (useTabAdding.tsx) or in a folder
// (FolderFilePick.tsx) —, which shares it with them: what they may do with a
// canvas or a list from then on; any other file is shared on a message there.
// Not shared, it isn't put there.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import type { Put } from "./givenAtTop";
import { ShareWithAsk, type ShareLevel } from "./ShareWithAsk";
import type { Words } from "./words";

const WORDS = { canvas: ["tabShareCanvasAsk", "canvasShareAbout"], list: ["tabShareListAsk", "listShareAbout"], file: ["tabShareFileAsk", "fileShareAbout"] } as const;

/** where names the conversation, as its window says it. */
export function GivenTopAsk({ t, put, where, onClose, onShare }: { t: Words; put: Put; where: string; onClose: () => void; onShare: (level: ShareLevel) => void }) {
  const [ask, about] = WORDS[put.kind], title = t(ask);
  return (
    <ShareWithAsk t={t} label={title} title={title} no="cancel" plain={put.kind === "file"} onClose={onClose} onShare={onShare}>
      {sentencePlaces({ channel: <strong>{where}</strong> }, (at) => t(about, at))}
    </ShareWithAsk>
  );
}
