// The line over a list: which view of it is shown, a search (🔍, opened as it
// is pressed), and "보기 편집" — what the view keeps out, sorts by, hides and
// groups by, its layout and whether done items show; each used one stands as a
// chip beside it. Changed here for the reader alone until it is saved: for
// everyone in a view someone made, as a new one from the list's own. The views themselves are ViewsMenu.tsx; one's items put away at
// once ("보기에서 항목 보관") are asked about first.
import { fieldEscape } from "@leafen/shared-web/fieldKeyBoundary";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";

import { sayDone } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { Under } from "../Under";
import { asName, type Word } from "../words";
import { useList } from "./Cell";
import { canGroup, showsAll, type Column, type View } from "./model";
import { FilterChip, GroupChip, HiddenChip, SortChip, type Chip } from "./ViewChips";
import type { Defaults } from "./defaultView";
import { Layouts, ViewNew, ViewRename } from "./ViewNaming";
import { ViewsMenu } from "./ViewsMenu";

export function ViewTools(props: {
  views: View[];
  view: View;
  // The view as it is saved, where the reader changed it for themselves.
  saved?: View;
  columns: Column[];
  // The columns the view shows, and showing or hiding one.
  visible: Column[];
  onShown: (column: Column, shown: boolean) => void;
  tasks: boolean;
  // How many items a view shows, and putting those away.
  countOf: (view: View) => number;
  onArchive: (view: View) => void;
  title: string;
  find: string;
  onFind: (find: string) => void;
  onView: (id: string) => void;
  onChange: (view: View) => void;
  onSave: () => void;
  onReset: () => void;
  onEdit: (operation: string, view: Partial<View>) => Promise<View | null>;
  // The views it opens on: the reader's own ("" none) and the list's, marked
  // "내 기본 보기" and "기본값"; set from a view's ⋮.
  defaults: Defaults;
  onDefault: (view: View, others: boolean) => void;
  pinned: { pinned: string[]; pin: (view: string, on: boolean) => Promise<boolean> };
  onCopyLink: (view: View) => void;
  // A chip asked for from elsewhere (a field's "필터링"), opened each time it is asked.
  asking?: { chip: Chip; turn: number } | null;
}) {
  const list = useList();
  const { t } = list;
  const { view, columns } = props;
  const [open, setOpen] = useState<"" | "views" | "edit" | "save" | Chip>("");
  // The window a new view is named in, and what it is of: empty, or the view as the reader changed it.
  const [making, setMaking] = useState<"" | "new" | "as">("");
  const [renaming, setRenaming] = useState<View | null>(null);
  const [archiving, setArchiving] = useState<View | null>(null);
  const [deleting, setDeleting] = useState<View | null>(null);
  const [searching, setSearching] = useState(false);
  // The chips asked for from "보기 편집" before the view uses them.
  const [asked, setAsked] = useState<Chip[]>([]);
  const close = () => setOpen("");
  const called = (one: View) => (one.is_all_items_view ? t("allItems") : one.name);
  // The copy is made and shown.
  const duplicate = async ({ id: _own, is_default_view: _default, name, ...one }: View) => {
    const made = await props.onEdit("add", { ...one, name: asName(t("copyOf", { name })).slice(0, 60) });
    if (made) (void props.pinned.pin(made.id, true), props.onView(made.id));
  };
  // One's own new view is at hand: among the pinned, and what the list opens on for them.
  const make = async (next: Partial<View>) => {
    const made = await props.onEdit("add", next);
    if (!made) return;
    if (making === "as") props.onReset();
    setMaking("");
    void props.pinned.pin(made.id, true);
    props.onDefault(made, false);
    sayDone(t("listViewSaved"));
  };
  // A view someone made is saved for everyone. The list's own are not: all its
  // items are all of them, in their order — but one saved otherwise before is
  // put back so.
  const ownSave = Boolean(props.saved) && !view.built_in && (!view.is_all_items_view || (showsAll(view) && !showsAll(props.saved!)));
  const used: Record<Chip, boolean> = {
    filter: (view.filters ?? []).length > 0,
    sort: (view.sorts ?? []).length > 0,
    hidden: columns.some((column) => !props.visible.includes(column) && column.type !== "todo_completed"),
    group: Boolean(view.group_by),
  };
  const chips = (["group", "sort", "filter", "hidden"] as const).filter((chip) => used[chip] || asked.includes(chip));
  // A chip closed unused goes.
  const openChip = (chip: Chip, on: boolean) => {
    setOpen(on ? chip : "");
    if (!on) setAsked((now) => now.filter((one) => one !== chip));
  };
  const ask = (chip: Chip) => (setAsked((now) => (now.includes(chip) ? now : [...now, chip])), setOpen(chip));
  useEffect(() => void (props.asking && ask(props.asking.chip)), [props.asking?.turn]);
  const chipProps = (chip: Chip) => ({
    on: used[chip], view, columns, visible: props.visible, open: open === chip,
    onOpen: (on: boolean) => openChip(chip, on), onChange: props.onChange, onShown: props.onShown,
  });
  const editLine = (chip: Chip, word: Word, Icon: typeof I.Filter) => (
    <button type="button" role="menuitem" onClick={() => ask(chip)}><Icon size={16} /> <span>{t(word)}</span></button>
  );
  const layout = (type: View["type"]) => props.onChange({ ...view, type, ...(type === "board" && !view.group_by ? { group_by: columns.find(canGroup)?.id } : {}) });
  return (
    <div className="m-list-tools">
      <span className="m-menu-holder">
        <button type="button" className="m-view-pick" aria-expanded={open === "views"} onClick={() => setOpen(open === "views" ? "" : "views")}>
          <I.Folder size={16} /> <strong>{called(view)}</strong> <I.Caret size={12} />
        </button>
        {open === "views" && (
          <ViewsMenu views={props.views} view={view} count={props.countOf} defaults={props.defaults} pinned={props.pinned.pinned} onView={props.onView}
            onNew={list.writes ? () => setMaking("new") : undefined} onClose={close}
            acts={{
              rename: setRenaming, makeDefault: props.onDefault, pin: (one, on) => void props.pinned.pin(one.id, on), copyLink: props.onCopyLink,
              duplicate: (one) => void duplicate(one), archive: setArchiving, remove: setDeleting,
            }} />
        )}
        {renaming && <ViewRename view={renaming} onClose={() => setRenaming(null)} onSave={(name) => void props.onEdit("update", { ...renaming, name })} />}
        {making === "new" && <ViewNew onClose={() => setMaking("")} onSave={make} />}
      </span>
      <span className="m-list-tools-line" role="separator" />
      {searching || props.find ? (
        <label className="m-dms-find m-list-find">
          <I.Search size={14} />
          <input
            autoFocus
            value={props.find}
            placeholder={t("typeToSearch")}
            aria-label={t("search")}
            onChange={(event) => props.onFind(event.target.value)}
            onBlur={() => props.find || setSearching(false)}
            onKeyDown={(event) => fieldEscape(event) && !props.find && setSearching(false)}
          />
          <button type="button" className="m-icon-button" aria-label={t("clearValue")} onClick={() => (props.onFind(""), setSearching(false))}><I.Close size={12} /></button>
        </label>
      ) : (
        <button type="button" className="m-list-tool" aria-label={t("search")} title={t("search")} onClick={() => setSearching(true)}><I.Search size={16} /></button>
      )}
      <span className="m-menu-holder">
        <button type="button" className="m-list-tool" aria-label={t("editView")} title={t("editView")} aria-expanded={open === "edit"} onClick={() => setOpen(open === "edit" ? "" : "edit")}><I.Sliders size={16} /></button>
        {open === "edit" && (
          <Under label={t("editView")} onClose={close}>
            <div className="m-list-edit-view">
              <div className="m-dialog-head">
                <h2>{t("editView")}</h2>
                <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={16} /></button>
              </div>
              {editLine("filter", "filtering", I.Filter)}
              {editLine("sort", "sortWord", I.Sort)}
              {editLine("hidden", "hideField", I.EyeOff)}
              {editLine("group", "groupByWord", I.Board)}
              <div className="m-menu-line" role="separator" />
              <strong className="m-list-edit-label">{t("layoutWord")}</strong>
              <Layouts type={view.type} onType={layout} />
              {props.tasks && (
                <label className="m-switch m-list-edit-switch">
                  <span>{t("showCompleted")}</span>
                  <input type="checkbox" role="switch" checked={view.show_completed_items} onChange={(event) => props.onChange({ ...view, show_completed_items: event.target.checked })} />
                </label>
              )}
            </div>
          </Under>
        )}
      </span>
      {chips.includes("group") && <GroupChip {...chipProps("group")} />}
      {chips.includes("sort") && <SortChip {...chipProps("sort")} />}
      {chips.includes("filter") && <FilterChip {...chipProps("filter")} />}
      {chips.includes("hidden") && <HiddenChip {...chipProps("hidden")} />}
      <span className="m-viewer-gap" />
      {props.saved && (
        <span className="m-view-changed">
          <button type="button" className="m-plain m-small" onClick={props.onReset}>{t("resetView")}</button>
          {list.writes && (
            <span className="m-menu-holder">
              {ownSave ? (
                <button type="button" className="m-green m-small" aria-haspopup="menu" aria-expanded={open === "save"} onClick={() => setOpen(open === "save" ? "" : "save")}>{t("saveViewWord")} <I.Caret size={12} /></button>
              ) : (
                <button type="button" className="m-green m-small" onClick={() => setMaking("as")}>{t("saveViewAs")}</button>
              )}
              {open === "save" && (
                <Under label={t("saveViewWord")} toEnd onClose={close}>
                  <button type="button" role="menuitem" onClick={() => (close(), props.onSave())}><span>{t("saveView")}</span></button>
                  <button type="button" role="menuitem" onClick={() => (close(), setMaking("as"))}><span>{t("saveViewAs")}</span></button>
                </Under>
              )}
              {making === "as" && <ViewNew from={view} toEnd onClose={() => setMaking("")} onSave={make} />}
            </span>
          )}
        </span>
      )}
      {archiving && (
        <Confirm t={t} title={t("viewArchiveTitle", { count: props.countOf(archiving), list: props.title })} yes={t("viewArchiveYes")} danger stay onClose={() => setArchiving(null)}
          onYes={() => (setArchiving(null), props.onArchive(archiving))}>
          <p>{sentencePlaces({ view: <strong>{called(archiving)}</strong>, list: <strong>{props.title}</strong> }, (at) => t("viewArchiveHelp", at))}</p>
        </Confirm>
      )}
      {deleting && <Confirm
        t={t}
        title={t("deleteViewConfirm", { name: deleting.name })}
        help={t("deleteViewHelp")}
        yes={t("delete")}
        danger
        onClose={() => setDeleting(null)}
        onYes={() => (setDeleting(null), void props.onEdit("delete", { id: deleting.id }))}
      />}
    </div>
  );
}
