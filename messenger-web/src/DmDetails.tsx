// A direct message's details (its header's name): the person's photo and name,
// the buttons under them, and 정보 — its topic, their local time and email,
// their full profile, adding people (a group direct message of them all) and
// its ID to copy; 설정 — its message history, when the workspace lets its
// people set it. Emailing the conversation is left out (no mail comes into the
// messenger).
import { useContext, useEffect, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { readConversation } from "./channelChanges";
import { Over } from "./Confirm";
import { useCopied } from "./copy";
import { DetailsId, EditRow } from "./DetailsRow";
import { DirectAddPeople } from "./DirectAddPeople";
import type { Person } from "./Frame";
import { TopicDialog } from "./GroupDetails";
import { useGuest } from "./guest";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MessageHistory } from "./MessageHistory";
import { SlackText } from "./mrkdwn";
import { zoneKnown } from "./outsiderNow";
import { TabsManager } from "./TabsManager";
import { Avatar } from "./ui";
import { usePersonIn } from "./personIn";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { ReadFailed } from "./FailedLine";

type Tab = "about" | "tabs" | "settings";

export function DmDetails(props: {
  t: Words;
  language: string;
  id: string;
  person: Person;
  everyone: { id: string; name: string }[];
  names: Record<string, string>;
  me: string;
  // The group direct messages the reader has, to open the one made by adding people.
  groups: string[];
  buttons?: ReactNode;
  // Where it opens: its tabs from the tab row's "탭 편집".
  tab?: Tab;
  onClose: () => void;
}) {
  const { t, person } = props;
  // A direct message is of no workspace: what each of theirs shows.
  const user = usePersonIn(useContext(PeopleContext).users[person.id] ?? { id: person.id });
  const [tab, setTab] = useState<Tab>(props.tab ?? "about");
  const [topic, setTopic] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [adding, setAdding] = useState(false);
  // A guest sets no topic, and a guest of one channel makes no group of it (guest.ts).
  const guest = useGuest();
  const [settable, setSettable] = useState(false);
  // A group direct message just made, opened once the sidebar has it.
  const [made, setMade] = useState("");
  const copied = useCopied();
  const [readWhy, setReadWhy] = useState("");
  const load = () =>
    void readConversation(props.id).then((answer) => {
      setReadWhy(answer.ok ? "" : answer.error);
      if (answer.ok) setTopic(answer.channel.topic?.value ?? "");
    });
  useEffect(() => {
    load();
    void callMethod("conversations.retention.info", { channel: props.id }).then((answer) => setSettable(answer.ok && answer.can_edit === true));
  }, [props.id]);
  useEffect(() => {
    if (made && props.groups.includes(made)) {
      broadcast({ type: "open_message", channel: made });
      props.onClose();
    }
  }, [made, props.groups]);
  let time = "";
  try {
    time = new Intl.DateTimeFormat(props.language, { ...clockShape(), timeZone: user.tz || undefined }).format(new Date());
  } catch {
    time = new Intl.DateTimeFormat(props.language, clockShape()).format(new Date());
  }
  const email = user.profile?.email;
  return (
    <>
      <Over onClose={props.onClose}>
        <div className="m-modal m-details" role="dialog" aria-label={person.name} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head m-dm-details-head">
            <div className="m-dm-details-who">
              <Avatar name={person.name} size={72} id={person.id} />
              <h2>{person.name}</h2>
            </div>
            <button type="button" className="m-icon-button" data-tab-last="" aria-label={t("close")} onClick={props.onClose}>
              <I.Close size={18} />
            </button>
          </div>
          {props.buttons}
          <div className="m-tabs m-details-tabs" role="tablist">
            <button type="button" role="tab" aria-selected={tab === "about"} className="m-tab" onClick={() => setTab("about")}>{t("about")}</button>
            <button type="button" role="tab" aria-selected={tab === "tabs"} className="m-tab" onClick={() => setTab("tabs")}>{t("tabsTab")}</button>
            {settable && <button type="button" role="tab" aria-selected={tab === "settings"} className="m-tab" onClick={() => setTab("settings")}>{t("settingsTab")}</button>}
          </div>
          <div key={tab} className="m-details-body">
            {tab === "tabs" ? (
              <TabsManager t={t} channel={props.id} names={props.names} where={person.name} ruled={false} onClose={props.onClose} />
            ) : tab === "settings" ? (
              <MessageHistory t={t} channel={props.id} />
            ) : (
              <>
                <div className="m-card">
                  <EditRow t={t} label={t("editOf", { what: t("topic") })} onEdit={topic !== null && !guest && (() => setEditing(true))}>
                    <strong>{t("topic")}</strong>
                    {readWhy ? <ReadFailed t={t} why={readWhy} words={t("detailsFailed")} onRetry={load} />
                      : topic ? <p><bdi><SlackText text={topic} names={props.names} me={props.me} /></bdi></p>
                      : <p className="m-dim">{topic === null ? "…" : t("addTopic")}</p>}
                  </EditRow>
                </div>
                <div className="m-card m-dm-details-contact">
                  {zoneKnown(user) && <p><I.Clock size={18} /> {t("dmLocalTime", { time })}</p>}
                  {email && <p><I.Envelope size={18} /> <a href={`mailto:${email}`}>{email}</a></p>}
                  <button type="button" className="m-link-button" onClick={() => (props.onClose(), broadcast({ type: "open_profile", user: person.id }))}>
                    {t("viewFullProfile")}
                  </button>
                </div>
                {guest !== "one" && !person.me && (
                  <button type="button" className="m-card m-dm-details-add" onClick={() => setAdding(true)}>
                    <I.PersonPlus size={18} />
                    {t("dmAddPeople")}
                  </button>
                )}
                <DetailsId t={t} id={props.id} copied={copied} />
              </>
            )}
          </div>
        </div>
      </Over>
      {editing && (
        <TopicDialog t={t} id={props.id} topic={topic ?? ""} onClose={() => setEditing(false)} onDrawn={setTopic} />
      )}
      {adding && (
        <DirectAddPeople t={t} language={props.language} id={props.id} members={[props.me, person.id]} people={props.everyone} names={props.names} me={props.me}
          onClose={() => setAdding(false)} onAdded={(group) => (setAdding(false), setMade(group))} />
      )}
    </>
  );
}
