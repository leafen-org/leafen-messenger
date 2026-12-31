// A conversation's details' 탭 ("탭 관리"): its tabs in their order
// — the messages first, "캔버스 추가" while it has no canvas, then each tab,
// the built-in ones that don't show said hidden where they are. The row
// pointed at has its tools: one of its own to rename or take off, a built-in
// one to show or hide, both to move up or down, or by the grip before them. "새 탭"
// adds one, its windows over these. A name is asked in a window of its own, in
// these ones' place.
import { useState } from "react";

import { act } from "./act";
import { callMethod, list } from "./api";
import { acts, useChannelRules } from "./channelRules";
import { EmojiWords } from "./EmojiFace";
import { FolderTabRemove } from "./FolderTabRemove";
import { FolderNameWindow } from "./FolderWindows";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { useLinksCalled } from "./linkNamed";
import { LinkMark } from "./LinkMark";
import { TabNameWindow } from "./TabNameWindow";
import { addsBefore, tabRows, type TabRow } from "./tabOrder";
import { Under } from "./Under";
import { folderNamed } from "./useFolders";
import { TabAddLines, useTabAdding } from "./useTabAdding";
import { useTabRemove } from "./useTabRemove";
import { useTabs } from "./useTabs";
import type { Words } from "./words";
import { useChannelWorkflowCount } from "./workflow/ChannelWorkflows";
import { ReadFailed } from "./FailedLine";
import { useRead } from "./useRead";
import "./tabsManager.css";

