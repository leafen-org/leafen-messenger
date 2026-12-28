// The tools over a found message: a to-do of it, forwarding it and opening it at home, and its ⋮ — a
// message's, by the same rules as where it stands (its channel's, a guest's, whose it is to change).
import { useContext } from "react";

import { useChannelRules } from "../channelRules";
import * as I from "../icons";
import { KitPlaceContext } from "../kit/screen";
import type { MessageActions, ShownMessage } from "../Message";
import { useRights } from "../messageRights";
import { Tools, type Asked, type Offered } from "../MessageTools";
import type { Words } from "../words";

// A reaction and a reply are made where it stands, which a press on the card opens.
const FOUND: Offered = {
  tools: ["todo", "share"],
  rows: ["todo", "share", "edit", "copy-link", "copy-text", "to-channel", "mark", "remind", "save", "clear", "follow", "organize", "code-channel", "connect-apps", "delete"],
};

export function FoundTools(o: {
  t: Words;
  language: string;
  message: ShownMessage;
  actions: MessageActions;
  asked: Asked;
  onAsked: () => void;
  onEdit: () => void;
  // Opens it at home, the search left; none where its conversation is open beside.
  onHome?: () => void;
}) {
  const { t, onHome } = o;
  // Its conversation's rules, asked for as its tools come: the conversation itself may not be open anywhere.
  useChannelRules(useContext(KitPlaceContext)?.channel);
  const may = useRights(o.message, o.actions);
  return (
    // What is pressed in them, and in the windows they open, is no press on the card.
    <span className="m-search-tools" onClick={(event) => event.stopPropagation()}>
      <Tools t={t} language={o.language} message={o.message} actions={o.actions} may={may} offers={FOUND} asked={o.asked} onAsked={o.onAsked} onEdit={o.onEdit}
        own={onHome && <button type="button" className="m-tool" aria-label={t("openInHome")} title={t("openInHome")} onClick={onHome}><I.Home size={18} /></button>} />
    </span>
  );
}
