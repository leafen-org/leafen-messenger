// A channel's details' 에이전트 및 앱 and 자동화: the apps in it to find, add
// (from the workspace's apps, more in Agents and Tools) and take out; and its
// workflows, or the card leading to the workflow builder while it has none.
import { useState, type ReactNode } from "react";

import { act } from "./act";
import { AddPeople } from "./AddPeople";
import type { WebhooksHere } from "./channelHooks";
import { AT, ChannelWords } from "./channelMark";
import { ReadFailed } from "./FailedLine";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Avatar } from "./ui";
import { Menu } from "./Under";
import type { Words } from "./words";
import { useRead } from "./useRead";
import { aboutWorkflow } from "./workflow/aboutWorkflow";
import { useChannelList } from "./workflow/channelLists";
import type { Workflow } from "./workflow/model";
import { WorkflowMark } from "./workflow/WorkflowMark";
import { readWorkflows } from "./workflow/WorkflowsTab";

/** What an app's row has at its end: a menu to take it out of the channel. */
function TakenOut({ t, onTake }: { t: Words; onTake: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="m-member-end">
      <span className="m-pick">
        <button type="button" className="m-icon-button m-member-menu" aria-label={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}>
          <I.Kebab size={16} />
        </button>
        {open && (
          <Menu className="m-pick-menu m-pick-right" onClose={() => setOpen(false)}>{() => <>
            <button type="button" role="menuitem" className="m-danger-item" onClick={() => (setOpen(false), onTake())}>
              <span>{t("removeFromChannel")}</span>
            </button>
          </>}</Menu>
        )}
      </span>
    </span>
  );
}

function AppRow(o: { t: Words; id: string; name: string; about?: string; children?: ReactNode }) {
  return (
    <div className="m-member-row">
      <Avatar name={o.name} size={36} id={o.id} />
      {o.about ? <span className="m-app-row-names"><strong>{o.name}</strong><small>{o.about}</small></span> : <strong>{o.name}</strong>}
      <span className="m-bot-word">{o.t("appWord")}</span>
      {o.children}
    </div>
  );
}

export function ChannelApps(o: {
  t: Words;
  language: string;
  channel: { id: string; name: string; is_private?: boolean };
  // The apps in it, and every app of the workspace (their bots), by ID.
  apps: string[];
  workspaceApps: { id: string; name: string }[];
  nameOf: (id: string) => string;
  joined: string[];
  // Whether the reader takes them out of it (channelRules.ts).
  takesOut: boolean;
  // The webhooks that post in it, of apps in it or not.
  hooks: WebhooksHere;
  onChanged: () => void;
  onClose: () => void;
}) {
  const { t, hooks } = o;
  // An app comes in as its people do: a guest adds one where they add people (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const [query, setQuery] = useState("");
  const [adding, setAdding] = useState(false);
  const wanted = query.trim().toLowerCase();
  const found = (name: string) => !wanted || name.toLowerCase().includes(wanted);
  const day = new Intl.DateTimeFormat(o.language, { dateStyle: "medium" });
  return (
    <>
      <div className="m-members-find">
        <label className="m-directory-field">
          <I.Search size={16} />
          <input autoFocus value={query} placeholder={t("findApps")} onChange={(event) => setQuery(event.target.value)} />
        </label>
      </div>
      {mayAddAndLeave(guest, o.channel, frontline) && (
        <button type="button" className="m-member-row" onClick={() => setAdding(true)}>
          <span className="m-add-person"><I.PersonPlus size={20} /></span>
          <strong>{t("addApps")}</strong>
        </button>
      )}
      {o.apps.filter((id) => found(o.nameOf(id))).map((id) => (
        <AppRow key={id} t={t} id={id} name={o.nameOf(id)}>
          {o.takesOut && <TakenOut t={t} onTake={() => void act("conversations.kick", { channel: o.channel.id, user: id }).then((went) => went && o.onChanged())} />}
        </AppRow>
      ))}
      {hooks.why && <ReadFailed t={t} why={hooks.why} words={t("hooksHereFailed")} onRetry={hooks.read} />}
      {hooks.list.filter((hook) => found(hook.app_name)).map((hook) => (
        <AppRow key={hook.id} t={t} id={hook.bot_user ?? ""} name={hook.app_name}
          about={t(hook.created_by ? "hookHereBy" : "hookHereOn", { name: o.nameOf(hook.created_by ?? ""), day: day.format(new Date(hook.created * 1000)) })}>
          {hook.may_remove && <TakenOut t={t} onTake={() => void act("apps.webhooks.delete", { channel: o.channel.id, webhook_id: hook.id }).then(hooks.read)} />}
        </AppRow>
      ))}
      {adding && (
        <AddPeople t={t} channel={o.channel} people={o.workspaceApps} members={o.joined}
          title={<ChannelWords said={t("addAppsTitle", { channel: `#${AT}` })} name={o.channel.name} locked={o.channel.is_private} size={18} />}
          placeholder={t("searchApps")}
          more={{ words: t("moreApps"), run: () => (setAdding(false), o.onClose(), broadcast({ type: "open_tools", open: "apps" })) }}
          onClose={() => setAdding(false)} onAdded={() => (setAdding(false), o.onChanged())} />
      )}
    </>
  );
}

export function ChannelAutomation(o: { t: Words; channel: string; onClose: () => void }) {
  const { t } = o;
  // The channel's workflows, featured or bookmarked, each once.
  const featured = useChannelList("featured", o.channel).items, bookmarked = useChannelList("bookmarked", o.channel).items;
  const listed = [...featured, ...bookmarked.filter((one) => !featured.some((other) => other.workflow_id === one.workflow_id))];
  // The workspace's list has the picture of each that is this server's.
  const all = useRead<Workflow>("workflows", readWorkflows).items;
  if (listed.length > 0) {
    return (
      <div className="m-card m-settings-list">
        {listed.map((one) => {
          const known = one.origin ? undefined : all.find((workflow) => workflow.id === one.workflow_id);
          const about = aboutWorkflow(t, { description: one.description, app_id: known?.app_id });
          return (
            <button key={`${one.origin ?? ""}${one.id}`} type="button" className="m-settings-row"
              onClick={() => (o.onClose(), broadcast({ type: "open_workflow", link: one.id, origin: one.origin ?? "" }))}>
              <WorkflowMark workflow={known ?? {}} size={36} />
              <span className="m-app-row-names"><strong>{one.title}</strong>{about && <small>{about}</small>}</span>
            </button>
          );
        })}
      </div>
    );
  }
  return (
    <div className="m-card m-automation-card">
      <div>
        <strong>{t("automationTitle")}</strong>
        <p>{t("automationHelp")}</p>
        <button type="button" className="m-plain m-small" onClick={() => (o.onClose(), broadcast({ type: "open_tools", open: "" }))}>{t("automationGo")}</button>
      </div>
      <span className="m-automation-art" aria-hidden="true">
        <I.Workflow size={22} />
        <I.ArrowRight size={14} />
        <I.Hash size={22} />
      </span>
    </div>
  );
}
