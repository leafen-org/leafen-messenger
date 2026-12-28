// What an app asks for before it is installed, a page: on the left the app, who
// made it, where it is used and the channel its webhook posts to; on the right
// what it can view and what it can do, each scope in its own words in its group
// (scopeGroups.ts), and Allow or Cancel. An app's own site leads to it
// (Allow.tsx), and so does whoever looks after one here (InstallAsk.tsx).
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useLayoutEffect, useMemo, useRef, useState } from "react";

import { PlacePicker } from "../PlacePicker";
import { whyWords } from "../FailedLine";
import { channelChoice } from "../channelMark";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { useGivenTitle } from "../useTabTitle";
import type { Words } from "../words";
import { AppMark } from "./AppMark";
import type { Place } from "../sidebar";
import type { AppAdministers } from "../appsWire.generated";
import { Administers } from "./Administers";
import { AskForApp } from "./AskForApp";
import { AddNow, placesRead, useOrgPlaces } from "./OrgInstall";
import { grouped, ScopeFold } from "./ScopeFold";
import { ACTIONS, VIEWS, type ScopeGroup } from "./scopeGroups";
import "./allow.css";

export type Asked = {
  app: { id: string; name: string; description?: string; image?: string };
  bot_scopes: string[];
  user_scopes: string[];
  team: string;
  // The workspace it is installed into: its webhook's channel is one of its.
  team_id?: string;
  asks_channel?: boolean;
  bot_name?: string;
  unfurl_domains?: string[] | null;
  // One that may be installed over the whole organization, to its administrators.
  can_install_org?: boolean;
  org_name?: string;
  // Why the reader may not install it in the workspace; where the administrators approve it first, whether they
  // asked already, may ask, and have to say why.
  may_not_install?: string;
  is_requested?: boolean;
  may_request?: boolean;
  needs_reason?: boolean;
  // Of one that asks to administer.
  administers?: AppAdministers;
};

const ICONS: Record<ScopeGroup, typeof I.Person> = { uc: I.Person, cc: I.Bubbles, wc: I.Apps, ua: I.Person, ca: I.Bubbles, wa: I.Apps, aa: I.Gear };

export type Channel = { id: string; name: string; places?: string[] };

/** The channels a webhook may post in: those of the workspace the app goes
 * into (one of another workspace of the organization isn't there to post in). */
function channelsIn(channels: Channel[], team: string | undefined): Choice[] {
  return channels
    .filter((one) => !team || !one.places?.length || one.places.includes(team))
    .map(channelChoice);
}

/** A yes, and how: over the whole organization, added to the workspaces chosen, its webhook's channel. */
export type Yes = { org: boolean; places: string[]; channel: string };

/** What the installing methods take of a yes. */
export const yesArgs = ({ org, places, channel }: Yes): Record<string, string> => ({
  ...(org ? { is_enterprise_install: "true", ...(places.length ? { team_ids: places.join(",") } : {}) } : {}), ...(channel ? { channel } : {}),
});

