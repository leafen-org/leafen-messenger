// A Korean particle goes by the sound the word before it ends in (shared-web
// koreanParticles.ts, the rule for every service's lines), so one after a name
// drawn by itself is chosen by the words it is drawn with.
import { isValidElement, type ReactNode } from "react";

import { followed } from "@leafen/shared-web/koreanParticles";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

export { closed, followed, PAIR_AFTER } from "@leafen/shared-web/koreanParticles";

/** The last words something drawn ends in, "" where it has none of its own. */
function wordsIn(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return wordsIn(node.at(-1));
  if (!isValidElement<{ children?: ReactNode; name?: unknown }>(node)) return "";
  return node.props.children === undefined && typeof node.props.name === "string" ? node.props.name : wordsIn(node.props.children);
}

/** A sentence with things drawn in it (sentencePlaces), the particle after each by the words it is drawn with. */
export function namedPlaces<Place extends string>(places: Record<Place, ReactNode>, say: (values: Record<Place, string>) => string): ReactNode[] {
  const drawn = Object.values<ReactNode>(places);
  return sentencePlaces(places, (values) => {
    const parts = say(values).split(/(\u0000\d+\u0000)/);
    return parts.map((part, at) => (at % 2 ? part : followed(part, wordsIn(drawn[Number(parts[at - 1]?.slice(1, -1))])))).join("");
  });
}
