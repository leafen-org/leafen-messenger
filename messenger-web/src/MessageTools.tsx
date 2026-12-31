// The tools that come over a message the pointer is on: quick reactions, more reactions,
// its thread, forwarding it, a to-do, and its menu (edit, save, a reminder, pin, delete) —
// opened by a right-click too, at the pointer, the tools before it among its lines.
// A line of the messenger's own (LineRow.tsx) has some of them.
import { Apart } from "@leafen/shared-web/boxFault";
import { copyText } from "@leafen/shared-web/copyText";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { useContext, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";

import { useReacts, useStays } from "./channelRules";
import { act, sayDone } from "./act";
import { callMethod } from "./api";
import { isDirect, useChannelPlaced } from "./channelNames";
import { Confirm } from "./Confirm";
import { CustomTime } from "./CustomTime";
import { DeleteMessage } from "./DeleteMessage";
import { EmojiPicker } from "./EmojiPicker";
import { emojiTitle, useEmojiNames } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import { focusBoxUnder } from "./focusPlaces";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { MessageCard } from "./MessageCard";
import { rowBeside } from "./messageRows";
import { AppShortcutRow } from "./kit/AppShortcutRow";
import { runShortcut } from "./kit/useOffers";
import { startedNames } from "./workflow/reactionStarts";
import { when, type MessageActions, type ShownMessage } from "./Message";
import { wordsSaid } from "./wordsSaid";
import { narrow } from "./phone";
import { useQuick } from "./quick";
import { reminderChoices } from "./schedule";
import { useFoldedTools } from "./oneAtATime";
import { besideButton, Catch, Menu, pointPlace } from "./Under";
import type { Word, Words } from "./words";
import { inOrder, MenuParts } from "./MenuParts";
import { MESSAGE_TOOLS, type MenuLine } from "./menuOrder";
import { Submenu, SubmenuRow } from "./Submenu";
import { AddToList } from "./AddToList";
import { CodeChannelNew } from "./CodeChannelNew";
import { broadcast } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { useGuest } from "./guest";
import type { Rights } from "./messageRights";
import { ShortcutFinder } from "./ShortcutFinder";
import { EVERY } from "./workspaceRules";

/** What was asked of a message's tools: by a key on it, its menu by a right-click where the pointer was, a reaction by the button
 * after those it has. */
export type Asked = "react" | "delete" | "unpin" | "remind" | "menu" | "list" | { x: number; y: number } | { react: DOMRect } | null;

/** The tools a line of the messenger's own has, and the lines of its ⋮: with none said, a message's all. */
export type Offered = { tools: readonly (typeof MESSAGE_TOOLS)[number][]; rows?: readonly MenuLine[]; picked?: boolean };
/** Those over a card of the pinned messages: a reaction is picked there, never one at a press. */
export const PINNED: Offered = { tools: ["react", "reply", "todo", "share"], picked: true };

// How high the reactions' picker is.
const PICKER = 486;

export const Tools = (its: Shown) => <Apart><MessageTools {...its} /></Apart>;
type Shown = {
  t: Words;
  language: string;
  message: ShownMessage;
  actions: MessageActions;
  onEdit: () => void;
  // What of it is the reader's to do (messageRights.ts).
  may: Rights;
  // Done then let go.
  asked?: Asked;
  onAsked?: () => void;
  // Those of a line of the messenger's own, and how it looks in the windows that ask about it; none: a message's.
  offers?: Offered;
  card?: ReactNode;
  // A tool of the place it is shown in, after the rest.
  own?: ReactNode;
};

function MessageTools(props: Shown) {
  const { t, message, actions, onEdit, may } = props;
  const quick = useQuick(useChannelPlaced(may.channel) || EVERY);
  const [picking, setPicking] = useState(false);
  // Open at its ⋮, or where the pointer asked for it.
  const [menu, setMenu] = useState<boolean | { x: number; y: number }>(false);
  const [reminding, setReminding] = useState(false);
  const [customReminder, setCustomReminder] = useState(false);
  const [organizing, setOrganizing] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [listing, setListing] = useState(false);
  const [coding, setCoding] = useState(false);
  const todo = actions.todoAt?.(message.ts), saved = !todo && Boolean(message.saved);
  // In the simplified layout the tools over a message are its menu's first; so they are of one at the pointer.
  const folded = useFoldedTools() || typeof menu === "object";
  const [confirming, setConfirming] = useState(false);
  const [unpinning, setUnpinning] = useState(false);
  const [takingOut, setTakingOut] = useState(false);
  useEffect(() => {
    if (!props.asked) return;
    // Delete on a message asks only where one may.
    if (props.asked === "delete") setConfirming(may.remove);
    else if (props.asked === "unpin") setUnpinning(true);
    else if (props.asked === "remind") setCustomReminder(true);
    else if (props.asked === "menu") setMenu(true);
    else if (props.asked === "list") setListing(true);
    else if (props.asked !== "react" && "x" in props.asked) setMenu(props.asked);
    else {
      // By its key, over the message from where its picture is, or under it where there is no room over it and there is under;
      // by the button after its reactions, there.
      const by = props.asked === "react" ? toMessage()?.getBoundingClientRect() : props.asked.react;
      const under = by && by.top < PICKER + 8 && window.innerHeight - by.bottom >= PICKER + 8;
      setPlace(by ? { position: "fixed", ...(under ? { top: by.bottom, bottom: "auto" } : { top: "auto", bottom: Math.max(8, Math.min(window.innerHeight - by.top, window.innerHeight - PICKER - 8)) }),
        insetInlineStart: sidesOf(by).start + (props.asked === "react" ? 20 : 0), insetInlineEnd: "auto" } : {});
      askedFrom.current = document.activeElement?.closest<HTMLElement>(".m-editor") ?? null;
      setPicking(true);
    }
    props.onAsked?.();
  }, [props.asked]);
  const tools = useRef<HTMLDivElement>(null);
  // A window its menu opened gives the keys back to the message as it closes.
  const toMessage = () => tools.current?.closest<HTMLElement>("[data-ts], .m-search-card");
  const [place, setPlace] = useState<CSSProperties>({});
  // The box a reaction was asked for from (useAppShortcuts.ts): it has the keys again, not the message.
  const askedFrom = useRef<HTMLElement | null>(null);
  // The reactions' picker opens under the button that opened it, or over it
  // where the window has no room for it, over everything else (the list's
  // edges don't cut it).
  const placeAt = (by: HTMLButtonElement) => {
    askedFrom.current = null;
    const button = by.getBoundingClientRect();
    const insetInlineEnd = window.innerWidth - sidesOf(button).end;
    setPlace(
      window.innerHeight - button.bottom > PICKER + 12
        ? { position: "fixed", top: button.bottom + 4, insetInlineEnd, bottom: "auto" }
        : { position: "fixed", bottom: window.innerHeight - button.top + 4, insetInlineEnd, top: "auto" },
    );
  };
  // The menu beside its ⋮, placed by its own height once drawn and again as
  // a row comes in later (Under.tsx); on a phone it is a sheet (phone.css).
  const kebab = useRef<HTMLButtonElement>(null);
  const menuBox = useRef<HTMLDivElement>(null);
  const [menuPlace, setMenuPlace] = useState<CSSProperties>({ visibility: "hidden" });
  useLayoutEffect(() => {
    const box = menuBox.current;
    if (!menu || !box || narrow()) return;
    const set = () => {
      const at = kebab.current?.getBoundingClientRect();
      // Its whole height with its edges, scrolled or not.
      const height = box.scrollHeight + box.offsetHeight - box.clientHeight;
      if (typeof menu === "object") setMenuPlace(pointPlace(menu, box.offsetWidth, height));
      else if (at) setMenuPlace(besideButton(at, box.offsetWidth, height));
    };
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    return () => sized.disconnect();
  }, [menu]);
  // The thread it begins or is in, or would begin: its replies'
  // notifications are turned on or off from any of its messages, before the
  // first reply too.
  const thread = message.thread || message.ts;
  // What the apps offer on a message.
  const apps = useContext(KitPlaceContext);
  // In a conversation that only stays to be read it is neither changed nor pinned; nor reacted to where its people are
  // parted or its keeper is cut off, nor deleted or marked in an archived channel.
  const stays = useStays(apps?.channel), reacts = useReacts(apps?.channel);
  const archived = stays === "archived";
  const guest = useGuest();
  // One's own reply in a channel is sent to the channel as well, or taken out of it.
  const sentToo = message.subtype === "thread_broadcast";
  // A line of the messenger's own has a few of them alone.
  const { offers } = props;
  const has = (tool: Offered["tools"][number]) => !offers || offers.tools.includes(tool);
  const rowsOf = (rows: { [line in MenuLine]?: ReactNode }) =>
    (offers?.rows ? (Object.fromEntries(Object.entries(rows).filter(([line]) => (offers.rows as readonly string[]).includes(line))) as typeof rows) : rows);
  // The message in the windows that ask about it.
  const card = (large = false, gray = false) => props.card ?? (
    <MessageCard t={t} language={props.language} name={message.name} at={when(message.ts)} message={message} names={apps?.names ?? {}} me={actions.me} large={large} gray={gray} />
  );
  const pickShortcut = (one: { app_id: string; callback_id: string }) => {
    setMenu(false);
    void runShortcut(t, one, { channel: apps?.channel ?? "", ts: message.ts });
  };
  // Five here; any of them found in a window of their own.
  const [finding, setFinding] = useState(false);
  const offered = apps?.offers.shortcuts.filter((one) => one.type === "message") ?? [];
  // Said by their names in the screen's language once read.
  useEmojiNames();
  // 환경설정 › 메시지 및 미디어 "메시지에서 원클릭 반응 표시" (on as it comes).
  const oneClick = useMyPref("quick_reactions") !== "false";
  const reacted = (name: string) => message.reactions?.some((r) => r.name === name && r.users.includes(actions.me)) ?? false;
  return (
    // A tool pressed closes the menu: on a phone the two rise together, the
    // menu under the tools, and what the tool opens stands alone.
    <div className="m-tools" role="toolbar" ref={tools} onClick={(event) => event.target === event.currentTarget && setMenu(false)}>
      {inOrder(MESSAGE_TOOLS, {
        react: has("react") && reacts && (
          <>
            {oneClick && !offers?.picked && quick.map((name) => (
              <button
                key={name}
                type="button"
                className="m-tool m-tool-quick"
                aria-label={t("reactWith", { emoji: emojiTitle(name) })}
                onClick={() => (setMenu(false), actions.onReact(message.ts, name, !reacted(name)))}
              >
                <EmojiFace name={name} />
              </button>
            ))}
            <button
              type="button"
              className="m-tool"
              aria-label={t("addReaction")}
              onClick={(event) => {
                placeAt(event.currentTarget);
                setMenu(false);
                setPicking(!picking);
              }}
            >
              <I.Smile size={18} />
            </button>
          </>
        ),
        reply: has("reply") && actions.onThread && (
          <button type="button" className="m-tool" aria-label={t("replyInThread")} onClick={() => (setMenu(false), actions.onThread?.(message.ts))}>
            <I.Thread size={18} />
          </button>
        ),
        todo: has("todo") && actions.onRemind && (
          <button
            type="button"
            className={`m-tool${todo ? " m-tool-on" : ""}`}
            aria-label={t("addTodo")}
            onClick={() => (setMenu(false), actions.onRemind?.(message.ts, todo ? null : undefined))}
          >
            <I.CheckCircle size={18} filled={Boolean(todo)} />
          </button>
        ),
        share: has("share") && actions.onForward && (
          <button type="button" className="m-tool" aria-label={t("forwardMessage")} title={t("forwardMessage")} onClick={() => (setMenu(false), actions.onForward?.(message))}>
            <I.Forward size={18} />
          </button>
        ),
      })}
      {props.own}
      {(
        <button
          type="button"
          className="m-tool m-tool-more"
          aria-label={t("moreActions")}
          ref={kebab}
          onClick={() => {
            setPicking(false);
            setMenu(!menu);
          }}
        >
          <I.Kebab size={18} />
        </button>
      )}
      {picking && <Catch onClose={() => setPicking(false)} />}
      {picking && (
        <EmojiPicker
          t={t}
          style={place}
          // Closed by Esc, the message it was opened on has the focus again.
          onClose={() => (setPicking(false), (askedFrom.current ?? toMessage())?.focus())}
          starts={(name) => startedNames(apps?.channel, name)}
          onPick={(name) => {
            setPicking(false);
            actions.onReact(message.ts, name, !reacted(name));
          }}
        />
      )}
      {menu && (
        <Menu style={narrow() ? undefined : menuPlace} box={menuBox} onClose={() => setMenu(false)}>{() => <>
          <MenuParts t={t} menu="message" rows={rowsOf({
            react: folded && reacts && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); if (kebab.current) placeAt(kebab.current); setPicking(true); }}>
                <I.Smile size={18} /><span>{t("addReaction")}</span><kbd>R</kbd>
              </button>
            ),
            reply: folded && actions.onThread && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onThread?.(message.ts); }}>
                <I.Thread size={18} /><span>{t("replyInThreadLine")}</span><kbd>T</kbd>
              </button>
            ),
            todo: folded && actions.onRemind && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onRemind?.(message.ts, todo ? null : undefined); }}>
                <I.CheckCircle size={18} /><span>{t("addTodo")}</span><kbd>A</kbd>
              </button>
            ),
            share: folded && actions.onForward && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onForward?.(message); }}>
                <I.Forward size={18} /><span>{t("forwardMessage")}</span><kbd>F</kbd>
              </button>
            ),
            edit: may.edit && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); onEdit(); }}>
                <I.Edit size={18} /><span>{t("editMessage")}</span>
                <kbd>E</kbd>
              </button>
            ),
            "copy-link": actions.onCopyLink && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onCopyLink?.(message.ts); }}>
                <I.LinkIcon size={18} /><span>{t("copyLink")}</span>
                <kbd>L</kbd>
              </button>
            ),
            "copy-text": message.text && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); void copyText(wordsSaid(message, apps?.names ?? {})); }}>
                <I.TextField size={18} /><span>{t(narrow() ? "copyWords" : "copyMessage")}</span>
                {!narrow() && <kbd>⌘C</kbd>}
              </button>
            ),
            "to-channel": may.toChannel && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); if (sentToo) setTakingOut(true); else actions.onBroadcast?.(message, true); }}>
                <span>{t(sentToo ? "replyOutOfChannel" : "replyToChannel")}</span>
              </button>
            ),
            mark: actions.onMarkUnread && !archived && (
              <button type="button" role="menuitem" onClick={() => { setMenu(false); actions.onMarkUnread?.(message.ts); }}>
                <I.Unreads size={18} /><span>{t("markUnread")}</span>
                <kbd>U</kbd>
              </button>
            ),
            remind: actions.onRemind && (
              <SubmenuRow open={reminding} onOpen={() => setReminding(true)} onClose={() => setReminding(false)} row={<><I.Clock size={18} /><span>{t(todo ? "editReminder" : "addReminder")}</span><I.CaretRight size={14} /></>}>
                <Submenu className="m-submenu-times">
                  {reminderChoices(t, props.language).map(([label, due]) => (
                    <button key={label} type="button" role="menuitem" onClick={() => { setMenu(false); setReminding(false); actions.onRemind?.(message.ts, due); }}>
                      <span>{label}</span>
                    </button>
                  ))}
                  <button type="button" role="menuitem" onClick={() => { setMenu(false); setReminding(false); setCustomReminder(true); }}>
                    <span>{t("customEllipsis")}</span>
                    <kbd>M</kbd>
                  </button>
                </Submenu>
              </SubmenuRow>
            ),
            save: (
              <button type="button" role="menuitem" className={saved ? "m-menu-on" : undefined} onClick={() => { setMenu(false); actions.onSave(message.ts, !saved); }}>
                <I.Bookmark size={18} filled={saved} /><span>{t(todo ? "moveToSavedOne" : saved ? "removeSaved" : "saveForLater")}</span>
                <kbd>⇧⌘S</kbd>
              </button>
            ),
            clear: todo && actions.onClearTodo && (
              <button type="button" role="menuitem" className="m-danger" onClick={() => { setMenu(false); actions.onClearTodo?.(message.ts); }}>
                <I.Eraser size={18} /><span>{t("clearTodos")}</span>
              </button>
            ),
            follow: thread && apps?.channel && <FollowItem t={t} channel={apps.channel} ts={thread} onClose={() => setMenu(false)} />,
            organize: (
              <SubmenuRow open={organizing} onOpen={() => setOrganizing(true)} onClose={() => setOrganizing(false)} row={<><span>{t("organize")}</span><I.CaretRight size={14} /></>}>
                <Submenu>
                  {!stays && (
                    <button type="button" role="menuitem" onClick={() => { setMenu(false); setOrganizing(false); if (message.pinnedBy) setUnpinning(true); else actions.onPin(message.ts, true); }}>
                      <I.Pin size={18} /><span>{t(pinWord(Boolean(message.pinnedBy), apps?.channel ?? ""))}</span>
                      <kbd>P</kbd>
                    </button>
                  )}
                  {message.text && (
                    <button type="button" role="menuitem" onClick={() => { setMenu(false); setOrganizing(false); setListing(true); }}>
                      <I.ListTable size={18} /><span>{t("addToList")}</span>
                      <kbd>V</kbd>
                    </button>
                  )}
                </Submenu>
              </SubmenuRow>
            ),
            "code-channel": !guest && apps?.channel && (
              <button type="button" role="menuitem" onClick={() => (setMenu(false), setCoding(true))}><I.Code size={18} /><span>{t("codeChannelMake")}</span></button>
            ),
            "connect-apps": (
              <SubmenuRow open={connecting} onOpen={() => setConnecting(true)} onClose={() => setConnecting(false)} row={<><span>{t("connectToApps")}</span><I.CaretRight size={14} /></>}>
                <Submenu className="m-app-rows">
                  {offered.slice(0, 5).map((one) => (
                    <AppShortcutRow key={`${one.app_id}-${one.callback_id}`} shortcut={one} app={apps?.offers.apps.find((app) => app.id === one.app_id)} onPick={() => pickShortcut(one)} />
                  ))}
                  <button type="button" role="menuitem" onClick={() => (setMenu(false), setConnecting(false), setFinding(true))}>
                    <span>{t("moreShortcuts")}</span>
                  </button>
                </Submenu>
              </SubmenuRow>
            ),
            delete: may.remove && (
              <button
                type="button"
                role="menuitem"
                className="m-danger"
                onClick={() => {
                  setMenu(false);
                  setConfirming(true);
                }}
              >
                <span>{t("deleteMessage")}</span>
                <kbd>delete</kbd>
              </button>
            ),
          })} />
        </>}</Menu>
      )}
      {coding && apps && <CodeChannelNew t={t} language={props.language} message={message} channel={apps.channel} me={actions.me} names={apps.names} onClose={() => setCoding(false)} />}
      {finding && (
        <ShortcutFinder t={t} card={card()} shortcuts={offered} apps={apps?.offers.apps ?? []} back={toMessage} onClose={() => setFinding(false)}
          onPick={(one) => (setFinding(false), pickShortcut(one))} />
      )}
      {listing && <AddToList t={t} channel={apps?.channel ?? ""} ts={message.ts} me={actions.me} names={apps?.names ?? {}} onClose={() => setListing(false)}
        name={() => [{ type: "text", text: wordsSaid(message, apps?.names ?? {}).split("\n")[0]!.trim() }]} />}
      {customReminder && (
        <CustomTime
          t={t}
          language={props.language}
          title={t("reminderTitle")}
          reminder
          onClose={() => setCustomReminder(false)}
          onPick={(due) => {
            setCustomReminder(false);
            focusBoxUnder(toMessage());
            actions.onRemind?.(message.ts, due);
          }}
        />
      )}
      {unpinning && (
        <Confirm t={t} back={toMessage} title={t("unpinTitle")} help={t("unpinAsk")} yes={t("unpinTitle")} onClose={() => setUnpinning(false)}
          onYes={() => {
            setUnpinning(false);
            actions.onPin(message.ts, false);
          }}>
          {card(true)}
        </Confirm>
      )}
      {confirming && (
        <DeleteMessage t={t} message={message} channel={apps?.channel ?? ""} me={actions.me} back={toMessage} onClose={() => setConfirming(false)}
          onDelete={(files) => {
            setConfirming(false);
            // The row beside it has the keys as it goes.
            const beside = rowBeside(toMessage());
            actions.onDelete(message.ts, files);
            requestAnimationFrame(() => (document.activeElement === document.body || !document.activeElement) && beside?.focus({ preventScroll: true }));
          }}>
          {card(false, true)}
        </DeleteMessage>
      )}
      {takingOut && (
        <Confirm t={t} back={toMessage} title={t("outOfChannelTitle")} help={t("outOfChannelAsk")} yes={t("outOfChannelYes")} onClose={() => setTakingOut(false)}
          onYes={() => (setTakingOut(false), actions.onBroadcast?.(message, false))}>
          {card()}
        </Confirm>
      )}
    </div>
  );
}


