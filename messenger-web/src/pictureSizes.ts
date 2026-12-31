// How large a picture is in itself, in pixels: as the server says with its file, or as it was seen
// here — one on its way, or one of a server that doesn't say. A message gives it its room by that
// before it comes, as large as its shape has it (pictures.css), so nothing under it moves as it does.
import { useState, type CSSProperties } from "react";

import type { ShownFile } from "./MessageFiles";

type Size = readonly [width: number, height: number];
type Drawn = { currentTarget: HTMLImageElement };

const seen = new Map<string, Size>();
const sizeIn = ({ currentTarget: one }: Drawn): Size => [one.naturalWidth, one.naturalHeight];

/** One drawn no larger than it is, in a frame larger than it: whole in a small card too. */
export const isSmall = (event: Drawn) => sizeIn(event).every((side) => side <= 108);

export function usePictureSizes() {
  const [, setSeen] = useState(0);
  const sizeOf = (file: ShownFile) => file.pixels ?? seen.get(file.id);
  return {
    upright: (file: ShownFile) => ((size) => Boolean(size) && size![1] > size![0])(sizeOf(file)),
    /** What its frame says of it, nothing until its size is known. */
    room: (file: ShownFile): { "data-shape"?: string; style?: CSSProperties } => {
      const size = sizeOf(file);
      if (!size) return {};
      const [width, height] = size;
      return { "data-shape": width > height ? "wide" : width === height ? "square" : "tall", style: { ["--w" as string]: width, ["--h" as string]: height } };
    },
    /** It came: how large it is, where that wasn't known. */
    came: (file: ShownFile, event: Drawn) => {
      const size = sizeIn(event);
      // One that stays came as its colours alone (fileStays.ts), smaller than it is.
      if (file.stays === "all" || sizeOf(file) || !size[0] || !size[1]) return;
      seen.set(file.id, size);
      setSeen((times) => times + 1);
    },
  };
}
