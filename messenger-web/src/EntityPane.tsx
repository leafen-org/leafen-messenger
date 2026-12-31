// A Work Object's details in a pane beside the conversation: its product and
// title, tabs Details · Conversations · Comments, its full-size preview
// (EntityPreview.tsx), what the app says of it
// (asked as it opens — entity_details_requested — the card's own until it
// answers), its fields edited with the pencil, its actions at the foot (two,
// the rest under More actions with Copy link and View in app), where it was
// shared, and its comments, which the app keeps (EntityComments.tsx).
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { acted } from "./act";
import { callMethod } from "./api";
import { askedAgain, useBefore, useTurn } from "./besidePane";
import { EntityComments } from "./EntityComments";
import { EntityFailed, type EntityFailure } from "./EntityFailed";
import { EntityPreview, type Preview } from "./EntityPreview";
import { ReadFailed, whyWords } from "./FailedLine";
import { copyText } from "@leafen/shared-web/copyText";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import type { MessageObject } from "./messagesWire.generated";
import { linkTarget } from "./mrkdwn";
import { wordsSaid } from "./wordsSaid";
import { ScreenBoundary } from "./ScreenBoundary";
import type { SearchMessageMatch } from "./searchWire.generated";
import { Menu } from "./Under";
import { ActionButton, fieldLabel, fieldsOf, FieldValue, pressAction, Product, type Entity, type EntityPlace } from "./WorkObject";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Tab = "details" | "conversations" | "comments";
/** Where an entity is, as each call about it says. */
export type EntityAsked = { channel: string; ts: string; url: string };
// A message the thing was shared in, as search.messages finds it.
type Shared = Pick<SearchMessageMatch, "channel"> & Pick<MessageObject, "ts" | "text">;

const newRequest = () => Math.random().toString(36).slice(2);
const wordsOf = (value: unknown) => String(value ?? "");

export function EntityPane({ t, names, me }: { t: Words; names: Record<string, string>; me: string }) {
  const [open, setOpen] = useState<{ place: EntityPlace; tab: Tab } | null>(null);
  useLive((event) => {
    if (event.type === "open_entity") (setOpen({ place: event.place as EntityPlace, tab: (event.tab as Tab) ?? "details" }), askedAgain("entity"));
  });
  const at = open ? `${open.place.channel}${open.place.ts}${open.place.url}` : undefined;
  useTurn("entity", at);
  const before = useBefore("entity");
  if (!open) return null;
  return (
    <ScreenBoundary key={at} t={t} card>
      <Pane t={t} names={names} me={me} place={open.place} first={open.tab} behind={!before} onClose={() => setOpen(null)} />
    </ScreenBoundary>
  );
}

