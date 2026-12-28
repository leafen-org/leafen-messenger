// A message in a card, of a forward (Forward.tsx) or a link to it
// (MessageLinkCards.tsx): its author, where it was posted — or in a thread of
// where, a direct message's name kept back —, when, and all it says: its words,
// what an app drew, its files, a contact, what it forwards in turn. What is in
// it is to read; an app's buttons answer where the message is, not here. A long
// one shows its beginning, and the rest at a press.
import { useContext, useState } from "react";

import { messageLink } from "./address";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { useChannelName, useOpensHere } from "./channelNames";
import { ContactCard } from "./ContactCard";
import { CoveredWords, mentionsMe, useCovered } from "./hidePeople";
import { foldKit, foldRich, foldText } from "./foldWords";
import * as I from "./icons";
import { blocksOf, drawn } from "./kit/model";
import { MessageKit } from "./kit/MessageKit";
import { when, type SharedOriginal } from "./Message";
import { MessageFiles } from "./MessageFiles";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { clockShape } from "./myPrefs";
import { richBlocks } from "./richtext";
import { SentTime } from "./SentTime";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { WriterFace } from "./WriterFace";
import "./sharedCard.css";

/** When the message was sent, as the card says it: its time today, "어제", else its
   day. */
function cardWhen(t: Words, language: string, ts: string): string {
  const at = when(ts);
  const now = new Date();
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (at.toDateString() === now.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

/** One of a person the reader hid is covered as their message is, until asked for, its writer
 * never named. whole shows a long one so, as the window it is forwarded from does. */
export function SharedCard(props: { t: Words; language: string; shared: SharedOriginal; names: Record<string, string>; me: string; whole?: boolean }) {
  const { t, shared } = props;
  const covered = useCovered(props.me)(shared.author);
  const [seen, setSeen] = useState(false);
  const [open, setOpen] = useState(false);
  const locked = useChannelLocked(shared.channelID ?? "", shared.private);
  // Brought over, a channel is said by its ID alone: its name is what the reader knows it by.
  const unnamed = shared.brought && shared.channelName === undefined && /^[CG]/.test(shared.channelID ?? "") ? shared.channelID ?? "" : "";
  const known = useChannelName(unnamed);
  const direct = shared.channelName === undefined && (!unnamed || Boolean(known?.startsWith("mpdm-")));
  const place = direct ? undefined : shared.channelName ?? known;
  const writer = useContext(PeopleContext).users[shared.author];
  // It leads to the message where it was posted, for a reader who may go there; in the window it is forwarded from, nowhere.
  const opens = useOpensHere(shared.channelID ?? "") && !props.whole;
  const to = opens ? { channel: shared.channelID!, ts: shared.ts } : undefined;
  if (covered && !seen) {
    return (
      <div className="m-shared-card m-covered">
        <CoveredWords t={t} mentions={mentionsMe(shared.text, props.me)} onShow={() => setSeen(true)} />
      </div>
    );
  }
  // An app writes under the name and the picture it gives each message; a person goes by the name they have now.
  const app = !covered && Boolean(writer?.is_bot);
  const name = covered ? t("hiddenPerson") : (!app && props.names[shared.author]) || shared.authorName || props.names[shared.author] || "";
  const under = covered || (!app && props.names[shared.author]) ? undefined : shared.under;
  const kit = drawn(shared.blocks), rich = richBlocks(shared.blocks), cards = shared.cards ?? [];
  const words = kit ? null : rich.length > 0 ? foldRich(rich) : foldText(shared.text), drawnBy = foldKit(kit ? blocksOf(shared.blocks) : [], cards);
  const long = !props.whole && Boolean(words?.cut || drawnBy.cut), all = !long || open;
  const said = all ? { rich, text: shared.text } : { rich: words && "blocks" in words ? words.blocks : rich, text: words && "text" in words ? words.text : shared.text };
  const put = all ? { blocks: kit ? shared.blocks : undefined, cards } : { blocks: kit ? drawnBy.blocks : undefined, cards: drawnBy.cards };
  // A direct message has no name; a channel the reader doesn't see comes without its own.
  const posted = shared.reply ? "postedInThread" : "postedIn";
  const where = place ? <ChannelWords said={t(posted, { channel: AT })} name={place} locked={locked} marking="always" hashIcon size={13} />
    : direct ? t("directMessage") : t(posted, { channel: t("privateChannelMark") });
  return (
    <div className="m-shared-card">
      <div className="m-shared-head">
        <WriterFace under={under} name={name} size={36} id={covered ? undefined : shared.author} />
        <div>
          <span className="m-shared-name">{name}</span>
          {app && <span className="m-bot-word">{t(writer?.is_workflow_bot ? "wfWorkflowWord" : "appWord")}</span>}
          <SentTime t={t} language={props.language} at={when(shared.ts)} to={to} className="m-shared-when">{cardWhen(t, props.language, shared.ts)}</SentTime>
          <div className="m-shared-where">{to ? <a className="m-sent-link" href={messageLink(to.channel, to.ts)}>{where}</a> : where}</div>
        </div>
      </div>
      {!kit && (rich.length > 0 || shared.text.trim()) && (
        <div className="m-text">
          {rich.length > 0 ? <RichBlocks blocks={said.rich} names={props.names} me={props.me} shares /> : <MrkdwnText text={said.text} names={props.names} me={props.me} />}
        </div>
      )}
      {(put.blocks !== undefined || put.cards.length > 0) && <MessageKit still="gray" channel="" ts={shared.ts} blocks={put.blocks} cards={put.cards} language={props.language} />}
      {long && (
        <button type="button" className="m-link-button m-shared-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          {t(open ? "cardLess" : "wordsMoreUncounted")} <I.Caret size={12} />
        </button>
      )}
      {shared.contact && <ContactCard t={t} contact={shared.contact} />}
      {shared.files && shared.files.length > 0 && <MessageFiles t={t} language={props.language} files={shared.files} me="" sender={name} at={when(shared.ts)} />}
      {shared.carried?.map((one) => <SharedCard key={`${one.channelID}${one.ts}`} {...props} shared={one} />)}
    </div>
  );
}
