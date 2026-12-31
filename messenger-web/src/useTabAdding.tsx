// What a conversation's top takes on, wherever it is asked — the + at the end
// of its tabs (ConversationTabs.tsx) or its details' "탭 관리" (TabsManager.tsx):
// "파일" (any the reader may open, there already, or a new canvas or list), "링크", "워크플로" (its
// "워크플로 추가" window), "폴더" and a channel's "채널에 템플릿 추가"; and
// its canvases: a new one, one there already, one from a template.
// One there already that the conversation's people can't see yet is shared with
// them by standing there: asked first — with what they may do with it, a canvas
// or a list; any other file goes there on a message, which stands before its
// tab — and not put there where it isn't to be. A conversation that keeps as many
// tabs as it may says so before any of that: nothing is made, shared or said for
// a tab that can't stand.
import { useState } from "react";
import { holdTyping } from "@leafen/shared-web/typedOnTheWay";

import { act, acted, sayWhy } from "./act";
import { callMethod } from "./api";
import { mayShare, withOutsiders } from "./askShare";
import { canvasFromTemplate } from "./canvas/builtInTemplates";
import { useChannelPlaced } from "./channelNames";
import { FileBrowse } from "./FileBrowse";
import { GIVEN_KINDS } from "./fileKinds";
import { FolderNameWindow, LinkWindow } from "./FolderWindows";
import { unseenIn, type Put } from "./givenAtTop";
import { GivenPick } from "./GivenPick";
import { GivenTopAsk } from "./GivenTopAsk";
import { useFrontline, useGuest } from "./guest";
import * as I from "./icons";
import { useSignedInID } from "./kept";
import { emptyList } from "./list/templates";
import { broadcast } from "./liveBus";
import type { Filed } from "./readFiles";
import type { ShareLevel } from "./ShareWithAsk";
import { CanvasTemplates } from "./TemplateGallery";
import { TemplateLines } from "./TemplateLines";
import { Under } from "./Under";
import type { Folder } from "./useFolders";
import type { Tab } from "./useTabs";
import { messengerLanguage, type Words } from "./words";
import { ChannelWorkflowAdd } from "./workflow/ChannelWorkflowAdd";
import { EVERY, useRules } from "./workspaceRules";
import "./tabPanes.css";

export type TabAdded = "file" | "link" | "workflow" | "folder" | "template";

/** The lines of a menu that adds one: what each is for under it, where help is asked. */
// flows: whether the workflows there are the reader's to add to; bare: with no canvas there yet, some of the templates by
// name (bundle).
export function TabAddLines({ t, templates, bare, flows, help, onPick }: {
  t: Words; templates: boolean; bare?: boolean; flows: boolean; help?: boolean; onPick: (what: TabAdded, bundle?: string) => void;
}) {
  const guest = useGuest();
  // A frontline member makes no workflow here, nor adds a template (guest.ts).
  const frontline = useFrontline();
  const line = (what: TabAdded, Icon: typeof I.Files, word: string, about?: string) => (
    <button type="button" role="menuitem" onClick={() => onPick(what)}>
      <Icon size={16} />
      {help && about ? <span className="m-tab-add-about"><span>{word}</span><small>{about}</small></span> : <span>{word}</span>}
    </button>
  );
  return (
    <>
      {line("file", I.Files, t("tabFile"))}
      {line("link", I.LinkIcon, t("tabLink"))}
      {flows && !guest && !frontline && line("workflow", I.Workflow, t("tabWorkflow"), t("tabWorkflowHelp"))}
      {line("folder", I.Folder, t("tabFolder"), t("tabFolderHelp"))}
      {templates && !guest && !frontline && (
        <>
          <div className="m-menu-line" role="separator" />
          {bare ? <TemplateLines t={t} onPick={(bundle) => onPick("template", bundle)} />
            : <button type="button" role="menuitem" onClick={() => onPick("template")}><span>{t("ctAddToChannelMenu")}</span></button>}
        </>
      )}
    </>
  );
}

/** add opens what one asked for takes, canvas one of a canvas's three ways; windows are theirs, to be drawn. own is the
 * conversation's own canvas, "" for none; onMade is told the view of what now stands there. ruled: a channel, which where
 * names; else a direct message, by its people. */
