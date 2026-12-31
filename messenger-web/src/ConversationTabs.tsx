// The tabs under a conversation's header: its messages, its canvases — the
// first made in "캔버스 추가", its place then the canvas's tab — and lists, its
// folders of files and links, its pins, its files and links, and + for another
// (useTabAdding.tsx) and "탭 편집" (the details' tabs). A right-click on its
// messages, a canvas or a list opens that tab in the split view (splitView.ts),
// but from the split view itself.
import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { act, sayDone } from "./act";
import { useAgentViews, useReplacedView, viewMark, viewPlace, viewWords } from "./AgentViews";
import { useChannelLocked } from "./channelMark";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { FolderNameWindow, LinkWindow } from "./FolderWindows";
import { FolderFilePick } from "./FolderFilePick";
import { FolderTabRemove } from "./FolderTabRemove";
import type { FrameProps } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import { Submenu, SubmenuRow } from "./Submenu";
import { copyText } from "@leafen/shared-web/copyText";
import { useLinksCalled } from "./linkNamed";
import { LinkMark } from "./LinkMark";
import { MenuParts } from "./MenuParts";
import { openFileWindow } from "./mrkdwn";
import { addsBefore, tabRows } from "./tabOrder";
import { TabNameWindow } from "./TabNameWindow";
import { AtPointer, Menu, Under } from "./Under";
import { folderNamed, type Folder } from "./useFolders";
import { openInSplit, type SplitView } from "./splitView";
import { useTypedTitle } from "./canvas/typedTitle";
import { TabAddLines, useTabAdding } from "./useTabAdding";
import { useTabFolder } from "./useTabFolder";
import { useTabRemove } from "./useTabRemove";
import { useTabs, type Tab } from "./useTabs";
import type { Words } from "./words";
import { useChannelWorkflowCount } from "./workflow/ChannelWorkflows";
import { acts, useChannelRules } from "./channelRules";
import { useFrontline } from "./guest";

