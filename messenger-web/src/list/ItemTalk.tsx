// An item's thread: "코멘트 추가" in the item's window turns it to the thread —
// back to the item, the item's name, its comments and the box to write in
// (what threads on items are for, until it has one), and beside them the
// conversations the item was shared in ("관련 스레드"). Opened at once when the
// reader came to the item from a comment (their activity).
import { useState } from "react";

import { messagePath } from "../address";
import { callMethod } from "../api";
import { TalkView, type useComments } from "../Comments";
import type { ConversationLinkShare } from "../conversationsWire.generated";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { SharedOn } from "../SharedOn";
import { useRead } from "../useRead";
import { CellView, useList } from "./Cell";
import { primaryOf, type Column, type Item } from "./model";

export function ItemTalk(props: { item: Item; columns: Column[]; file: string; owner: boolean; comments: ReturnType<typeof useComments>; onBack: () => void; onClose?: () => void }) {
  const list = useList();
  const { t } = list;
  const [related, setRelated] = useState(false);
  const name = primaryOf(props.columns);
  const talk = props.comments.at(props.item.id)[0];
  return (
    <aside className="m-item-pane m-item-talk" aria-label={t("thread")}>
      <div className="m-dialog-head">
        <button type="button" className="m-icon-button" aria-label={t("backToItem")} title={t("backToItem")} onClick={props.onBack}><I.ArrowLeft size={18} /></button>
        <h2>{t("thread")}</h2>
        <span className="m-item-talk-of">
          <I.ListTable size={14} />
          {props.item.cells[name.id] === undefined ? t("untitledItem") : <CellView column={name} item={props.item} />}
        </span>
        {props.onClose && <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>}
      </div>
      <div className="m-tabs" role="tablist" aria-label={t("thread")}>
        <button type="button" role="tab" aria-selected={!related} className="m-tab" onClick={() => setRelated(false)}>{t("commentsWord")}</button>
        <button type="button" role="tab" aria-selected={related} className="m-tab" onClick={() => setRelated(true)}>{t("relatedThreads")}</button>
      </div>
      <div className="m-item-body">
        {related ? <Related file={props.file} item={props.item.id} /> : (
          <>
            {props.comments.talks && !talk && (
              <div className="m-item-talk-about">
                <strong><I.BulletList size={14} /> {t("itemThreadsAll")}</strong>
                <p>{t("itemThreadsAbout")}</p>
              </div>
            )}
            {props.comments.why && !props.comments.talks && <ReadFailed t={t} why={props.comments.why} words={t("commentsFailed")} onRetry={props.comments.again} />}
            {props.comments.talks && <TalkView
              t={t}
              language={list.language}
              me={list.me}
              names={list.named.users}
              file={props.file}
              owner={props.owner}
              talk={talk}
              anchor={props.item.id}
              put={props.comments.put}
              placeholder={t("itemThreadPlaceholder")}
            />}
          </>
        )}
      </div>
    </aside>
  );
}

/** The messages the item was shared in, of the conversations the reader reads, each opening its thread. */
function Related({ file, item }: { file: string; item: string }) {
  const list = useList();
  const { t } = list;
  const read = useRead<ConversationLinkShare>(`${file}|${item}`, async (cursor) => {
    const answer = await callMethod("conversations.linkShares", { file, item, cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: answer.shares, next: answer.response_metadata.next_cursor };
  });
  useLive((event) => {
    if (event.type === "message" && (event.subtype === "message_deleted" || JSON.stringify(event).includes(item))) read.reload();
  });
  return (
    <div className="m-item-related">
      {read.items.map((one) => (
        <SharedOn
          key={`${one.channel}-${one.ts}`}
          t={t}
          language={list.language}
          place={{ channel: one.channel, name: one.channel_name, ts: one.ts }}
          names={list.named.users}
          me={list.me}
          title={list.named.channels(one.channel) ?? one.channel_name}
          onOpen={({ channel, ts, thread }) => list.openAddress(messagePath(channel, ts, thread))}
        />
      ))}
      <ReadEnd t={t} read={read} words={t("relatedFailed")} />
      {read.known && !read.why && read.items.length === 0 && <p className="m-dim">{t("relatedNone")}</p>}
    </div>
  );
}
