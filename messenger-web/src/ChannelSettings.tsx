// A channel's details' Settings tab: its name to edit, its members' names to
// copy, making it private or public (ChannelPrivacy.tsx) and archiving it for
// everyone (each asked first, with what it means), who may post there and begin
// a huddle, what its members do themselves (ChannelActs.tsx), its message history (as the workspace lets the reader), the
// organizations of other servers it is shared with — or, shared with none,
// adding people of other organizations by their email or sharing it with them
// by a link anyone may take for 14 days (ShareLink.tsx) —, who changes its tabs
// and whether the reader is told of someone mentioned who isn't there
// (ChannelHabits.tsx), and deleting it.
import { useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { ArchiveAsk } from "./ArchiveAsk";
import type { Info } from "./ChannelEdit";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { SuggestRow, TabsRow } from "./ChannelHabits";
import { AutomatedRow, GuestActsRow, MemberActsRow } from "./ChannelActs";
import { GuestAccess } from "./GuestAccess";
import { AT, ChannelWords } from "./channelMark";
import { ChannelOrganizations } from "./ChannelOrganizations";
import { DeleteChannel, HuddleRow, PostingRow } from "./ChannelPermissions";
import { ChannelPrivacy } from "./ChannelPrivacy";
import { useChannelMay } from "./accountMay";
import { acts, useChannelRules } from "./channelRules";
import { whyWords } from "./FailedLine";
import { useCopied } from "./copy";
import { CopyEmails } from "./GroupSettings";
import { inOrder } from "./MenuParts";
import { RULES, SETTINGS } from "./menuOrder";
import { MessageHistory } from "./MessageHistory";
import * as I from "./icons";
import type { Choice } from "./PeoplePicker";
import { ShareLinkWindow } from "./ShareLink";
import type { Words } from "./words";

export function ChannelSettings(props: {
  t: Words;
  channel: Pick<Info, "id" | "name" | "is_general" | "is_private" | "is_archived" | "is_frozen" | "is_archived_by_host" | "connected_team_ids" | "conversation_host_id" | "context_team_id"
    | "can_change_privacy">;
  language: string;
  workspace: string;
  memberNames: string[];
  memberIds: string[];
  // Its people, for who may post; whether the reader sets its rules, and
  // whether they look after the workspace.
  people: Choice[];
  manages: boolean;
  admin: boolean;
  // Whether the organization has several workspaces.
  grid: boolean;
  // Whether this channel is in more than one of them.
  several: boolean;
  onRename: () => void;
  onArchived: () => void;
  // Brought back: its details close, the channel itself before the reader.
  onBack: () => void;
  onPrivate: () => void;
  // The add people window, where people of other organizations are invited.
  onAddPeople: () => void;
}) {
  const { t, channel } = props;
  // A guest closes and archives no channel, a frontline member
  // neither, nor brings another organization in (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const changes = !guest && !frontline;
  const [asking, setAsking] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [sharing, setSharing] = useState(false);
  const rules = useChannelRules(channel.id);
  const archives = changes && acts(rules, "can_archive");
  const may = useChannelMay();
  // Copying the members' names, said for a moment when it copied.
  const copied = useCopied();
  const [failed, setFailed] = useState("");
  const remove = async () => {
    setDeleting(false);
    const answer = await callMethod("admin.conversations.delete", { channel_id: channel.id });
    if (answer.ok) props.onArchived();
    else setFailed(whyWords(t, answer.error));
  };
  // An archived channel's tab: bringing it back (not a copy its keeper archived, nor a frozen one), and deleting it.
  if (channel.is_archived) {
    return (
      <>
        <div className="m-card m-settings-list">
          {may("unarchive_channel") && !channel.is_frozen && !channel.is_archived_by_host && (
            <button type="button" className="m-settings-row" onClick={() => void act("conversations.unarchive", { channel: channel.id }).then((went) => went && props.onBack())}>
              <I.Archive size={18} />
              {t("unarchiveThis")}
            </button>
          )}
          {props.admin && (
            <button type="button" className="m-settings-row m-danger-link" onClick={() => setDeleting(true)}>
              <I.Trash size={18} />
              {t("deleteChannel")}
            </button>
          )}
        </div>
        {deleting && <DeleteChannel t={t} onClose={() => setDeleting(false)} onArchive={() => setDeleting(false)} onYes={() => void remove()} />}
        {failed && <p className="m-field-error" role="alert">{failed}</p>}
      </>
    );
  }
  return (
    <>
      {inOrder(SETTINGS, {
        name: (
          <div className="m-card">
            <div className="m-card-row">
              <div>
                <strong>{t("channelNameCard")}</strong>
                <p><ChannelWords said={`# ${AT}`} name={channel.name} locked={channel.is_private} size={15} /></p>
              </div>
              {rules.mayRename && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("channelNameCard") })} onClick={props.onRename}>{t("edit")}</button>}
            </div>
          </div>
        ),
        rules: (
          <div className="m-card">
            {inOrder(RULES, {
              posting: <PostingRow t={t} language={props.language} channel={channel.id} rules={rules} manages={props.manages} people={props.people} />,
              guests: props.grid && <GuestAccess t={t} channel={channel} allowed={rules.prefs.guest_access?.enabled !== false} manages={props.manages} />,
              automated: props.grid && <AutomatedRow t={t} channel={channel} rules={rules} manages={props.manages} />,
              members: props.grid && <MemberActsRow t={t} channel={channel} rules={rules} manages={props.manages} several={props.several} />,
              guestActs: props.grid && <GuestActsRow t={t} channel={channel} rules={rules} manages={props.manages} several={props.several} />,
              tabs: <TabsRow t={t} channel={channel.id} rules={rules} manages={props.manages} />,
              huddle: <HuddleRow t={t} channel={channel.id} rules={rules} manages={props.manages} />,
              suggest: mayAddAndLeave(guest, channel, frontline) && <SuggestRow t={t} channel={channel.id} />,
            })}
          </div>
        ),
        // Read again once one is removed, as after making it private.
        organizations: <ChannelOrganizations t={t} channel={channel} admin={props.admin} workspace={props.workspace} onRemoved={props.onPrivate} onAllowed={props.onPrivate} />,
        // Working with other organizations, on a channel shared with none (and open).
        connect: changes && acts(rules, "can_invite_external") && !channel.is_general && !channel.connected_team_ids?.length && !channel.conversation_host_id && (
          <div className="m-card">
            <div className="m-card-row">
              <div>
                <strong>{t("adminConnect")}</strong>
                <p>{t("connectCardHelp")}</p>
                <div className="m-card-buttons">
                  <button type="button" className="m-plain m-small" onClick={props.onAddPeople}><I.PersonPlus size={14} /> {t("addPeople")}</button>
                  <button type="button" className="m-plain m-small" onClick={() => setSharing(true)}><I.LinkIcon size={14} /> {t("shareLink")}</button>
                </div>
              </div>
            </div>
          </div>
        ),
        history: <MessageHistory t={t} channel={channel.id} />,
        copies: (
          <div className="m-card m-settings-list m-settings-strong">
            <button type="button" className="m-settings-row" onClick={() => void copied.copy("names", props.memberNames.join(", "))}>
              {t("copyMemberNames")}
              {copied.said === "names" && <span className="m-copied-note">{t("copied")}</span>}
            </button>
            <CopyEmails t={t} ids={props.memberIds} copied={copied} />
          </div>
        ),
        // Making it private or public, archiving and deleting it: a card of their own.
        away: !channel.is_general && (archives || props.admin || ChannelPrivacy.shows(channel)) && (
          <div className="m-card m-settings-list m-settings-strong">
            <ChannelPrivacy t={t} channel={channel} workspace={props.workspace} onChanged={props.onPrivate} onFailed={setFailed} />
            {archives && (
              <button type="button" className="m-settings-row m-danger-link" onClick={() => setAsking(true)}>
                <I.Archive size={18} />
                {t(channel.conversation_host_id ? "archiveForOurs" : "archiveForEveryone")}
              </button>
            )}
            {props.admin && (
              <button type="button" className="m-settings-row m-danger-link" onClick={() => setDeleting(true)}>
                <I.Trash size={18} />
                {t("deleteChannel")}
              </button>
            )}
          </div>
        ),
      })}
      {sharing && <ShareLinkWindow t={t} channel={channel} onClose={() => setSharing(false)} />}
      {deleting && (
        <DeleteChannel
          t={t}
          onClose={() => setDeleting(false)}
          onArchive={archives ? () => (setDeleting(false), setAsking(true)) : undefined}
          onYes={() => void remove()}
        />
      )}
      {failed && <p className="m-field-error" role="alert">{failed}</p>}
      {asking && <ArchiveAsk t={t} channel={channel.id} onClose={() => setAsking(false)} onArchived={props.onArchived} onRefused={(why) => setFailed(whyWords(t, why))} />}
    </>
  );
}
