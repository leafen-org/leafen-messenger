// The workspace menu's 도구 및 설정. Of one workspace: the tools — its customize
// page for a member who may change something of it, Workflow Builder and the
// workspace's analytics where the reader sees them —, and for its administrators
// "관리자 도구" with the line saying they moved, which opens the rail's window
// (AdminTools.tsx). Of an organization of several workspaces, which has no such
// gear: the tools (the same, analytics ›), the settings (the organization's, a
// workspace's ›) and the administration (apps
// and automations ›, people and access ›, the audit logs), each row for the
// workspaces the reader may open it of (adminPlaces.ts). The server's
// administrator goes on to the server's management page from its end.
import { Fragment, type ReactNode } from "react";
import { serverAdminFromHere, useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

import type { AdminPart } from "./admin/AdminPage";
import { customizes, looksAfter, owns, pageOf, seesAnalytics } from "./adminPlaces";
import { railAdminDrawn } from "./AdminTools";
import "./adminTools.css";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Submenu, SubmenuRow } from "./Submenu";
import { useOrgAdmin } from "./orgAdmin";
import type { Place } from "./sidebar";
import type { Word, Words } from "./words";
import { usePlacesWhere } from "./workspaceRules";

type Row = [Word, () => void];
/** Opens a page of a workspace's — the one the pages choose, where none is named (useAdmin.tsx) —, at a tab of it. */
export const openAdmin = (part: AdminPart, place?: string, tab?: string) => () => broadcast({ type: "open_admin", part, ...(place && { place }), ...(tab && { tab }) });
const builder = () => broadcast({ type: "open_tools", open: "" });

/** A workspace's page asked for before the workspace is: those to pick from. */
export type AskedPage = { part: AdminPart; title: Word; tab?: string; places: Place[] };

/** Whether the reader has anything in it. */
export function useHasTools(o: { admin: boolean; guest?: boolean; analytics: boolean }) {
  const serverAdmin = useServerAdministrator();
  return !o.guest || o.analytics || o.admin || serverAdmin;
}

export function ToolsSubmenu(o: {
  t: Words;
  // Whether the reader looks after their own workspace.
  admin: boolean;
  guest?: boolean;
  // Whether there are analytics for them to see.
  analytics: boolean;
  // An organization of several workspaces, by its name: its form of the menu, of the reader's workspaces (places), the
  // sidebar keeping to one of them or to none (kept).
  org?: string;
  places: Place[];
  kept?: string;
  // Closes the workspace menu.
  close: () => void;
  // A page asked for that is of several workspaces: one of them picked first.
  ask: (asked: AskedPage) => void;
  deep: string;
  onDeep: (which: string) => void;
}) {
  const { t } = o;
  const serverAdmin = useServerAdministrator();
  const approves = usePlacesWhere((rules) => rules.approvesApps);
  const item = ([word, run]: Row) => <button key={word} type="button" role="menuitem" onClick={() => (o.close(), run())}><span>{t(word)}</span></button>;
  const sub = (id: string, word: Word, rows: Row[]) => (
    <SubmenuRow key={id} open={o.deep === id} onOpen={() => o.onDeep(id)} onClose={() => o.onDeep("")} row={<><span>{t(word)}</span><I.CaretRight size={14} /></>}>
      <Submenu>{rows.map(item)}</Submenu>
    </SubmenuRow>
  );
  // A part: its name, then its rows, in the menu itself.
  const group = (label: Word, rows: ReactNode[]) => (
    <Fragment key={label}>
      <div className="m-menu-group" role="presentation">{t(label)}</div>
      {rows}
    </Fragment>
  );
  const line = (key: string) => <div key={key} className="m-menu-line" role="separator" />;
  const orgAdmin = useOrgAdmin(o.admin && Boolean(o.org));
  // A row of an organization's menu that opens a page of a workspace: of the one there is to open it of, else of the one
  // picked. No row where there is none.
  const row = (word: Word, places: Place[], part: AdminPart, tab?: string): Row[] =>
    places.length === 0 ? [] : [[word, places.length === 1 ? openAdmin(part, places[0]!.id, tab) : () => o.ask({ part, title: word, tab, places })]];
  const administered = pageOf(o.places, looksAfter, o.kept);
  // The settings are of a workspace picked, whichever the sidebar keeps to; one the reader is a member of has the customize
  // page alone, beside the tools where they look after none.
  const settled = o.places.filter(looksAfter), customized = o.places.filter(customizes);
  const customize = settled.length === 0 && row("customizeWorkspace", customized, "customize").map(item);
  // The whole organization's, for its own administrators.
  const analytics: Row[] = [...row("permAnalytics", pageOf(o.places, seesAnalytics, o.kept), "analytics"), ...(orgAdmin ? [["anOrgGroup", openAdmin("orgOverview")] as Row] : [])];
  // One who looks after the apps of a workspace and is no administrator of it: what is asked of them there.
  const requests = o.org ? row("viewAppRequests", pageOf(o.places, (one) => !one.admin && approves.includes(one.id), o.kept), "apps", "requests").map(item)
    : !o.admin && approves.length > 0 && item(["viewAppRequests", () => broadcast({ type: "open_admin", part: "apps", tab: "requests", own: true })]);
  const parts = o.org ? [
    (analytics.length > 0 || !o.guest) && group("menuTools", [customize, analytics.length > 0 && sub("analytics", "analyticsMenu", analytics), !o.guest && item(["wfBuilder", builder]), requests]),
    settled.length > 0 && group("adminSettings", [
      // "조직 – <name>": its workspaces, made there by who looks after their own.
      o.admin && <button key="org" type="button" role="menuitem" onClick={() => (o.close(), openAdmin("workspaces")())}><span>{t("orgSettingsRow", { org: o.org })}</span></button>,
      sub("workspace", "workspaceRow", [...row("adminRules", settled, "rules"), ...row("customizationRow", customized, "customize")]),
    ]),
    administered.length > 0 && group("adminTitle", [
      sub("apps", "appsAutomationsOrg", [...row("viewAppRequests", administered, "apps", "requests"), ...row("installedAppsOrg", administered, "apps", "installed"), ["manageWorkflows", builder]]),
      sub("people", "peopleAccess", [...row("manageChannels", administered, "channels"), ...row("adminMembersTitle", administered, "members"),
        ...row("manageRoles", administered, "accountTypes"), ...row("externalInvites", administered, "connectInvites")]),
      row("auditLogsRow", pageOf(o.places, owns, o.kept), "logs").map(item),
    ]),
  ] : [
    (o.analytics || !o.guest) && group("menuTools", [customize, !o.guest && item(["wfBuilder", builder]), o.analytics && item(["permAnalytics", openAdmin("analytics")]), requests]),
    o.admin && group("adminTitle", [
      item(["adminToolsRow", () => (railAdminDrawn() ? broadcast({ type: "open_admin_tools" }) : openAdmin("rules")())]),
      <div key="moved" className="m-menu-about" role="note">{t("adminToolsMoved")}</div>,
    ]),
  ];
  const shown = parts.filter(Boolean);
  return (
    <Submenu className="m-tools-sub">
      {shown.flatMap((part, at) => (at ? [line(`line-${at}`), part] : [part]))}
      {serverAdmin && shown.length > 0 && line("server")}
      {serverAdmin && item(["serverAdmin", () => window.location.assign(serverAdminFromHere())])}
    </Submenu>
  );
}
