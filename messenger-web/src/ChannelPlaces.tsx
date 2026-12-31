// A channel's workspaces in its details: the card naming the workspaces it is
// in and, for an administrator, changing them — which workspaces (some, or all
// of the organization's), a new name first when one is taken where it goes,
// then a review of what changes before it is saved: whom it comes to, who can't
// come into it any more, and that those in it stay.
import { fieldEnter, fieldGivesUp } from "@leafen/shared-web/fieldKeyBoundary";
import { foundByName } from "@leafen/shared-web/soNamed";
import { useState } from "react";

import { callMethod } from "./api";
import { AT, channelTextOf, ChannelWordsOf } from "./channelMark";
import type { AdminTeam } from "./adminWorkspaceWire.generated";
import type { ConversationObject } from "./conversationsWire.generated";
import { EditRow } from "./DetailsRow";
import { readEvery } from "./every";
import { whyWords } from "./FailedLine";
import { GuideLink } from "./guide";
import { useChipPick } from "./chipPick";
import * as I from "./icons";
import type { Place } from "./sidebar";
import { useRead } from "./useRead";

export type { Place };
import { namedPlaces } from "./particles";
import type { Words } from "./words";
import { PlaceIcon } from "./WorkspaceMenu";
import { listed } from "./namesSaid";

/** A channel as conversations.info answers it, its name always there. */
export type PlacedInfo = Pick<ConversationObject, "id" | "context_team_id" | "internal_team_ids" | "is_org_shared" | "is_private"> & { name: string };

/** The workspaces a channel is in: its own list, else the one it is of;
 * one the whole organization shares is in every workspace. */
export function placedIn(info: Pick<ConversationObject, "context_team_id" | "internal_team_ids" | "is_org_shared">, places: Place[]): string[] {
  if (info.is_org_shared && !info.internal_team_ids?.length) return places.map((one) => one.id);
  if (info.internal_team_ids?.length) return info.internal_team_ids;
  return info.context_team_id ? [info.context_team_id] : [];
}

export function ChannelPlaces({ t, info, places, org, admin, onSaved }: {
  t: Words;
  info: PlacedInfo;
  places: Place[];
  org: string;
  admin: boolean;
  onSaved: () => void;
}) {
  const [editing, setEditing] = useState(false);
  // An administrator looks after a channel that is also in workspaces they aren't in: those are the organization's list's to
  // name, and stay with it as others are chosen. One it couldn't be read for is still there, by no name.
  const theirs = useRead<AdminTeam>(admin ? "places" : "", async () => {
    if (!admin) return { items: [], next: "" };
    const answer = await callMethod("admin.teams.list");
    return answer.ok ? { items: answer.teams, next: "" } : { why: answer.error };
  });
  const others = theirs.items.filter((team) => !places.some((one) => one.id === team.id));
  const every = [...places, ...others.map((team): Place => ({ id: team.id, name: team.name, icon: team.icon?.image_132 }))];
  const known = placedIn(info, every).map((id) => every.find((one) => one.id === id) ?? { id, name: "" });
  const shown = known.filter((one) => one.name);
  return (
    <>
      <EditRow t={t} label={t("editWorkspaceAccess")} onEdit={admin && (() => setEditing(true))}>
        <strong>{t("workspacesWithAccess")}</strong>
        <p className="m-placed-list">
          {shown.map((place) => (
            <span key={place.id} className="m-placed">
              <span className="m-place-chip-icon"><PlaceIcon place={place} /></span>
              {place.name}
            </span>
          ))}
        </p>
        <p><GuideLink to="channels-in-several-workspaces">{t("learnMore")}</GuideLink></p>
      </EditRow>
      {editing && (
        <PlacesEditor t={t} info={info} places={every} own={places.map((one) => one.id)} org={org} now={known.map((one) => one.id)}
          onClose={() => setEditing(false)} onSaved={() => (setEditing(false), onSaved())} />
      )}
    </>
  );
}

type Stage = "which" | "rename" | "review";