export function AllowPage({ t, asked, why, failed, going, channels, orgFirst = true, onAllow, onCancel, onClose }: {
  t: Words;
  asked: Asked | null;
  why: string;
  /** The app that couldn't be asked for, and the address it gave to go back to. */
  failed?: { app: string; address: string };
  going: boolean;
  channels: Channel[];
  /** Over the organization at first, where it may be. */
  orgFirst?: boolean;
  onAllow: (yes: Yes) => void;
  onCancel: () => void;
  onClose: () => void;
}) {
  const [channel, setChannel] = useState("");
  // Theirs isn't an account that lets an app in: trying again changes nothing.
  const never = why === "user_is_restricted";
  const problem = never ? t("appAuthNotYours") : failed?.app ? t("appAuthProblemOf", { app: failed.app }) : t("appAuthProblem");
  useGivenTitle(asked ? t("appAsks", { app: asked.app.name }) : why ? problem : undefined);
  // Over the whole organization, as its administrators may install one that
  // may be: the workspaces it is added to now.
  const [picked, setOrg] = useState<boolean | null>(null);
  const org = Boolean(asked?.can_install_org) && (picked ?? orgFirst);
  const [chosen, setChosen] = useState<string[]>([]);
  // Kept out of the workspace, it is said before a yes is asked for.
  const kept = org ? "" : asked?.may_not_install ?? "";
  // Over the organization, the workspace its webhook posts in, chosen before its channel: where it goes, at first.
  const [hookPlace, setHookPlace] = useState("");
  const places = useOrgPlaces(Boolean(asked?.can_install_org));
  // "More permissions" while the list goes on below what is shown.
  const list = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const box = list.current;
    if (!box) return;
    const look = () => setMore(box.scrollTop + box.clientHeight < box.scrollHeight - 1);
    look();
    const sized = new ResizeObserver(look);
    sized.observe(box);
    for (const child of box.children) sized.observe(child);
    box.addEventListener("scroll", look);
    return () => (sized.disconnect(), box.removeEventListener("scroll", look));
  }, [asked]);
  const groups = asked ? grouped(t, asked) : null;
  const hookTeam = (org && hookPlace) || asked?.team_id;
  const choices = useMemo(() => channelsIn(channels, hookTeam), [channels, hookTeam]);
  // The organization's workspaces one may choose for it: those the person has channels in.
  const hookPlaces = places.items.filter((one) => one.id === asked?.team_id || channels.some((channel) => channel.places?.includes(one.id)));
  return (
    <div className="m-allow-page" role="dialog" aria-label={asked ? t("appAsks", { app: asked.app.name }) : t("appInstall")}>
      <header className="m-allow-top"><img src={serviceIconUrl("messenger", 28)} srcSet={serviceIconSrcSet("messenger", 28)} alt="" width={28} height={28} /><strong>Leafen</strong></header>
      <div className="m-allow-body">
        <section className="m-allow-app">
          {asked ? (
            <>
              <AppMark app={asked.app} size={56} />
              <h1>{t("appAsks", { app: asked.app.name })}</h1>
              <p className="m-dim">{org ? t("appAsksMadeInOrg", { org: asked.org_name ?? "" }) : t("appAsksMadeHere", { workspace: asked.team })}</p>
              <h3>{t("appAsksWhere", { app: asked.app.name })}</h3>
              {asked.can_install_org ? (
                <div className="m-allow-where" role="radiogroup" aria-label={t("appAsksWhere", { app: asked.app.name })}>
                  <label className="m-org-where"><input type="radio" name="where" checked={org} onChange={() => setOrg(true)} /> {t("orgAnOrganization")}</label>
                  {org && <div className="m-allow-place">{asked.org_name}</div>}
                  <label className="m-org-where"><input type="radio" name="where" checked={!org}
                    onChange={() => (setOrg(false), hookPlace && hookPlace !== asked.team_id && setChannel(""))} /> {t("orgAWorkspace")}</label>
                  {!org && <div className="m-allow-place">{asked.team}</div>}
                </div>
              ) : <div className="m-allow-place">{asked.team}</div>}
              {org && <AddNow t={t} places={places} chosen={chosen} onChange={setChosen} />}
              {kept && kept !== "app_approval_required" && <p className="m-kit-wrong" role="status"><I.Info size={14} /> {whyWords(t, kept)}</p>}
              {kept === "app_approval_required" && (
                <AskForApp key={String(asked.is_requested)} t={t} id={asked.app.id} requested={asked.is_requested} may={asked.may_request} needsReason={asked.needs_reason} />
              )}
              {asked.asks_channel && !kept && (
                <>
                  <h3>{t("appAsksChannel")}</h3>
                  {/* Over the organization, the workspace its webhook posts in — any of the organization's the
                      person is in, asked first —, then the channel there. */}
                  {org && <PlacePicker t={t} places={hookPlaces.length ? hookPlaces : [here(places.items, asked)]} place={hookTeam ?? ""} placeholder={t("appAsksHookPlaceFind")}
                    onPick={(id) => id !== hookTeam && (setHookPlace(id), setChannel(""))} />}
                  <PeoplePicker t={t} label={t("appAsksChannel")} placeholder={t("appAsksChannelFind")} choices={choices} picked={channel ? [channel] : []} opens
                    onPick={(ids) => setChannel(ids.at(-1) ?? "")} />
                  <p className="m-dim">{t("appAsksChannelWhy", { app: asked.app.name })}</p>
                </>
              )}
            </>
          ) : why ? (
            // The app couldn't be asked for: the page that says a problem came up, and what it was.
            <div className="m-allow-failed" role="alert">
              <p className="m-allow-failed-head"><I.Warning size={18} /> {problem}</p>
              <p>{t(never ? "appAuthNotYoursAsk" : "appAuthProblemAgain")}</p>
              {!never && <h3>{t("appAuthDetails")}</h3>}
              {!never && <p className="m-allow-failed-why">{whyWords(t, why)}{why === "bad_redirect_uri" && failed?.address && <><br />{t("appAuthPassed", { address: failed.address })}</>}</p>}
            </div>
          ) : <p role="status">{t("kitLoading")}</p>}
          {asked && why && <p className="m-kit-wrong" role="alert"><I.Close size={14} /> {whyWords(t, why)}</p>}
          {!asked && <div className="m-modal-buttons"><button type="button" className="m-plain" onClick={onClose}>{t("close")}</button></div>}
        </section>
        {asked && groups && (
          <section className="m-allow-asks">
            {org && <p className="m-allow-warn" role="note"><I.Warning size={20} /><span>{t("orgInstallUpdates")}</span></p>}
            {asked.administers && <Administers t={t} app={asked.app.name} org={asked.org_name ?? ""} asks={asked.administers} over={org} placed={asked.can_install_org !== undefined} />}
            <div className="m-allow-list" ref={list}>
              {([["appAsksBot", VIEWS], ["appAsksYou", ACTIONS]] as const).map(([title, part]) => part.some((group) => groups.has(group)) && (
                <div key={title} className="m-allow-part">
                  <h4>{t(title, { app: asked.app.name })}</h4>
                  {part.filter((group) => groups.has(group)).map((group) => <ScopeFold key={group} icon={ICONS[group]} words={t(`scopeGroup_${group}`)} rows={groups.get(group)!} />)}
                </div>
              ))}
              {more && (
                <button type="button" className="m-allow-more" onClick={() => list.current?.scrollBy({ top: list.current.clientHeight / 2, behavior: "smooth" })}>
                  <I.ArrowDown size={12} /> {t("appAsksMore")}
                </button>
              )}
            </div>
            <p className="m-dim m-allow-shares">{t("appAsksShares", { app: asked.app.name })}</p>
            {org && <p className="m-dim m-allow-shares">{t("orgInstallApproves")}</p>}
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" disabled={going} onClick={onCancel}>{t("cancel")}</button>
              {!kept && (
                <button type="button" className="m-green" disabled={going || (asked.asks_channel && !channel) || (org && !placesRead(places))}
                  onClick={() => onAllow({ org, places: org ? chosen : [], channel })}>{t("appAllow")}</button>
              )}
            </div>
          </section>
        )}
      </div>
    </div>
  );
}

/** The workspace it goes into, as the organization's list has it, for its picture. */
function here(places: Place[], asked: Asked): Place {
  return places.find((one) => one.id === asked.team_id) ?? { id: asked.team_id ?? "", name: asked.team };
}