function Pane(props: { t: Words; names: Record<string, string>; me: string; place: EntityPlace; first: Tab; behind: boolean; onClose: () => void }) {
  const { t, place } = props;
  const [tab, setTab] = useState<Tab>(props.first);
  const [entity, setEntity] = useState<Entity>(place.entity);
  const [failed, setFailed] = useState<EntityFailure | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [signIn, setSignIn] = useState("");
  const [editing, setEditing] = useState<Record<string, string> | null>(null);
  // Its fields' words as the pencil was pressed: what the app answers since is nothing typed here.
  const opened = useRef<Record<string, string>>({});
  // What the app said of a field it didn't take, by its key.
  const [wrong, setWrong] = useState<Record<string, string>>({});
  const [more, setMore] = useState(false);
  const asked = useRef("");
  // Beside the conversation, under the bars over it.
  const [top, setTop] = useState(0);
  useLayoutEffect(() => setTop(Math.max(0, document.querySelector(".m-panel")?.getBoundingClientRect().top ?? 0)), []);
  const where = { channel: place.channel, ts: place.ts, url: place.url };
  const askDetails = () => {
    asked.current = newRequest();
    // Refused, it says why; the app not asked, the card's own stays.
    void callMethod("entities.open", { ...where, request: asked.current }).then((answer) => {
      if (!answer.ok) setFailed({ custom_message: whyWords(t, answer.error) });
      // The app's own answer, where it came before this one, says more of it.
      else setPreview((now) => now ?? ((answer.preview as Preview | undefined) ?? null));
    });
  };
  useEffect(askDetails, []);
  const shared = useRead<Shared>(tab === "conversations" ? place.url : "", async (cursor) => {
    const page = Number(cursor || 1);
    const answer = await callMethod("search.messages", { query: place.url, count: "20", page: String(page) });
    if (!answer.ok) return { why: answer.error };
    const found = answer.messages;
    return { items: found.matches, next: page < found.paging.pages ? String(page + 1) : "" };
  });
  useLive((event) => {
    if (event.type === "entity_details" && event.request === asked.current) {
      const given = event.metadata as Entity | undefined;
      if (given?.entity_payload) (setEntity((now) => ({ ...now, ...given })), setPreview((event.preview as Preview | undefined) ?? null));
      setFailed((event.error as typeof failed) ?? null);
      setSignIn(String(event.user_auth_url ?? ""));
    }
  });
  const attributes = entity.entity_payload?.attributes;
  const fields = fieldsOf(entity);
  // Those whose value is words; a person's or a picture's is changed in the app.
  const editable = fields.filter((field) => field.edit?.enabled && (field.value === undefined || field.value === null || typeof field.value === "string" || typeof field.value === "number"));
  const actions = entity.entity_payload?.actions;
  const save = async () => {
    if (!editing) return;
    // What changed, and no more: the rest is the app's as it was.
    const changed = Object.entries(editing).filter(([key, value]) => value !== opened.current[key]);
    if (changed.length === 0) return setEditing(null);
    const values = Object.fromEntries(changed.map(([key, value]) => [key, { [`${key}.input`]: { type: "plain_text_input", value } }]));
    asked.current = newRequest();
    const answer = await acted("entities.edit", { ...where, request: asked.current, values: JSON.stringify(values) });
    const said = (answer.errors ?? {}) as Record<string, unknown>;
    setWrong(Object.fromEntries(Object.entries(said).map(([key, why]) => [key, String(why)])));
    if (answer.ok && Object.keys(said).length === 0) setEditing(null);
  };
  const target = linkTarget(entity.url ?? place.url);
  return (
    <aside className="m-wo-pane" aria-label={attributes?.title?.text} style={{ top }} hidden={props.behind}>
      <header>
        <Product entity={entity} app={place.app} />
        {editable.length > 0 && !editing && (
          <button type="button" className="m-icon-button" aria-label={t("edit")} title={t("edit")}
            onClick={() => (setWrong({}), (opened.current = Object.fromEntries(editable.map((field) => [field.key, wordsOf(field.value)]))), setEditing(opened.current))}>
            <I.Edit size={16} />
          </button>
        )}
        <button type="button" className="m-icon-button" aria-label={t("woRefresh")} title={t("woRefresh")} onClick={askDetails}><I.Refresh size={16} /></button>
        <button type="button" className="m-icon-button" data-back="" aria-label={t("close")} onClick={props.onClose}><I.Close size={16} /></button>
      </header>
      <h2>{attributes?.title?.text}</h2>
      <nav className="m-wo-tabs" role="tablist">
        {(["details", "conversations", ...(entity.entity_comments ? ["comments" as const] : [])] as Tab[]).map((one) => (
          <button key={one} type="button" role="tab" aria-selected={tab === one} onClick={() => setTab(one)}>
            {t(one === "details" ? "woDetails" : one === "conversations" ? "woConversations" : "woCommentsTab")}
          </button>
        ))}
      </nav>
      <div className="m-wo-body">
        {failed && <EntityFailed t={t} failed={failed} words={t("woFailed")} />}
        {signIn && linkTarget(signIn) && <a className="m-green" href={linkTarget(signIn)!} target="_blank" rel="noreferrer noopener">{t("woSignIn")}</a>}
        {tab === "details" && preview && <EntityPreview t={t} preview={preview} title={attributes?.title?.text ?? ""} />}
        {tab === "details" && (
          <dl className="m-wo-fields m-wo-all">
            {fields.map((field) => (
              <div key={field.key}>
                <dt>{fieldLabel(t, field)}</dt>
                <dd>
                  {editing && field.key in editing
                    ? (
                      <>
                        <input value={editing[field.key]} aria-invalid={Boolean(wrong[field.key])} onChange={(event) => setEditing({ ...editing, [field.key]: event.target.value })} />
                        {wrong[field.key] && <small className="m-kit-wrong" role="alert">{wrong[field.key]}</small>}
                      </>
                    )
                    : <FieldValue field={field} />}
                </dd>
              </div>
            ))}
          </dl>
        )}
        {tab === "details" && editing && (
          <div className="m-modal-buttons">
            <button type="button" className="m-plain" onClick={() => setEditing(null)}>{t("cancel")}</button>
            <button type="button" className="m-green" onClick={() => void save()}>{t("save")}</button>
          </div>
        )}
        {tab === "conversations" && (
          <ul className="m-wo-shared">
            {shared.why && <li><ReadFailed t={t} why={shared.why} words={t("woConversationsFailed")} onRetry={shared.again} /></li>}
            {shared.known && !shared.why && shared.items.length === 0 && <li className="m-dim">{t("woNoConversations")}</li>}
            {shared.items.map((one) => (
              <li key={`${one.channel.id}${one.ts}`}>
                <button type="button" className="m-link-button" onClick={() => broadcast({ type: "open_message", channel: one.channel.id, ts: one.ts })}>
                  #{one.channel.name ?? one.channel.id}
                </button>
                <span className="m-dim"> {wordsSaid(one, props.names).split("\n")[0]}</span>
              </li>
            ))}
            {shared.left && !shared.why && <li><button type="button" className="m-link-button" disabled={shared.reading} onClick={shared.next}>{t("showMore")}</button></li>}
          </ul>
        )}
        {tab === "comments" && <EntityComments t={t} names={props.names} me={props.me} where={where} onSignIn={setSignIn} />}
      </div>
      <footer className="m-wo-foot">
        {(actions?.primary_actions ?? []).slice(0, 2).map((action) => <ActionButton key={action.action_id} place={{ ...place, entity }} action={action} inDetails />)}
        <span className="m-menu-holder">
          <button type="button" className="m-block-button" aria-expanded={more} onClick={() => setMore(!more)}>{t("woMoreActions")} <I.Caret size={12} /></button>
          {more && (
            <Menu onClose={() => setMore(false)}>{() => <>
              {(actions?.overflow_actions ?? []).slice(0, 5).map((action) => (
                <button key={action.action_id} type="button" role="menuitem" onClick={() => (setMore(false), pressAction({ ...place, entity }, action, true))}>{action.text}</button>
              ))}
              <button type="button" role="menuitem" onClick={() => (setMore(false), void copyText(entity.url ?? place.url))}>{t("copyLink")}</button>
              {target && <a role="menuitem" href={target} target="_blank" rel="noreferrer noopener" onClick={() => setMore(false)}>{t("woViewInApp")}</a>}
            </>}</Menu>
          )}
        </span>
      </footer>
    </aside>
  );
}