function PlacesEditor({ t, info, places, own, org, now, onClose, onSaved }: {
  t: Words;
  info: PlacedInfo;
  places: Place[];
  /** Those the reader is in. */
  own: string[];
  org: string;
  now: string[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const wasAll = Boolean(info.is_org_shared && !info.internal_team_ids?.length);
  const [all, setAll] = useState(wasAll);
  // Of one in every workspace, which are to keep it is chosen from none.
  const [chosen, setChosen] = useState<string[]>(wasAll ? [] : now);
  const [typed, setTyped] = useState("");
  const chips = useChipPick(chosen.length, (at) => setChosen((list) => list.filter((_, other) => other !== at)));
  const [stage, setStage] = useState<Stage>("which");
  const [name, setName] = useState(info.name);
  const [busy, setBusy] = useState(false);
  const [why, setWhy] = useState("");
  const changed = all !== wasAll || (!all && (chosen.length !== now.length || chosen.some((id) => !now.includes(id))));
  const added = chosen.filter((id) => !now.includes(id)), gone = now.filter((id) => !chosen.includes(id)), kept = chosen.filter((id) => now.includes(id));
  const offered = foundByName(places.filter((one) => !chosen.includes(one.id) && (own.includes(one.id) || now.includes(one.id))), typed, (one) => one.name);
  const nameOf = (id: string) => places.find((one) => one.id === id)?.name || t("otherWorkspaces");

  // Renamed first when asked to, then placed; a name taken where it goes
  // asks for another before anything changes.
  async function save() {
    setBusy(true);
    setWhy("");
    if (name !== info.name) {
      const renamed = await callMethod("conversations.rename", { channel: info.id, name });
      if (!renamed.ok) {
        setBusy(false);
        setWhy(renamed.error);
        setStage("rename");
        return;
      }
    }
    const answer = await callMethod("admin.conversations.setTeams", {
      channel_id: info.id,
      ...(all ? { org_channel: "true" } : { target_team_ids: chosen.join(",") }),
    });
    setBusy(false);
    if (answer.ok) return onSaved();
    if (answer.error === "name_taken") return setStage("rename");
    setWhy(answer.error);
  }
  // Next from the first step: a name taken in a workspace it would come
  // into asks for a new one before the review.
  async function next() {
    setBusy(true);
    const taken = await readEvery<ConversationObject>("conversations.list", "channels", { types: "public_channel,private_channel" });
    setBusy(false);
    const goingTo = all ? places.map((one) => one.id) : chosen;
    const clash = taken.ok && taken.items.some((one) => one.id !== info.id && one.name === name && placedIn(one, places).some((id) => goingTo.includes(id)));
    setStage(clash ? "rename" : "review");
  }

  const channel = <strong><ChannelWordsOf id={info.id} said={`#${AT}`} name={name} known={info.is_private} /></strong>;
  return (
    <div className="m-modal-back m-modal-over" role="presentation" onClick={onClose}>
      <div className="m-modal m-places-dialog" role="dialog" aria-label={t(stage === "which" ? "whichWorkspaces" : stage === "rename" ? "renameThisChannel" : "reviewChanges")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(stage === "which" ? "whichWorkspaces" : stage === "rename" ? "renameThisChannel" : "reviewChanges")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {stage === "which" && (
          <>
            <p>{t(info.is_private ? "whichWorkspacesHelpClosed" : "whichWorkspacesHelp")}</p>
            <label className="m-choice">
              <input type="radio" name="places" autoFocus={!wasAll} checked={!all} onChange={() => setAll(false)} />
              <span>{t("selectedWorkspaces")}</span>
            </label>
            {!all && (
              <div className="m-place-chips">
                {chosen.map((id, index) => {
                  const place = places.find((one) => one.id === id);
                  return (
                    <span key={id} className="m-place-chip" {...chips.chip(index)}>
                      {place && <span className="m-place-chip-icon"><PlaceIcon place={place} /></span>}
                      {nameOf(id)}
                      <button type="button" aria-label={t("remove")} onClick={() => setChosen((list) => list.filter((one) => one !== id))}><I.Close size={12} /></button>
                    </span>
                  );
                })}
                <input
                  value={typed}
                  aria-label={t("selectedWorkspaces")}
                  onChange={(event) => setTyped(event.target.value)}
                  {...chips.words}
                  onKeyDown={(event) => {
                    if (chips.keys(event)) return;
                    if (fieldEnter(event) && typed && offered[0]) (event.preventDefault(), setChosen((list) => [...list, offered[0].id]), setTyped(""));
                    // The list alone goes; the window it is in stays.
                    if (fieldGivesUp(event) && typed) (event.preventDefault(), setTyped(""));
                  }}
                />
                {typed && offered.length > 0 && (
                  <div className="m-place-picker-list" role="listbox">
                    {offered.map((one) => (
                      <button key={one.id} type="button" role="option" aria-selected={false} onClick={() => (setChosen((list) => [...list, one.id]), setTyped(""))}>
                        <span className="m-place-chip-icon"><PlaceIcon place={one} /></span>
                        <span>{one.name}</span>
                        {one === offered[0] && <span className="m-suggest-enter">{t("enterKey")}</span>}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}
            <label className="m-choice">
              <input type="radio" name="places" autoFocus={wasAll} checked={all} onChange={() => setAll(true)} />
              <span>{t("allOrgWorkspaces", { org })}</span>
            </label>
            <div className="m-dialog-foot">
              <span />
              <span className="m-dialog-buttons">
                <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
                {changed ? (
                  <button type="button" className="m-green" disabled={busy || (!all && chosen.length === 0)} onClick={() => void next()}>{t("next")}</button>
                ) : (
                  <button type="button" className="m-green" onClick={onClose}>{t("doneWord")}</button>
                )}
              </span>
            </div>
          </>
        )}
        {stage === "rename" && (
          <>
            <p>{t("nameInUseElsewhere", { channel: channelTextOf(info.id, `#${AT}`, info.name, info.is_private), org })}</p>
            <label className="m-field-label" htmlFor="m-places-name">{t("channelNameCard")}</label>
            <div className="m-name-field">
              <input id="m-places-name" autoFocus value={name} onChange={(event) => setName(event.target.value.toLowerCase().replace(/\s/g, "-").slice(0, 80))} />
              <span className="m-name-left">{80 - name.length}</span>
            </div>
            <p className="m-field-help">{t("channelNameRules")}</p>
            {why && <p className="m-field-error" role="alert">{whyWords(t, why)}</p>}
            <div className="m-dialog-foot">
              <span />
              <span className="m-dialog-buttons">
                <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
                <button type="button" className="m-green" disabled={!name || name === info.name} onClick={() => (setWhy(""), setStage("review"))}>{t("next")}</button>
              </span>
            </div>
          </>
        )}
        {stage === "review" && (
          <>
            {all ? (
              <>
                <p>{namedPlaces({ channel }, (at) => t("shareWithAll", { ...at, count: places.length, org }))}</p>
                <ul>
                  <li>{t(info.is_private ? "shareAllCanClosed" : "shareAllCan", { org })}</li>
                  {!info.is_private && <li>{t("shareFuture")}</li>}
                </ul>
              </>
            ) : (
              <>
                {(added.length > 0 || gone.length === 0) && (
                  <>
                    <p>{namedPlaces({ channel }, (at) => t("shareWithMembersOf", { ...at, workspace: listed((added.length ? added : kept).map(nameOf)) }))}</p>
                    <ul>
                      <li>{t(info.is_private ? "shareMembersCanClosed" : "shareMembersCan")}</li>
                      {gone.length === 0 && wasAll && <li>{t("shareFutureNot")}</li>}
                    </ul>
                  </>
                )}
                {added.length > 0 && gone.length > 0 && <hr />}
                {gone.length > 0 && (
                  <>
                    <p>{namedPlaces({ channel }, (at) => t("shareStops", { ...at, workspace: listed(gone.map(nameOf)) }))}</p>
                    <ul>
                      <li>{t(info.is_private ? "shareStopsClosed" : "shareStopsOpen")}</li>
                      <li>{t("shareStopsStay")}</li>
                      {added.length === 0 && <li>{t(info.is_private ? "shareKeepsClosed" : "shareKeeps", { workspace: listed(kept.map(nameOf)) })}</li>}
                      {wasAll && <li>{t("shareFutureNot")}</li>}
                    </ul>
                  </>
                )}
              </>
            )}
            <p>{t("shareNotified")} <GuideLink to="channels-in-several-workspaces">{t("learnMore")}</GuideLink></p>
            {why && <p className="m-field-error" role="alert">{whyWords(t, why)}</p>}
            <div className="m-dialog-foot">
              <span />
              <span className="m-dialog-buttons">
                <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
                <button type="button" className="m-green" autoFocus disabled={busy} onClick={() => void save()}>{t("saveChanges")}</button>
              </span>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