export function ConversationTabs(props: {
  t: Words;
  // The reader, by their ID.
  me?: string;
  channel: string;
  names: Record<string, string>;
  archived: boolean;
  // Its name, as a folder's window says whose links go.
  where: string;
  // Whether the reader is in it: from outside it is only read; and whether
  // it is a channel, whose rule says who changes its tabs.
  member: boolean;
  ruled: boolean;
  view: FrameProps["view"];
  pins: number;
  onView?: FrameProps["onView"];
  // An agent's code channel, whose agents' tabs follow its messages.
  coded?: boolean;
  // Its details opened at their tabs ("탭 편집").
  onEditTabs?: () => void;
  // Whether a tab opens in the split view (not in the split view itself).
  splits?: boolean;
  // The row left out, what opens from elsewhere of it still here; and whether something waits in its messages behind
  // the tab that shows.
  hidden?: boolean;
  waits?: boolean;
}) {
  const { t, channel, archived, view, onView } = props;
  const kept = useTabs(channel, props.me);
  const agentViews = useAgentViews(props.coded ? channel : undefined);
  useReplacedView(agentViews, view, onView);
  // One opened from the line that said it was added; one since taken away says so where it would be.
  useLive((event) => {
    if (event.type !== "open_agent_view" || event.channel !== channel) return;
    const added = agentViews.find((one) => one.view_id === event.view);
    props.onView?.(added ? viewPlace(added) : `agent:${String(event.view)}`);
  });
  const { tabs, own, hasFiles } = kept;
  const linksCalled = useLinksCalled(kept.links.map(({ label, link }) => ({ title: label, link })));
  // A canvas's tab follows its title as it is typed.
  const typedTitle = useTypedTitle();
  // What is open under a tab's menu: a canvas's options, or the folders it may go in.
  const [under, setUnder] = useState<"" | "options" | "folders">("");
  // What is open under it: adding a canvas (from which button), a tab's own
  // menu, or picking one that is there already or a template.
  const [menu, setMenu] = useState("");
  // Where a tab's own menu (a right-click on it) opens.
  const [pointed, setPointed] = useState({ x: 0, y: 0 });
  // A folder's windows: a file or a link into it, its name, or its going.
  const [filing, setFiling] = useState<{ what: "file" | "link" | "rename" | "remove"; folder: Folder } | null>(null);
  // A frontline member makes no canvas here (guest.ts).
  const frontline = useFrontline();
  const [renaming, setRenaming] = useState<(Pick<Tab, "id" | "label" | "title"> & { link?: string }) | null>(null);
  const inside = props.member && !archived;
  const rules = useChannelRules(channel);
  // Its rules say who; one kept from posting there begins none.
  const changes = rules.mayTab && inside;
  const folders: Folder[] = kept.folders.map((one) => ({ id: one.folder, title: one.title, bookmarks: [] }));
  const locked = useChannelLocked(channel);
  const where = props.ruled && !props.coded && !locked ? `#${props.where}` : props.where;
  const adding = useTabAdding({ t, channel, ruled: props.ruled, where, names: props.names, own, folders, onMade: (made) => onView?.(made as FrameProps["view"]) });
  const removing = useTabRemove({ t, channel, ruled: props.ruled, where });
  const filed = useTabFolder({ t, channel, ruled: props.ruled, where });
  useLive((event) => {
    if (event.channel !== channel) return;
    // The channel's ⋮ › "워크플로 추가": the same window as its tabs' +.
    if (event.type === "open_workflow_add") adding.add("workflow");
    // One made from its details' tabs opens, and one taken off while it was open leaves the messages.
    else if (event.type === "open_tab") onView?.(event.view as FrameProps["view"]);
    else if (event.type === "tab_gone" && event.view === view) onView?.("messages");
  });
  // The page read again opens the tab it was left at: one gone since leaves the messages.
  useEffect(() => {
    if (!kept.known || !view || !/^(canvas|list|file|folder):/.test(view)) return;
    if (!tabs.some((one) => view === `${one.type}:${one.file}`) && !folders.some((one) => view === `folder:${one.id}`)) onView?.("messages");
  }, [kept.known]);
  const workflows = useChannelWorkflowCount(channel);

  // "캔버스 추가": three canvas rows (none drafts one by AI: the messenger has none of its own).
  const canvases = (
    <Menu className="m-tabs-menu" onClose={() => setMenu("")}>{() => <>
      {!frontline && <button type="button" role="menuitem" onClick={() => (setMenu(""), adding.canvas("new"))}><I.Plus size={16} /><span>{t("newBlankCanvas")}</span></button>}
      <button type="button" role="menuitem" onClick={() => (setMenu(""), adding.canvas("there"))}><I.Canvas size={16} /><span>{t("addExistingCanvas")}</span></button>
      {!frontline && <button type="button" role="menuitem" onClick={() => (setMenu(""), adding.canvas("template"))}><I.Copy size={16} /><span>{t("startFromTemplate")}</span></button>}
    </>}</Menu>
  );
  const canvased = tabs.some((one) => one.type === "canvas");
  // The row's +: what it adds, then "탭 편집".
  const plus = (
    <Under label={t("tabAdd")} onClose={() => setMenu("")}>
      <TabAddLines t={t} templates={props.ruled} bare={!canvased} flows={acts(rules, "can_manage_workflows")} onPick={(what, bundle) => (setMenu(""), adding.add(what, bundle))} />
      {props.onEditTabs && (
        <>
          <div className="m-menu-line" role="separator" />
          <button type="button" role="menuitem" onClick={() => (setMenu(""), props.onEditTabs!())}><span>{t("tabsEdit")}</span></button>
        </>
      )}
    </Under>
  );
  // Every tab, in its order: shown as far as the row has room, the rest
  // under "더 보기" at its end. (One that opens a menu or a page elsewhere, not
  // a view — "캔버스 추가", a link — runs it from "더 보기".)
  const entries: { key: string; of: FrameProps["view"]; Icon: typeof I.Thread; mark?: ReactNode; words: string; node: ReactNode; run?: () => void }[] = [];
  const atPointer = (key: string) => (event: MouseEvent) => {
    if (!inside) return;
    event.preventDefault();
    setPointed({ x: event.clientX, y: event.clientY });
    setMenu(key);
  };
  // A tab's own line opening it in the split view.
  const splitLine = (what: SplitView) => props.splits && (
    <button type="button" role="menuitem" onClick={() => (setMenu(""), openInSplit(what))}><I.SidePane size={16} /><span>{t("openTabInSplit")}</span></button>
  );
  const tab = (of: FrameProps["view"], Icon: typeof I.Thread, words: string, hides?: string) =>
    entries.push({
      key: String(of),
      of,
      Icon,
      words,
      node: (
        <span key={String(of)} className="m-menu-holder">
          <button type="button" role="tab" aria-selected={view === of} className="m-tab" onClick={() => onView?.(of)}
            onContextMenu={(hides && changes) || (of === "messages" && props.splits) ? atPointer(String(of)) : undefined}>
            {of === "messages" && props.waits ? <span className="m-tab-waits"><Icon size={14} /></span> : <Icon size={14} />}
            <span className="m-tab-words">{words}</span>
          </button>
          {of === "messages" && menu === "messages" && (
            <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>{splitLine({ kind: "conversation", id: channel })}</AtPointer>
          )}
          {hides && menu === String(of) && (
            <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>
              <button type="button" role="menuitem" className="m-danger-item" onClick={() => (setMenu(""), void act("conversations.tabs.setHidden", { channel, type: hides, hidden: "true" }).then((went) => went && view === of && onView?.("messages")))}>
                <span>{t("tabHide")}</span>
              </button>
            </AtPointer>
          )}
        </span>
      ),
    });
  tab("messages", I.Thread, t("tabMessages"));
  // The code first, then the rest as they were set.
  for (const one of [...agentViews].sort((a, b) => Number(b.view_id === "code") - Number(a.view_id === "code"))) {
    tab(viewPlace(one), viewMark(one.type), viewWords(t, one));
  }
  // "캔버스 추가", with no canvas yet.
  const addCanvas = () =>
    entries.push({
      key: "add-canvas",
      of: "messages",
      Icon: I.Canvas,
      words: t("tabAddCanvas"),
      run: () => setMenu("canvas"),
      node: (
        <span key="add-canvas" className="m-menu-holder">
          <button type="button" className="m-tab" aria-expanded={menu === "canvas"} onClick={() => setMenu(menu === "canvas" ? "" : "canvas")}>
            <I.Canvas size={14} />
            {t("tabAddCanvas")}
          </button>
          {menu === "canvas" && canvases}
        </span>
      ),
    });
  // A code channel's tabs are its agent's: none is offered in their place, and with none set there is no row of them.
  let adds = changes && !props.coded && !canvased;
  const builtIns = { pins: [I.Pin, t("tabPins")], workflows: [I.Workflow, t("wfWorkflows")], files: [I.Files, t("tabFilesLinks")] } as const;
  const rows = tabRows(kept, { pins: props.pins > 0 && !archived, workflows: workflows > 0, files: hasFiles });
  // It stands before the first row that isn't before it, else after them all.
  for (const row of [...rows, undefined]) {
    if (adds && addsBefore(row, kept.ordered)) {
      addCanvas();
      adds = false;
    }
    if (!row) break;
    if ("builtIn" in row) {
      if (row.shown) tab(row.builtIn, builtIns[row.builtIn][0], builtIns[row.builtIn][1], row.builtIn);
      continue;
    }
    if ("folder" in row) {
      const folder = folders.find((one) => one.id === row.folder.folder)!;
      const of: FrameProps["view"] = `folder:${folder.id}`;
      const words = folderNamed(t, folder.title);
      const ask = (what: "file" | "link" | "rename" | "remove") => (setMenu(""), setFiling({ what, folder }));
      entries.push({
        key: row.key, of, Icon: I.Folder, words,
        node: (
          <span className="m-menu-holder">
            <button type="button" role="tab" aria-selected={view === of} className="m-tab" title={words} onClick={() => onView?.(of)} onContextMenu={changes ? atPointer(row.key) : undefined}>
              <I.Folder size={14} />
              <span className="m-tab-words">{words}</span>
            </button>
            {menu === row.key && (
              <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={() => setMenu("")}>
                <button type="button" role="menuitem" onClick={() => ask("file")}><span>{t("folderFileTo")}</span></button>
                <button type="button" role="menuitem" onClick={() => ask("link")}><span>{t("folderLinkAdd")}</span></button>
                <button type="button" role="menuitem" onClick={() => ask("rename")}><span>{t("folderRename")}</span></button>
                <div className="m-menu-line" role="separator" />
                <button type="button" role="menuitem" className="m-danger-item" onClick={() => ask("remove")}><span>{t("folderRemove")}</span></button>
              </AtPointer>
            )}
          </span>
        ),
      });
      continue;
    }
    if ("link" in row) {
      const { id, link, label, icon } = row.link;
      const words = linksCalled[kept.links.indexOf(row.link)]!;
      const shut = () => (setMenu(""), setUnder(""));
      entries.push({
        key: id, of: "messages", Icon: I.LinkIcon, mark: <LinkMark small link={link} icon={icon} size={16} />, words, run: () => openFileWindow(link),
        node: (
          <span className="m-menu-holder">
            <a className="m-tab" href={link} target="_blank" rel="noreferrer noopener" title={words === link ? link : `${words}\n${link}`} onContextMenu={atPointer(id)}>
              <LinkMark small link={link} icon={icon} size={14} />
              <span className="m-tab-words"><EmojiWords text={words} /></span>
            </a>
            {menu === id && (
              <AtPointer at={pointed} label={words} className="m-tab-menu" onClose={shut}>
                <MenuParts t={t} menu="tab" rows={{
                  "copy-link": <button type="button" role="menuitem" onClick={() => (shut(), void copyText(link).then(() => sayDone(t("linkCopied"))))}><span>{t("copyLink")}</span></button>,
                  "add-to-folder": changes && (
                    <SubmenuRow open={under === "folders"} onOpen={() => setUnder("folders")} onClose={() => setUnder("")} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
                      <Submenu>{filed.lines(row.link, shut)}</Submenu>
                    </SubmenuRow>
                  ),
                  rename: changes && <button type="button" role="menuitem" onClick={() => (shut(), setRenaming({ id, label, title: label ? "" : words, link }))}><span>{t("renameTab")}</span></button>,
                  remove: changes && <button type="button" role="menuitem" className="m-danger-item" onClick={() => (shut(), void act("conversations.tabs.remove", { channel, tab_id: id }))}><span>{t("removeTab")}</span></button>,
                }} />
              </AtPointer>
            )}
          </span>
        ),
      });
      continue;
    }
    const one = row.tab;
    const named = one.label || (one.type === "canvas" ? typedTitle(one.file, one.title) : one.title) || t("untitled");
    // A file's own tab is marked as its kind is, a PDF's page or a file.
    const Icon = one.type === "list" ? I.ListTable : one.type === "file" ? (/\.pdf$/iu.test(one.title) ? I.Pdf : I.File) : I.Canvas;
    entries.push({
      key: one.id,
      of: `${one.type}:${one.file}` as FrameProps["view"],
      Icon,
      words: named,
      node: (
        <span key={one.id} className="m-menu-holder">
          <button
            type="button"
            role="tab"
            aria-selected={view === `${one.type}:${one.file}`}
            className="m-tab"
            title={named}
            onClick={() => onView?.(`${one.type}:${one.file}`)}
            // A file's has nothing for who may not change them.
            onContextMenu={changes || one.type !== "file" ? atPointer(one.id) : undefined}
          >
            <Icon size={14} />
            <span className="m-tab-words"><EmojiWords text={named} /></span>
          </button>
          {menu === one.id && (
              <AtPointer at={pointed} label={one.label || one.title || t("untitled")} className="m-tab-menu" onClose={() => (setMenu(""), setUnder(""))}>
                <MenuParts t={t} menu="tab" rows={{
                  "copy-link": one.type !== "file" && (
                    <button type="button" role="menuitem" onClick={() => (setMenu(""), broadcast({ type: one.type === "list" ? "copy_list_link" : "copy_canvas_link", file: one.file }))}>
                      <span>{t(one.type === "list" ? "copyListLink" : "copyCanvasLink")}</span>
                    </button>
                  ),
                  split: one.type !== "file" && splitLine({ kind: "given", view: `${one.type}:${one.file}` }),
                  settings: changes && one.type === "canvas" && (
                    <SubmenuRow open={under === "options"} onOpen={() => setUnder("options")} onClose={() => setUnder("")} row={<><span>{t("canvasOptions")}</span><I.CaretRight size={14} /></>}>
                        <Submenu>
                          <button type="button" role="menuitemcheckbox" aria-checked={!one.postsUpdates}
                            onClick={() => (setMenu(""), setUnder(""), void act("conversations.tabs.setPostUpdates", { channel, tab_id: one.id, post_updates: String(!one.postsUpdates) }))}>
                            <span className="m-menu-check">{!one.postsUpdates && <I.Check size={14} />}</span><span>{t("noCanvasUpdates")}</span>
                          </button>
                        </Submenu>
                    </SubmenuRow>
                  ),
                  "add-to-folder": changes && (
                    <SubmenuRow open={under === "folders"} onOpen={() => setUnder("folders")} onClose={() => setUnder("")} row={<><span>{t("addToFolder")}</span><I.CaretRight size={14} /></>}>
                      <Submenu>{filed.lines(one, () => (setMenu(""), setUnder("")))}</Submenu>
                    </SubmenuRow>
                  ),
                  rename: changes && <button type="button" role="menuitem" onClick={() => (setMenu(""), setRenaming(one))}><span>{t("renameTab")}</span></button>,
                  remove: changes && <button type="button" role="menuitem" className="m-danger-item" onClick={() => (setMenu(""), void removing.remove(one))}><span>{t("removeTab")}</span></button>,
                }} />
              </AtPointer>
          )}
        </span>
      ),
    });
  }
  // How many fit: every one is drawn once to be measured, before it is
  // seen, whenever the tabs or the row's width change.
  const row = useRef<HTMLDivElement>(null);
  const [fit, setFit] = useState(Infinity);
  const [width, setWidth] = useState(0);
  const order = entries.map((one) => `${one.key}:${one.words}`).join("|");
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar) return;
    const seen = new ResizeObserver(() => setWidth(bar.clientWidth));
    seen.observe(bar);
    return () => seen.disconnect();
  }, []);
  // Measured again whenever what it shows or its width changed: drawn whole
  // first, then cut where the room ends.
  const measured = useRef("");
  const key = `${order}|${width}|${changes}|${tabs.length}`;
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar || measured.current === key) return;
    if (fit !== Infinity) return void setFit(Infinity);
    measured.current = key;
    const drawn = [...bar.querySelectorAll<HTMLElement>("[data-tab-at]")];
    const { start } = sidesOf(bar.getBoundingClientRect());
    const end = (one: HTMLElement) => sidesOf(one.getBoundingClientRect()).end - start;
    const room = bar.clientWidth - (bar.querySelector<HTMLElement>("[data-tab-tail]")?.offsetWidth ?? 0) - 32;
    if (drawn.every((one) => end(one) <= room)) return;
    // Room is left for "더 보기" itself.
    setFit(Math.max(1, drawn.findIndex((one) => end(one) > room - 84)));
  });
  const shown = entries.slice(0, fit), past = entries.slice(fit);
  const bare = props.hidden || (props.coded && entries.length === 1 && view === "messages");
  const pastOpen = past.some((one) => !one.run && one.of === view);
  return (
    <div className="m-tabs" role="tablist" ref={row} data-view-head="" hidden={bare}>
      {shown.map((one, at) => <span key={one.key} className="m-tab-at" data-tab-at={at}>{one.node}</span>)}
      {past.length > 0 && (
        <span className="m-menu-holder">
          <button type="button" role="tab" aria-selected={pastOpen} className="m-tab" aria-expanded={menu === "past"} onClick={() => setMenu(menu === "past" ? "" : "past")}>
            <span className="m-tab-words">{t("more")}</span>
            <I.Caret size={12} />
          </button>
          {menu === "past" && (
            <Under label={t("more")} className="m-tabs-past" role="menu" onClose={() => setMenu("")}>
              {past.map((one) => (
                <button key={one.key} type="button" role="menuitemradio" aria-checked={!one.run && one.of === view} title={one.words}
                  onClick={() => (setMenu(""), one.run ? one.run() : onView?.(one.of))}>
                  {one.mark ?? <one.Icon size={16} />}
                  <span className="m-menu-name"><EmojiWords text={one.words} /></span>
                  {!one.run && one.of === view && <I.Check size={16} />}
                </button>
              ))}
              {props.onEditTabs && (
                <>
                  <div className="m-menu-line" role="separator" />
                  <button type="button" role="menuitem" onClick={() => (setMenu(""), props.onEditTabs!())}><I.Edit size={16} /><span>{t("tabsEdit")}</span></button>
                </>
              )}
            </Under>
          )}
        </span>
      )}
      <span className="m-tab-tail" data-tab-tail>
      {menu === "canvas" && past.some((one) => one.key === "add-canvas") && <span className="m-menu-holder">{canvases}</span>}
      {changes && (
        <span className="m-menu-holder">
          <button type="button" className="m-tab" aria-label={t("tabAdd")} aria-expanded={menu === "add"} onClick={() => setMenu(menu === "add" ? "" : "add")}>
            <I.Plus size={14} />
          </button>
          {menu === "add" && plus}
        </span>
      )}
      </span>
      {adding.windows}
      {removing.window}
      {filed.windows}
      {filing?.what === "file" && <FolderFilePick t={t} names={props.names} channel={channel} ruled={props.ruled} where={where} folder={filing.folder.id} onClose={() => setFiling(null)} />}
      {filing?.what === "link" && <LinkWindow t={t} channel={channel} folder={filing.folder} onClose={() => setFiling(null)} onAdded={(folder) => onView?.(`folder:${folder}`)} />}
      {filing?.what === "rename" && <FolderNameWindow t={t} channel={channel} folder={filing.folder} onClose={() => setFiling(null)} />}
      {filing?.what === "remove" && (
        <FolderTabRemove t={t} channel={channel} where={where} folder={filing.folder.id} onClose={() => setFiling(null)} onGone={() => view === `folder:${filing.folder.id}` && onView?.("messages")} />
      )}
      {renaming && <TabNameWindow t={t} channel={channel} tab={renaming} onClose={() => setRenaming(null)} />}
    </div>
  );
}
