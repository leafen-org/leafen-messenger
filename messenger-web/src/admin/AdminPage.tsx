// Looking after the workspace, the admin pages: its parts at the left, the one
// open beside them.
import { lazy, Suspense, useEffect, type ReactNode } from "react";

import { broadcast } from "../liveBus";
import { customizes } from "../adminPlaces";
import type { Choice } from "../PeoplePicker";
import * as I from "../icons";
import { ScreenBoundary } from "../ScreenBoundary";
import type { Place } from "../sidebar";
import type { Words } from "../words";
import { pagesOf } from "./adminCalls";
import { useGuest } from "../guest";
import { useOrgOwnersOwn, useOrgStanding } from "../orgAdmin";
import { useApprovesApps } from "../standing";
import { GROUPS, ORG_ANALYTICS, ORG_PARTS, ORG_ROLES, partWord, type AdminPart } from "./parts";

const Workspaces = lazy(() => import("./Workspaces"));
const Members = lazy(() => import("./Members"));
const OrgPeople = lazy(() => import("./OrgPeople"));
const Groups = lazy(() => import("./Groups"));
const Invitations = lazy(() => import("./Invitations"));
const Rules = lazy(() => import("./Rules"));
const Channels = lazy(() => import("./Channels"));
const ThisWorkspace = lazy(() => import("./ThisWorkspace"));
const Customize = lazy(() => import("./Customize"));
const Apps = lazy(() => import("./Apps"));
const Dlp = lazy(() => import("./Dlp"));
const Barriers = lazy(() => import("./Barriers"));
const Holds = lazy(() => import("./Holds"));
const SlackPage = lazy(() => import("./SlackPage"));
const ImportPage = lazy(() => import("./ImportPage"));
const ExportPage = lazy(() => import("./ExportPage"));
const Logs = lazy(() => import("./Logs"));
const ProfileFields = lazy(() => import("./ProfileFields"));
const About = lazy(() => import("./About"));
const AnalyticsOverview = lazy(() => import("./Analytics"));
const Security = lazy(() => import("./Security"));
const Advisor = lazy(() => import("./Advisor"));
const AccessLogs = lazy(() => import("./AccessLogs"));
const DeleteWorkspace = lazy(() => import("./DeleteWorkspace"));
const TransferOwnership = lazy(() => import("./TransferOwnership"));
const Connections = lazy(() => import("./Connections"));
const ConnectRequests = lazy(() => import("./ConnectRequests"));
const AccountTypes = lazy(() => import("./AccountTypes"));
const AnalyticsMembers = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.AnalyticsMembers })));
const AnalyticsChannels = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.AnalyticsChannels })));
const OrgWorkspacesAnalytics = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.OrgWorkspacesAnalytics })));
const OrgMembersAnalytics = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.OrgMembersAnalytics })));
const OrgChannelsAnalytics = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.OrgChannelsAnalytics })));
const OrgWorkflowsAnalytics = lazy(() => import("./AnalyticsTables").then((module) => ({ default: module.OrgWorkflowsAnalytics })));
const OrgHuddles = lazy(() => import("./OrgHuddles"));
const OrgAgents = lazy(() => import("./OrgAgents"));

export type { AdminPart };

export type AdminShared = {
  t: Words;
  language: string;
  workspace: string;
  // The workspace these pages are of, by its ID: what they list is asked of it.
  place: string;
  me: string;
  names: Record<string, string>;
  people: Choice[];
  channels: Choice[];
  say: (text: string) => void;
  // Whether the reader owns the workspace: what its owners alone do shows to them.
  owner: boolean;
  // The tab the part opens on, where one was asked for.
  tab?: string;
  // Opens another part, of another workspace of the reader's where one is named.
  onPart: (part: AdminPart, place?: string) => void;
  // The workspaces the reader is in, whose pages they can open.
  theirs: Place[];
  // Opens a channel, leaving these pages.
  onChannel: (id: string) => void;
};

