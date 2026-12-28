// The messages linked to in what is being written: a pasted link's chip is named
// by whose message it is and where, and each has a small card under the words,
// which the writer may take away — the link then goes without one.
import { useEffect, useMemo, type RefObject } from "react";

import type { BoxLinks } from "./boxLinks";
import { ForwardsInBox } from "./ForwardsInBox";
import { useCovered } from "./hidePeople";
import { linkedWords } from "./MessageMention";
import { messageAt, useLinkedMessages, type MessageAt } from "./messageLinks";
import type { Words } from "./words";

const chipsIn = (box: HTMLElement) => [...box.querySelectorAll<HTMLAnchorElement>("a[data-simple]")];

/** The messages among the addresses a box holds, each once. */
function messagesOf(links: string[]): MessageAt[] {
  const found: MessageAt[] = [];
  for (const url of links) {
    const at = messageAt(url);
    if (at && !found.some((one) => one.key === at.key)) found.push(at);
  }
  return found;
}

export function MessageLinksInBox(props: { t: Words; box: RefObject<HTMLDivElement | null>; names: Record<string, string>; me: string; cards: boolean; held: BoxLinks }) {
  const { t, box, held } = props;
  const links = useMemo(() => messagesOf(held.links), [held.links]);
  const read = useLinkedMessages(links, props.names);
  const covered = useCovered(props.me);
  useEffect(() => {
    for (const chip of box.current ? chipsIn(box.current) : []) {
      const at = messageAt(chip.getAttribute("href") ?? "");
      const one = at ? read[at.key] : undefined;
      if (one === undefined) continue;
      const said = linkedWords(t, one, Boolean(one && covered(one.author)));
      chip.classList.add("m-message-link", one ? "m-mention" : "m-message-gone");
      if (chip.textContent !== said) chip.textContent = said;
    }
  });
  if (!props.cards) return null;
  const shown = links.flatMap((at) => (read[at.key] && !held.away.includes(at.url) ? [{ key: at.url, card: read[at.key]! }] : []));
  if (shown.length === 0) return null;
  return (
    <ForwardsInBox t={t} forwards={shown} names={props.names} removes={t("removePreview")} onRemove={held.takeAway} />
  );
}
