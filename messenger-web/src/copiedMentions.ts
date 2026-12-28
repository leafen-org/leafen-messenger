// Whom and what copied words call on — a person, a user group, a channel, everyone here —, said in the HTML they are
// copied as: a message's names have it as they are drawn (UserMention.tsx…), the box's, which are words there, are given
// it as they are copied. Where it is pasted the box calls on them again (pastedRich.ts); anywhere else reads the name.
import { namesIn } from "./richtext";

const CALLS = new Set(["here", "channel", "everyone"]);

/** What a name copied calls on, as a message writes it (<@U…>), and the words it was copied as; null for what is no such name. */
export function mentionOf(element: HTMLElement): { token: string; said: string } | null {
  const { person, mention } = element.dataset, id = person ?? mention ?? "";
  if (!element.classList.contains("m-mention") || !/^\w+$/.test(id)) return null;
  const said = element.textContent ?? "";
  if (person) return { token: `<@${id}>`, said };
  if (CALLS.has(id)) return { token: `<!${id}>`, said };
  if (id.startsWith("S")) return { token: `<!subteam^${id}>`, said };
  // A private channel's lock stands in its #'s place.
  return { token: `<#${id}>`, said: said.replace(/^#?/, "#") };
}

/** The names picked in a copied part of the box, each saying whom it calls on. */
export function markMentions(part: Node, picked: Record<string, string>) {
  const walker = document.createTreeWalker(part, NodeFilter.SHOW_TEXT), texts: Text[] = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) if (!node.parentElement?.closest("a, code, [data-kind=\"pre\"]")) texts.push(node as Text);
  for (const text of texts) {
    // From the last on, for the places of those before to stay.
    for (const { at, end, token } of namesIn(text.data, picked).reverse()) {
      const name = document.createElement("span"), [, sign, id] = /^<([@#!])(?:subteam\^)?(\w+)>$/.exec(token) ?? [];
      if (!id) continue;
      name.className = "m-mention";
      name.dataset[sign === "@" ? "person" : "mention"] = id;
      name.textContent = text.data.slice(at, end).replaceAll("\u2060", "");
      text.splitText(end);
      text.splitText(at).replaceWith(name);
    }
  }
}

/** What is chosen, with what stands around it up to an element: a word of a bold run is bold, a list's lines a list's. */
export function chosenWithin(range: Range, root: Element): DocumentFragment {
  const part = range.cloneContents(), inside = range.commonAncestorContainer;
  for (let one = inside instanceof Element ? inside : inside.parentElement; one && one !== root; one = one.parentElement) {
    const around = one.cloneNode(false) as Element;
    around.append(...part.childNodes);
    part.append(around);
  }
  return part;
}

/** Plain words with the names copied in them as the box has them, in order. */
export function bringInto(words: string, html: string, bring: (token: string) => string | null): string {
  let out = "", from = 0;
  for (const element of new DOMParser().parseFromString(html, "text/html").body.querySelectorAll<HTMLElement>(".m-mention")) {
    const mention = mentionOf(element), at = mention ? words.indexOf(element.textContent ?? "", from) : -1;
    const said = at >= 0 && bring(mention!.token);
    if (!said) continue;
    out += words.slice(from, at) + said;
    from = at + (element.textContent ?? "").length;
  }
  return out + words.slice(from);
}
