// Another service's thing seen without leaving the conversation: its service's
// own page of it — a file as the drive shows it, with its pages, its size and
// its comments; a page or a database — in a window over the messenger. The
// service draws it, and asks again who the reader is and whether they may see
// it: one no longer theirs says so there.
import type { SyntheticEvent } from "react";

import { fieldEscape } from "@leafen/shared-web/fieldKeyBoundary";
import { Over } from "./Confirm";
import * as I from "./icons";
import { cardService, opensAt, previewOf, serviceKind, type ServiceCard } from "./serviceCards";
import { ServiceMark } from "./ServiceMark";
import type { Words } from "./words";

export function ServicePreview({ t, card, onShare, onClose }: { t: Words; card: ServiceCard; onShare?: () => void; onClose: () => void }) {
  const title = card.title || t("untitled");
  // The keys go to the drive's page as it comes: an Escape it has no use for —
  // a pane of its own open closes first — closes the window, as one here does.
  const hearing = (event: SyntheticEvent<HTMLIFrameElement>) => {
    if (card.kind !== "file") return;
    event.currentTarget.contentWindow?.addEventListener("keydown", (key) => fieldEscape(key) && !key.defaultPrevented && onClose());
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-service-preview" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => fieldEscape(event) && (event.stopPropagation(), onClose())}>
        <div className="m-service-preview-head">
          <ServiceMark card={card} />
          <span className="m-attached-words"><strong>{title}</strong><small>{serviceKind(t, card)}</small></span>
          <a href={opensAt(card.url)} target="_blank" rel="noreferrer noopener">{t("serviceOpenIn", { service: cardService(t, card) })} <I.OpenInNew size={14} /></a>
          {onShare && <button type="button" className="m-icon-button" aria-label={t("share")} title={t("share")} onClick={onShare}><I.Forward size={18} /></button>}
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <iframe src={previewOf(card)} aria-label={title} onLoad={hearing} />
      </div>
    </Over>
  );
}
