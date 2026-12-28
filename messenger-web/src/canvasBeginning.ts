// The first of a canvas, as its cards draw it (CanvasBegins.tsx).

// How much of a canvas a card draws: letters, a part of it counted as so many.
const LETTERS = 1500;
const PART = 20;

/** The first of a canvas's HTML, as much as its card has room for. */
export function beginning(html: string): string {
  const { body } = new DOMParser().parseFromString(html, "text/html");
  let left = LETTERS;
  const keep = (whole: Node) => {
    for (const part of [...whole.childNodes]) {
      if (left <= 0) part.remove();
      else if (part instanceof Text) (part.data = part.data.slice(0, left), left -= part.data.length);
      else (left -= PART, keep(part));
    }
  };
  keep(body);
  return body.innerHTML;
}
