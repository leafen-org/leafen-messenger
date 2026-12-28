// A message's links to the server's other services' things, under it in cards:
// to each reader as the holding service lets them — its title, what it is and
// its picture where they can open it; that they can't, and that opening it is
// the way to ask for access, where they can't; that it was deleted where it
// was. A card is each reader's own and read as it is now — what each may open
// differs, and a copy would split who may see it from the file's own sharing —,
// so it has no "as of" line. Nothing of it is kept in the message, but that
// whoever wrote it took a card away, by the ✕ at its corner. A press anywhere
// on a card opens the thing in a tab; what else is done with it stands over
// its corner (ServiceCardTools.tsx).
import { useState } from "react";
import { serverPath } from "@leafen/shared-web/serverOrigin";

import * as I from "./icons";
import { ServiceCardTools } from "./ServiceCardTools";
import { cardless, linksIn, useServiceCards } from "./serviceLinks";
import { cardService, opensAt, serviceKind, type ServiceCard } from "./serviceCards";
import { hideBroken, ServiceMark } from "./ServiceMark";
import type { Words } from "./words";
import "./serviceCards.css";

/** Where the cards stand: the message's conversation and its ts; the reader, "" where the message isn't yet one to do
 * anything with; whether they are only shown, as in a window about the message; and, on the reader's own message, what
 * takes a card away. */
export type CardsIn = { channel: string; ts: string; me: string; names: Record<string, string>; still?: boolean; onRemove?: (link: string) => void };

/** An address on the server, as the screens reach it. */
const onServer = (value: string) => (value.startsWith("/") ? serverPath(value) : value);

function Card({ t, link, card, at }: { t: Words; link: string; card: ServiceCard; at: CardsIn }) {
  if (!card.can_open) {
    return (
      <div className="m-link-card m-service-card">
        <div className="m-link-card-words">
          <a className="m-service-card-shut" href={opensAt(card.url)} target="_blank" rel="noreferrer noopener">
            <I.Lock size={14} />
            {t(card.gone ? "serviceGone" : "serviceCantOpen")}
          </a>
        </div>
      </div>
    );
  }
  return (
    <div className="m-link-card m-service-card">
      <div className="m-link-card-words">
        <div className="m-service-card-head">
          <ServiceMark card={card} />
          <span>
            <a className="m-link-card-title" href={opensAt(card.url)} target="_blank" rel="noreferrer noopener">{card.title || t("untitled")}</a>
            <span className="m-link-card-site m-service-card-kind">{serviceKind(t, card)}</span>
            <span className="m-service-card-opens" aria-hidden="true">{t("serviceOpenIn", { service: cardService(t, card) })} <I.OpenInNew size={14} /></span>
          </span>
        </div>
        {/* One in the trash is said to be there, with nothing of it under that. */}
        {card.gone && <p className="m-link-card-text">{t("serviceInTrash")}</p>}
        {card.thumbnail && !card.gone && <img className="m-service-card-picture" src={onServer(card.thumbnail)} alt="" loading="lazy" onError={hideBroken} />}
      </div>
      {!at.still && <ServiceCardTools t={t} card={card} at={at} onRemove={at.onRemove && (() => at.onRemove!(link))} />}
    </div>
  );
}

// A card with its service's name above it, which folds it away.
function Folding({ t, link, card, at }: { t: Words; link: string; card: ServiceCard; at: CardsIn }) {
  const [open, setOpen] = useState(true);
  return (
    <div className="m-service-cards">
      <div className="m-files-head">
        <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
          {cardService(t, card)} <I.Caret size={10} />
        </button>
      </div>
      {open && <Card t={t} link={link} card={card} at={at} />}
    </div>
  );
}

export function ServiceLinkCards({ t, text, blocks, at }: { t: Words; text: string; blocks?: unknown; at: CardsIn }) {
  const without = cardless(blocks);
  const links = linksIn(text, blocks).filter((link) => !without.has(link));
  const cards = useServiceCards(links);
  return <>{links.map((link) => cards[link] && <Folding key={link} t={t} link={link} card={cards[link]} at={at} />)}</>;
}
