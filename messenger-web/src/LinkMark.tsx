// A link kept or said in a conversation: its mark — the emoji given it, its
// site's own icon, that of the server's thing it leads to, as its card has it,
// else a chain, for one whose icon doesn't come too — and what a kept one is
// called.
import { useState } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { useLinkCalled } from "./linkNamed";
import { Picture } from "./OutsidePicture";
import { ServiceMark } from "./ServiceMark";
import { isHere, useServiceCards } from "./serviceLinks";

/** small: beside its name on one line, the server's thing's mark is no larger than any other; else it is as large as its card's. */
export function LinkMark({ link, emoji, icon, size, small }: { link: string; emoji?: string; icon?: string; size: number; small?: boolean }) {
  const card = useServiceCards(!emoji && isHere(link) ? [link] : [])[link];
  const [broken, setBroken] = useState("");
  if (emoji) return <EmojiFace name={emoji.replace(/^:|:$/g, "")} />;
  if (icon && icon !== broken) return <Picture key={icon} className="m-link-icon" address={icon} alt="" width={size} height={size} onError={() => setBroken(icon)} />;
  return card?.can_open ? <ServiceMark card={card} size={small ? size : undefined} /> : <I.LinkIcon size={size} />;
}

/** What a kept link is called to the reader (linkNamed.ts). */
export function LinkCalled({ link }: { link: { title: string; link: string } }) {
  return <>{useLinkCalled(link)}</>;
}