/** Pinning a message, said for where it is: a channel's, or a direct or group direct message's
 * ("this conversation"). */
function pinWord(pinned: boolean, conversation: string): "pinToChannel" | "unpinFromChannel" | "pinToConversation" | "unpinFromConversation" {
  const channel = !isDirect(conversation);
  return pinned ? (channel ? "unpinFromChannel" : "unpinFromConversation") : channel ? "pinToChannel" : "pinToConversation";
}

/** Following a thread from its first message, or no more — its words to follow and bell the thread's ⋮'s own. */
export function FollowItem({ t, channel, ts, onClose, follow = "followThread", plain }: { t: Words; channel: string; ts: string; onClose: () => void; follow?: Word; plain?: boolean }) {
  const [follows, setFollows] = useState<boolean | null>(null);
  useEffect(() => {
    let alive = true;
    void callMethod("subscriptions.thread.get", { channel, thread_ts: ts }).then((answer) => alive && answer.ok && setFollows(Boolean((answer.subscription as { subscribed?: boolean }).subscribed)));
    return () => {
      alive = false;
    };
  }, [channel, ts]);
  if (follows === null) return null;
  return (
    <button type="button" role="menuitem" onClick={() => (onClose(), void act(follows ? "subscriptions.thread.remove" : "subscriptions.thread.add", { channel, thread_ts: ts })
      .then((went) => went && (sayDone(t(follows ? "threadLeftDone" : "threadFollowedDone")), broadcast({ type: "thread_followed", channel, thread_ts: ts, on: !follows }))))}>
      {!plain && (follows ? <I.BellOff size={18} /> : <I.Bell size={18} />)}<span>{t(follows ? "leaveThread" : follow)}</span>
    </button>
  );
}

/** The thread opened by a key has the focus on its first message as it shows: looked for a few frames, the
 * thread's messages drawn as they are read. */
export function focusThread(root: string, tries = 60) {
  requestAnimationFrame(() => {
    const first = document.querySelector<HTMLElement>(`.m-thread-body [data-ts="${CSS.escape(root)}"], .m-thread-body [data-ts]`);
    if (first) first.focus({ preventScroll: true });
    else if (tries > 0) focusThread(root, tries - 1);
  });
}