export function useTabAdding(o: { t: Words; channel: string; ruled: boolean; where: string; names: Record<string, string>; own: string; folders: Folder[]; onMade: (view: string) => void }) {
  const { t, channel } = o;
  const me = useSignedInID();
  const rules = useRules(useChannelPlaced(channel) || EVERY);
  const frontline = useFrontline();
  const [picking, setPicking] = useState<"" | "canvas" | "template" | "file">("");
  const [asked, setAsked] = useState<"" | "link" | "folder" | "workflow">("");
  // "새 항목 생성": its two kinds.
  const [making, setMaking] = useState(false);
  const [sharing, setSharing] = useState<Put | null>(null);
  // The one picked in "탭 추가" its people don't have yet: its button goes on to asking.
  const [chosen, setChosen] = useState<{ id: string; unseen?: boolean } | null>(null);
  const putOf = (file: Filed): Put => ({ kind: GIVEN_KINDS[file.mimetype] ?? "file", id: file.id }) as Put;
  const unseen = (put: Put) => unseenIn(put, channel, o.ruled ? "" : me);
  const made = (id: unknown, kind: Tab["type"] = "canvas") => id && o.onMade(`${kind}:${String(id)}`);
  const room = async () => {
    const answer = await callMethod("conversations.tabs.list", { channel });
    // quiet: not known, the server says no as it is put there.
    const full = answer.ok && answer.is_full === true;
    if (full) sayWhy("too_many_tabs");
    return !full;
  };
  // The conversation's own canvas first; any after it stands on its own, at its
  // top.
  const create = async () => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    const drop = holdTyping(t("canvas"));
    const answer = o.own ? await acted("canvases.create", { channel_id: channel }) : await acted("conversations.canvases.create", { channel_id: channel });
    if (answer.ok) made(answer.canvas_id);
    else drop();
  };
  const pick = async (file: string, kind: Tab["type"]) => {
    const template = picking === "template";
    setPicking("");
    if (!(await room())) return;
    if (!template && (await unseen({ kind, id: file }))) return setSharing({ kind, id: file });
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    if (template) {
      const answer = await canvasFromTemplate(t, file, { channel });
      if (answer.ok) made(answer.canvas_id);
    } else if (await act("conversations.tabs.add", { channel, file_id: file })) made(file, kind);
  };
  const share = async ({ kind, id }: Put, level: ShareLevel) => {
    if (!(await room())) return;
    if (!(await mayShare(kind === "file" ? "file" : "canvas", { channels: [channel] }))) return;
    if (kind === "file" && !(await act("files.share", { file: id, channel }))) return;
    if (await act("conversations.tabs.add", { channel, file_id: id, ...(kind === "file" ? {} : { access_level: level }) })) made(id, kind);
  };
  // A list made here is the conversation's people's to write.
  const createList = async () => {
    if (!(await room())) return;
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    // Named with its channel, so a shared channel's host makes it.
    const answer = await acted("slackLists.create", { ...emptyList(t), channel_id: channel });
    if (answer.ok && (await act("conversations.tabs.add", { channel, file_id: String(answer.list_id) }))) made(answer.list_id, "list");
  };
  // What makes a new one, at the foot of "탭 추가" ("새 항목 생성": 캔버스, 리스트).
  const makeNew = frontline ? null : (
    <span className="m-menu-holder">
      <button type="button" className="m-outline" aria-expanded={making} onClick={() => setMaking(!making)}><I.Plus size={14} /> {t("tabMakeNew")}</button>
      {making && (
        <Under label={t("tabMakeNew")} role="menu" onClose={() => setMaking(false)}>
          <button type="button" role="menuitem" onClick={() => (setMaking(false), setPicking(""), void create())}><I.Canvas size={16} /><span>{t("canvas")}</span></button>
          {rules.listsMade && <button type="button" role="menuitem" onClick={() => (setMaking(false), setPicking(""), void createList())}><I.ListTable size={16} /><span>{t("listWord")}</span></button>}
        </Under>
      )}
    </span>
  );
  const add = (what: TabAdded, bundle?: string) => {
    if (what === "file") setPicking("file");
    else if (what === "template") broadcast({ type: "open_channel_templates", channel, bundle });
    else setAsked(what);
  };
  const windows = (
    <>
      {picking === "template" && <CanvasTemplates t={t} names={o.names} onClose={() => setPicking("")} onPick={(file) => void pick(file, "canvas")} />}
      {picking === "canvas" && <GivenPick t={t} names={o.names} kind="canvas" title={t("attachCanvas")} look="m-attach-pick" onClose={() => setPicking("")} onPick={(file, kind) => void pick(file, kind)} />}
      {/* Where another organization's people are, only what can stand there: canvases and lists. */}
      {picking === "file" && <FileBrowse t={t} language={messengerLanguage()} names={o.names} me={me} title={t("tabAddTitle")} yes={t(chosen?.unseen ? "wfContinue" : "tabAddTitle")} given={withOutsiders(channel)} foot={makeNew}
        onChoose={(file) => (setChosen(file), file && void unseen(putOf(file)).then((yes) => yes && setChosen((now) => (now?.id === file.id ? { id: file.id, unseen: true } : now))))}
        onClose={() => (setPicking(""), setMaking(false), setChosen(null))} onPick={(file) => (setChosen(null), void pick(file.id, putOf(file).kind))} />}
      {sharing && <GivenTopAsk t={t} put={sharing} where={o.where} onClose={() => setSharing(null)} onShare={(level) => void share(sharing, level)} />}
      {asked === "link" && <LinkWindow t={t} channel={channel} folders={o.folders} onClose={() => setAsked("")} onAdded={(folder) => o.onMade(`folder:${folder}`)} />}
      {asked === "folder" && <FolderNameWindow t={t} channel={channel} onClose={() => setAsked("")} />}
      {asked === "workflow" && <ChannelWorkflowAdd t={t} channel={channel} onClose={() => setAsked("")} />}
    </>
  );
  return { add, canvas: (way: "new" | "there" | "template") => (way === "new" ? void create() : setPicking(way === "there" ? "canvas" : "template")), windows };
}
