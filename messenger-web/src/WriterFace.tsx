// The face a message shows for its writer: the picture or the emoji an app
// wrote it under, else the writer's own (ui.tsx). An app's or a workflow's
// (bot) opens what its name does, the way there by the keys.
import type { MouseEvent } from "react";

import { EmojiFace } from "./EmojiFace";
import type { ShownMessage } from "./Message";
import { Picture } from "./OutsidePicture";
import { Avatar } from "./ui";
import { useBotOpens } from "./useBotOpens";

type Faced = { under?: ShownMessage["under"]; name: string; size: number; id?: string; menu?: boolean };

export function WriterFace({ bot, ...face }: Faced & { bot?: string }) {
  const opens = useBotOpens(bot, face.id);
  if (!opens) return <Face {...face} />;
  // Not a press on what it stands in, too (a found message's card).
  const press = (event: MouseEvent) => (event.stopPropagation(), opens(event.currentTarget));
  return <span className="m-avatar m-face-opens" style={{ width: face.size, height: face.size }} aria-hidden="true" onClick={press}><Face {...face} /></span>;
}

function Face({ under, size, ...who }: Faced) {
  const as = size === 36 ? undefined : { width: size, height: size, fontSize: size * 0.75 };
  if (under?.emoji) return <span className="m-avatar m-kit-under" style={as} aria-hidden="true"><EmojiFace name={under.emoji} /></span>;
  if (under?.image) return <Picture className="m-avatar m-kit-under" style={as} address={under.image} alt="" />;
  return <Avatar {...who} size={size} />;
}
