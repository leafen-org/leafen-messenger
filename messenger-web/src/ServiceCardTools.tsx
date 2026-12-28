// What is done with another service's thing from its link's card in a message:
// over the card's corner while it is under the pointer, seeing it here
// (ServicePreview.tsx), sharing its link, putting it in a list or a canvas and
// ⋮; and, on one's own message, the ✕ that takes the card away for everyone,
// asked first. Each goes by the link: who may open the thing is its service's
// to say, there as here.
import { useState, type ReactNode } from "react";

import { act, sayDone } from "./act";
import { AddToList } from "./AddToList";
import { Confirm } from "./Confirm";
import { FolderLines, linkIntoFolder, useNewFolder } from "./FileFolders";
import { GivenPick } from "./GivenPick";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MenuParts } from "./MenuParts";
import { openFileWindow } from "./mrkdwn";
import { cardService, copyCardLink, linkOfCard, opensAt, previewOf, type ServiceCard } from "./serviceCards";
import type { CardsIn } from "./ServiceLinkCards";
import { ServicePreview } from "./ServicePreview";
import { Submenu, SubmenuRow } from "./Submenu";
import { Under } from "./Under";
import type { Words } from "./words";

/** The canvas's words for a link, its name as written. */
const markdownLink = (title: string, url: string) => `[${title.replace(/[\\[\]]/g, "\\$&")}](${url})`;

export function ServiceCardTools({ t, card, at, onRemove }: { t: Words; card: ServiceCard; at: CardsIn; onRemove?: () => void }) {
  const [menu, setMenu] = useState<"" | "more" | "add">("");
  const [filing, setFiling] = useState(false);
  const [window, setWindow] = useState<"" | "preview" | "list" | "canvas" | "remove">("");
  const newFolder = useNewFolder(t);
  const title = card.title || t("untitled"), url = linkOfCard(card);
  const close = () => (setMenu(""), setFiling(false)), shut = () => setWindow("");
  const share = () => broadcast({ type: "share_link", card });
  const put = (folder: { id: string; title: string }) => void linkIntoFolder(t, { url, title, own: true }, at.channel, folder);
  // Once it is in a canvas, the canvas opens on it.
  const intoCanvas = async (canvas: string) => {
    shut();
    const changes = JSON.stringify([{ operation: "insert_at_end", document_content: { type: "markdown", markdown: markdownLink(title, url) } }]);
    if (await act("canvases.edit", { canvas_id: canvas, changes })) broadcast({ type: "open_canvas", file: canvas });
  };
  const item = (words: string, run: () => void, After?: typeof I.Plus) => (
    <button type="button" role="menuitem" onClick={() => (close(), run())}><span>{words}</span>{After && <After size={14} />}</button>
  );
  const tool = (words: string, Icon: typeof I.Plus, run: () => void, opens?: "more" | "add") => (
    <button type="button" className="m-icon-button" aria-label={words} title={words} aria-haspopup={opens && "menu"} aria-expanded={opens && menu === opens} onClick={run}><Icon size={16} /></button>
  );
  const holder = (opens: "more" | "add", button: ReactNode, lines: ReactNode, label: string) => (
    <span className="m-menu-holder">
      {button}
      {menu === opens && <Under label={label} className="m-file-under" role="menu" onClose={close}>{lines}</Under>}
    </span>
  );
  const seen = previewOf(card) !== "";
  return (
    <>
      <span className="m-file-tools m-service-card-tools">
        {seen && tool(t("servicePreview"), I.Eye, () => setWindow("preview"))}
        {at.me && tool(t("share"), I.Forward, share)}
        {at.me && holder("add", tool(t("serviceAddTo"), I.Plus, () => setMenu(menu === "add" ? "" : "add"), "add"), (
          <>
            {item(t("addToList"), () => setWindow("list"))}
            {item(t("addToCanvas"), () => setWindow("canvas"))}
          </>
        ), t("serviceAddTo"))}
        {holder("more", tool(t("moreActions"), I.Kebab, () => setMenu(menu === "more" ? "" : "more"), "more"), (
          <MenuParts t={t} menu="given" rows={{
            share: at.me && item(t("share"), share),
            "copy-link": item(t("copyLink"), () => copyCardLink(t, card)),
            details: seen && item(t("servicePreview"), () => setWindow("preview")),
            "open-in": item(t("serviceOpenIn", { service: cardService(t, card) }), () => openFileWindow(opensAt(card.url)), I.OpenInNew),
            todo: at.me && item(t("addTodo"), () => void act("todos.create", { channel_id: at.channel, message_ts: at.ts }).then((went) => went && sayDone(t("todoAdded")))),
            "add-to-folder": at.me && (
              <SubmenuRow open={filing} onOpen={() => setFiling(true)} onClose={() => setFiling(false)} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
                <Submenu><FolderLines t={t} channel={at.channel} onPut={put} onDone={close} onNew={() => newFolder.ask(at.channel, put)} /></Submenu>
              </SubmenuRow>
            ),
          }} />
        ), t("moreActions"))}
      </span>
      {onRemove && (
        <button type="button" className="m-link-card-remove" aria-label={t("removePreview")} title={t("removePreview")} onClick={() => setWindow("remove")}><I.Close size={14} /></button>
      )}
      {window === "preview" && <ServicePreview t={t} card={card} onShare={at.me ? () => (shut(), share()) : undefined} onClose={shut} />}
      {window === "list" && <AddToList t={t} me={at.me} names={at.names} channel={at.channel} ts={at.ts} name={() => [{ type: "link", url, text: title }]} onClose={shut} />}
      {window === "canvas" && <GivenPick t={t} names={at.names} kind="canvas" title={t("addToCanvasTitle")} look="m-attach-pick" onClose={shut} onPick={(canvas) => void intoCanvas(canvas)} />}
      {window === "remove" && <Confirm t={t} title={t("removePreviewTitle")} yes={t("removePreviewYes")} danger onClose={shut} onYes={() => (shut(), onRemove?.())} />}
      {newFolder.window}
    </>
  );
}