export function TabsManager(o: {
  t: Words;
  channel: string;
  names: Record<string, string>;
  // Its name as it is said ("#…"), and whether it is a channel.
  where: string;
  ruled: boolean;
  // Closes the details.
  onClose: () => void;
}) {
  const { t, channel } = o;
  // Read alone by who may not change them.
  const rules = useChannelRules(channel);
  const { mayTab } = rules;
  const kept = useTabs(channel);
  const linksCalled = useLinksCalled(kept.links.map(({ label, link }) => ({ title: label, link })));
  const workflows = useChannelWorkflowCount(channel);
  const pinned = useRead<unknown>(`pins ${channel}`, async () => {
    const answer = await callMethod("pins.list", { channel });
    const items = list(answer, "items");
    return items ? { items, next: "" } : { why: answer.ok ? "network" : answer.error };
  });
  const [open, setOpen] = useState(false);
  const [asked, setAsked] = useState<{ what: "name" | "remove"; row: TabRow } | null>(null);
  const folders = kept.folders.map((one) => ({ id: one.folder, title: one.title, bookmarks: [] }));
  // What is made here is opened, these windows done with.
  const adding = useTabAdding({ t, channel, ruled: o.ruled, where: o.where, names: o.names, own: kept.own, folders, onMade: (view) => (o.onClose(), broadcast({ type: "open_tab", channel, view })) });
  const removing = useTabRemove({ t, channel, ruled: o.ruled, where: o.where });
  // Not known, it isn't said to be hidden for having none.
  const rows = tabRows(kept, { pins: !pinned.known || pinned.items.length > 0, workflows: workflows > 0, files: kept.hasFiles });
  const canvases = kept.tabs.some((one) => one.type === "canvas");
  // Where "캔버스 추가" stands among them while it has none.
  const adds = rows.filter((row) => !addsBefore(row, kept.ordered)).length;
  // The row held by its grip.
  const [dragging, setDragging] = useState("");
  const words = { pins: [I.Pin, t("tabPins")], workflows: [I.Workflow, t("wfWorkflows")], files: [I.Files, t("tabFilesLinks")] } as const;
  // Moved: every row's key in its new order (a built-in one not kept by its kind).
  const move = (at: number, by: number) => {
    const keys = rows.map((row) => row.key);
    const [one] = keys.splice(at, 1);
    keys.splice(at + by, 0, one!);
    void act("conversations.tabs.reorder", { channel, tab_ids: keys.join(",") });
  };
  // The one held takes the place of the row it is let go on.
  const drop = (at: number) => {
    const from = rows.findIndex((row) => row.key === dragging);
    setDragging("");
    if (from >= 0 && from !== at) move(from, at - from);
  };
  const tool = (word: string, Icon: typeof I.Eye, off: boolean, run: () => void) => (
    <button type="button" className="m-icon-button" aria-label={word} title={word} disabled={off} onClick={run}><Icon size={16} /></button>
  );
  const calledOf = (row: TabRow & { link: unknown }) => linksCalled[kept.links.findIndex((one) => one.id === row.key)] ?? "";
  // A link goes at once; a canvas or a list may be asked about first, and a folder is.
  const remove = (row: TabRow) => ("tab" in row ? void removing.remove(row.tab) : "link" in row ? void act("conversations.tabs.remove", { channel, tab_id: row.key }) : setAsked({ what: "remove", row }));
  const line = (row: TabRow, at: number) => {
    const builtIn = "builtIn" in row ? row : null;
    const Icon = builtIn ? words[builtIn.builtIn][0] : "folder" in row ? I.Folder : "tab" in row && row.tab.type === "list" ? I.ListTable : I.Canvas;
    const name = builtIn ? words[builtIn.builtIn][1] : "folder" in row ? folderNamed(t, row.folder.title) : "link" in row ? calledOf(row) : "tab" in row ? row.tab.label || row.tab.title || t("untitled") : "";
    const hidden = builtIn !== null && !builtIn.shown;
    return (
      <div key={row.key} className={`m-tabs-manager-row${hidden ? " m-tabs-manager-off" : ""}${dragging === row.key ? " m-nav-dragging" : ""}`} draggable={mayTab}
        onDragStart={(event) => (event.dataTransfer.setData("text/plain", name), setDragging(row.key))} onDragEnd={() => setDragging("")}
        onDragOver={(event) => dragging && event.preventDefault()} onDrop={(event) => dragging && (event.preventDefault(), drop(at))}>
        {mayTab && <span className="m-tabs-manager-grip" aria-hidden="true">⠿</span>}
        {"link" in row ? <LinkMark small link={row.link.link} icon={row.link.icon} size={16} /> : <Icon size={16} />}
        <span className="m-tabs-manager-name"><EmojiWords text={name} /></span>
        {hidden && <span className="m-tabs-manager-said">{t("tabHiddenNote")}</span>}
        {mayTab && <span className="m-tabs-manager-tools">
          {builtIn && tool(t(hidden ? "tabShow" : "tabHide"), hidden ? I.EyeClosed : I.Eye, false,
            () => void act("conversations.tabs.setHidden", { channel, type: builtIn.builtIn, hidden: String(!hidden) }))}
          {!builtIn && tool(t("renameTab"), I.Edit, false, () => setAsked({ what: "name", row }))}
          {!builtIn && tool(t("removeTab"), I.Trash, removing.going === row.key, () => remove(row))}
          {tool(t("tabsMoveUp"), I.ArrowUp, at === 0, () => move(at, -1))}
          {tool(t("tabsMoveDown"), I.ArrowDown, at === rows.length - 1, () => move(at, 1))}
        </span>}
      </div>
    );
  };
  const row = asked?.row;
  const done = () => setAsked(null);
  return (
    <div className="m-card m-tabs-manager">
      <strong>{t("tabsManage")}</strong>
      <p className="m-dim">{t(o.ruled ? "tabsManageHelp" : "tabsManageHelpTalk")}</p>
      <div className="m-tabs-manager-row"><I.Thread size={16} /><span className="m-tabs-manager-name">{t("tabMessages")}</span></div>
      {pinned.why && <ReadFailed t={t} why={pinned.why} words={t("pinsFailed")} onRetry={pinned.again} />}
      {rows.slice(0, adds).map(line)}
      {!canvases && <div className="m-tabs-manager-row"><I.Canvas size={16} /><span className="m-tabs-manager-name">{t("tabAddCanvas")}</span></div>}
      {rows.slice(adds).map((one, at) => line(one, adds + at))}
      {mayTab && (
        <span className="m-menu-holder m-tabs-manager-new">
          <button type="button" className="m-plain" aria-expanded={open} onClick={() => setOpen(!open)}><I.Plus size={16} />{t("tabsNew")}</button>
          {open && (
            <Under label={t("tabsNew")} className="m-tab-adds" onClose={() => setOpen(false)}>
              <TabAddLines t={t} templates={o.ruled} flows={acts(rules, "can_manage_workflows")} help onPick={(what) => (setOpen(false), what === "template" && o.onClose(), adding.add(what))} />
            </Under>
          )}
        </span>
      )}
      {adding.windows}
      {removing.window}
      {asked?.what === "name" && row && (
        <div className="m-tabs-manager-naming">
          {"tab" in row && <TabNameWindow t={t} channel={channel} tab={row.tab} onClose={o.onClose} />}
          {"link" in row && <TabNameWindow t={t} channel={channel} tab={{ ...row.link, title: row.link.label ? "" : calledOf(row) }} onClose={o.onClose} />}
          {"folder" in row && <FolderNameWindow t={t} channel={channel} folder={{ id: row.folder.folder, title: row.folder.title }} onClose={o.onClose} />}
        </div>
      )}
      {asked?.what === "remove" && row && "folder" in row && (
        <FolderTabRemove t={t} channel={channel} where={o.where} folder={row.folder.folder} onClose={done}
          onGone={() => broadcast({ type: "tab_gone", channel, view: `folder:${row.folder.folder}` })} />
      )}
    </div>
  );
}
