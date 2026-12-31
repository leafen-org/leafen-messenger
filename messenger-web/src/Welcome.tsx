// What stands over a conversation's first message: a channel's own
// (ChannelWelcome.tsx), whom a direct message is with — one's own space, an
// app, someone —, or a group's people.
import { useContext } from "react";

import { useAccountMay } from "./accountMay";
import { ChannelWelcome } from "./ChannelWelcome";
import { conversationName, type Conversation } from "./Frame";
import { GroupWelcome } from "./GroupName";
import * as I from "./icons";
import { wantAppTab } from "./kit/AppHome";
import { broadcast } from "./liveBus";
import { PresenceDot, PresenceMark } from "./Presence";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { noted } from "./namesSaid";
import { EVERY } from "./workspaceRules";

// An app here answers whenever it is asked, as the Web API says of it.
const HERE = { active: true, paused: false };

export function Welcome({ t, language, current, me, names, app, posts, waiting }: {
  t: Words; language: string; current: Conversation; me?: string; names: Record<string, string>; posts?: boolean;
  // The app it is with, "" for none at work.
  app: string;
  // Another organization's channel its administrators haven't approved yet.
  waiting?: boolean;
}) {
  const people = useContext(PeopleContext);
  const may = useAccountMay(EVERY);
  const name = conversationName(current);
  if (current.kind === "channel" && waiting)
    return (
      <div className="m-welcome m-made-head">
        <h2 className="m-made-title"><I.External size={26} /><bdi>{name}</bdi></h2>
        <p>{t("connectWaitsHead")}</p>
      </div>
    );
  if (current.kind === "channel")
    return (
      <div className="m-welcome">
        <ChannelWelcome t={t} language={language} id={current.id} name={name} archived={current.archived} me={me} names={names} posts={posts} />
      </div>
    );
  if (current.kind === "group") return <GroupWelcome t={t} language={language} people={current.people} />;
  const { person } = current;
  const gone = Boolean(people.users[person.id]?.deleted), left = gone && !person.bot;
  // An app: beside its face its name and that it answers, under them what it does, in its About tab.
  if (person.bot && (app || people.users[person.id]?.is_workflow_bot === false)) return (
    <div className="m-welcome m-dm-welcome">
      <div className="m-app-welcome">
        <Avatar name={name} size={72} id={person.id} />
        <h2>{name} <span className="m-bot-word">{t("appWord")}</span> {!gone && <PresenceDot presence={HERE} size={18} label={t("presenceOn")} />}</h2>
      </div>
      <p>{t("appDmIntro", { name })}</p>
      {app && <button type="button" className="m-link-button" onClick={() => wantAppTab(app, "about")}><span aria-hidden="true">💡</span> {t("appDmHow", { name })}</button>}
    </div>
  );
  return (
    <div className="m-welcome m-dm-welcome">
      <Avatar name={name} size={72} id={person.id} />
      <h2>{left ? noted(name, t("kindDeactivated")) : name}{person.me && noted("", t("you"))} {left ? null : person.bot ? <span className="m-bot-word">{t("wfWorkflowWord")}</span> : <PresenceMark t={t} id={person.id} size={18} />}</h2>
      {person.me ? (
        <>
          <p><strong>{t("ownSpace")}</strong> {t("ownSpaceIntro")}</p>
          <span className="m-dm-own">
            <button type="button" className="m-outline" onClick={() => broadcast({ type: "edit_profile" })}>{t("ownSpaceEdit")}</button>
            {may("edit_profile_photo") && <button type="button" className="m-outline" onClick={() => broadcast({ type: "choose_photo" })}>{t("ownSpacePhoto")}</button>}
          </span>
        </>
      ) : (
        <>
          <p>{t(person.bot ? "appDmIntro" : "dmIntro", { name: person.bot ? name : `@${name}` })}</p>
          {!person.bot && <button type="button" className="m-outline" onClick={() => people.open?.(person.id)}>{t("viewProfile")}</button>}
        </>
      )}
    </div>
  );
}