// What one who doesn't look after the workspace sees of these pages: what it
// is and who looks after it, and its analytics, but each member's. Any other part, opened by its address, says
// it is the administrators' under its own title, as the tab names it. The customize page is theirs too while something of
// it is theirs to change (customizes).
const MEMBERS_SEE: AdminPart[] = ["thisWorkspace", "analytics", "analyticsChannels"];

// What its owners alone look after: bringing another workspace's messages in,
// and the record of what was done; and the organization's owners, what is kept
// of every conversation of it and who reads it. An administrator who isn't an
// owner finds the rest; one of these, opened by its address, says whose it is.
const OWNERS_SEE: AdminPart[] = ["import", "logs"];
const ORG_OWNERS_SEE: AdminPart[] = ["holds", "dlp", "barriers"];

export function AdminPage(props: AdminShared & { heading: string; admin: boolean; home: string; organizes: boolean; several: boolean; part: AdminPart; onClose: () => void; onApps: () => void }) {
  const { t } = props;
  const part = props.part;
  // What its parts ask is of the workspace they are of, the organization's of all of it.
  pagesOf(ORG_PARTS.includes(part) ? "" : props.place);
  useEffect(() => () => pagesOf(""), []);
  // The organization's own analytics and people are its administrators', listed where it has several workspaces.
  const standing = useOrgStanding(props.organizes);
  const orgAdmin = standing && standing.is_admin;
  // Its owners own their own workspace too.
  const orgOwner = props.owner && props.organizes ? standing && standing.is_owner : false;
  const ofOrg = ORG_ANALYTICS.includes(part) || ORG_ROLES.includes(part);
  const ofOwners = ORG_OWNERS_SEE.includes(part);
  // A guest sees none of them: they are told of the people in their channels alone. One who looks after this workspace
  // is none here, whatever they are in their own.
  const guest = useGuest() && !props.admin;
  // Those chosen to look after its apps, administrators or not, see what is asked of them there.
  const approvesApps = useApprovesApps(props.place, props.home);
  // Its workspaces and groups are listed to whoever looks after their own one
  // (organizes), beside the pages of another they look after or don't.
  const sees = (id: AdminPart) =>
    !guest &&
    (id === "orgTransferOwnership"
      ? standing?.can_transfer === true
      : ORG_ANALYTICS.includes(id) || ORG_ROLES.includes(id)
        ? orgAdmin === true
        : ORG_PARTS.includes(id)
          ? props.organizes
          : ORG_OWNERS_SEE.includes(id) && props.owner
            ? orgOwner === true
            : props.admin
              ? props.owner || !(OWNERS_SEE.includes(id) || ORG_OWNERS_SEE.includes(id))
              : MEMBERS_SEE.includes(id) || (id === "apps" && approvesApps) || (id === "customize" && props.theirs.some((one) => one.id === props.place && customizes(one))));
  const theirs = sees(part);
  // Until what they are in the organization is known, and else why they don't see it: whose it is, which who looks after
  // the workspace may not be, and nor may its owner.
  const orgsOwn = useOrgOwnersOwn(props.place, ofOwners && !guest && !props.owner);
  const asking = !guest && ((ofOrg && orgAdmin === null) || (ofOwners && (orgOwner === null || orgsOwn === null)));
  const whyNot = guest
    ? "adminNotGuests"
    : part === "orgTransferOwnership"
      ? "why_not_org_primary_owner"
      : ofOrg
        ? "anOrgOnly"
        : ofOwners && (props.owner || orgsOwn)
          ? "why_not_an_org_owner"
          : ofOwners || OWNERS_SEE.includes(part)
            ? "why_not_an_owner"
            : "why_not_an_admin";
  const groups = GROUPS.flatMap(([label, parts]) => {
    const listed = (id: AdminPart) => (ORG_ROLES.includes(id) ? standing?.several : props.several || !ORG_ANALYTICS.includes(id));
    const seen = parts.filter(([id]) => sees(id) && listed(id));
    return seen.length ? [[label, seen] as (typeof GROUPS)[number]] : [];
  });
  const shown: Record<AdminPart, ReactNode> = {
    workspaces: <Workspaces {...props} />,
    members: <Members {...props} />,
    groups: <Groups {...props} />,
    invites: <Invitations {...props} />,
    profiles: <ProfileFields {...props} />,
    rules: <Rules {...props} approvesApps={Boolean(approvesApps)} />,
    about: <About {...props} />,
    thisWorkspace: <ThisWorkspace {...props} />,
    channels: <Channels {...props} />,
    apps: <Apps {...props} approvesApps={Boolean(approvesApps)} />,
    customize: <Customize {...props} />,
    holds: <Holds {...props} />,
    dlp: <Dlp {...props} />,
    barriers: <Barriers {...props} />,
    slack: <SlackPage {...props} />,
    import: <ImportPage {...props} />,
    export: <ExportPage {...props} orgOwner={orgOwner === true} />,
    logs: <Logs {...props} />,
    analytics: <AnalyticsOverview {...props} />,
    analyticsMembers: <AnalyticsMembers {...props} />,
    analyticsChannels: <AnalyticsChannels {...props} />,
    security: <Security {...props} />,
    accessLogs: <AccessLogs {...props} />,
    advisor: <Advisor {...props} />,
    deleteWorkspace: <DeleteWorkspace {...props} />,
    transferOwnership: <TransferOwnership {...props} />,
    connections: <Connections {...props} />,
    connectInvites: <ConnectRequests {...props} />,
    accountTypes: <AccountTypes {...props} />,
    orgPeople: <OrgPeople {...props} />,
    orgTransferOwnership: <TransferOwnership {...props} org />,
    orgOverview: <AnalyticsOverview {...props} org />,
    orgWorkspaces: <OrgWorkspacesAnalytics {...props} />,
    orgMembers: <OrgMembersAnalytics {...props} />,
    orgChannels: <OrgChannelsAnalytics {...props} />,
    orgHuddles: <OrgHuddles {...props} />,
    orgWorkflows: <OrgWorkflowsAnalytics {...props} />,
    orgAgents: <OrgAgents {...props} />,
  };
  return (
    <div className="m-admin">
      <nav className="m-admin-nav" aria-label={t("adminTitle")}>
        <button type="button" className="m-admin-back" onClick={props.onClose}><I.ArrowLeft size={16} /> {t("adminBack")}</button>
        <strong className="m-admin-name">{props.heading}</strong>
        {groups.map(([label, parts]) => (
          <div key={label} role="group" aria-label={t(label)}>
            <h2>{t(label)}</h2>
            {parts.map(([id, word]) => <button key={id} type="button" aria-current={part === id ? "page" : undefined} onClick={() => props.onPart(id)}>{t(word)}</button>)}
          </div>
        ))}
        {props.admin && (
          <div role="group" aria-label={t("adminTools")}>
            <h2>{t("adminTools")}</h2>
            <button type="button" onClick={() => broadcast({ type: "add_emoji" })}>{t("catOwn")}</button>
            <button type="button" onClick={props.onApps}>{t("adminApps")}</button>
          </div>
        )}
      </nav>
      <div className="m-admin-part">
        {part === "apps" && !guest && approvesApps === undefined ? <div aria-busy="true" /> : theirs ? (
          // A part that can't be drawn says so beside the list of parts, the others there to go to.
          <ScreenBoundary t={t} of={part}>
            <Suspense key={ofOrg ? part : props.tab} fallback={<div aria-busy="true" />}>{shown[part]}</Suspense>
          </ScreenBoundary>
        ) : (
          <>
            <AdminHead title={t(partWord(part))} />
            {asking ? <div aria-busy="true" /> : <p className="m-empty" role="status">{t(whyNot)}</p>}
          </>
        )}
      </div>
    </div>
  );
}

/** A part's head: its title, and what it has at the right. */
export function AdminHead({ title, help, children }: { title: string; help?: ReactNode; children?: ReactNode }) {
  return (
    <header className="m-admin-head">
      <div>
        <h1>{title}</h1>
        {help && <p className="m-dim">{help}</p>}
      </div>
      {children}
    </header>
  );
}
