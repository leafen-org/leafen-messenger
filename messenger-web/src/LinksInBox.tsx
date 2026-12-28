// What the links in a box name, small cards under its words: canvases, lists and
// workflows (GivenInBox.tsx), messages (MessageLinksInBox.tsx), whose links
// are named so in every box, and pages on the web (PagesInBox.tsx); the cards
// are of one that writes in a conversation (current).
import type { ComponentProps } from "react";

import { useBoxLinks } from "./boxLinks";
import { GivenInBox } from "./GivenInBox";
import { MessageLinksInBox } from "./MessageLinksInBox";
import { PagesInBox } from "./PagesInBox";

type Given = ComponentProps<typeof GivenInBox>;

export function LinksInBox({ names, onChanged, current, ...box }: Omit<Given, "current"> & { current?: Given["current"]; names: Record<string, string>; onChanged: () => void }) {
  const held = useBoxLinks(box.box, onChanged);
  return (
    <>
      {current && <GivenInBox {...box} current={current} />}
      <MessageLinksInBox t={box.t} box={box.box} names={names} me={box.me} cards={Boolean(current)} held={held} />
      {current && <PagesInBox t={box.t} held={held} />}
    </>
  );
}
