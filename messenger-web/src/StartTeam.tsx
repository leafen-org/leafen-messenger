// The step after a new workspace is named: "이메일로 팀원 추가" — the addresses
// of people to invite as members, as the invite window takes them (EmailChips)
// and from this server's accounts (ServerAccounts.tsx), its invite link copied,
// or the step skipped. Invitations this server has no mail for come back as links
// to hand over, as in the invite window, before the workspace opens. A link
// copied on a server only its computer or its network opens says who can open it
// (shared-web serverFacts.ts).
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { readServerFacts, reachSaid } from "@leafen/shared-web/serverFacts";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { callMethod } from "./api";
import { EmailChips, splitAddresses } from "./EmailChips";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { HandOver, type Sent } from "./InviteDialog";
import { invitesSaid, RefusedInvites, stillOut } from "./InviteOutcome";
import type { InviteAccount } from "./invitesWire.generated";
import { ServerAccounts } from "./ServerAccounts";
import { sentences, type Words } from "./words";

export function AddTeammates({ t, domain, onDone }: { t: Words; domain: string; onDone: () => void }) {
  const [chips, setChips] = useState<string[]>([]);
  const [accounts, setAccounts] = useState<InviteAccount[]>([]);
  const [typing, setTyping] = useState("");
  const [going, setGoing] = useState(false);
  // What is said under the buttons: the link copied, or why something wasn't done.
  const [note, setNote] = useState("");
  const [refused, setRefused] = useState<Sent[]>([]);
  const [links, setLinks] = useState<Sent[]>([]);
  const [fromServer, setFromServer] = useState(false);
  const addresses = [...chips, ...splitAddresses(typing)];
  // What was said of those before goes as they change.
  const anew = () => (setRefused([]), setNote(""));
  const send = async () => {
    setGoing(true);
    setNote("");
    const answer = await callMethod("users.invites.send", { emails: addresses.join(","), accounts: accounts.map((one) => one.id).join(","), message: "", type: "member", channel_ids: "" });
    setGoing(false);
    if (!answer.ok) return setNote(whyWords(t, answer.error));
    const sent = answer.invites;
    const byHand = sent.filter((one) => one.link);
    const left = sent.filter((one) => !one.ok);
    if (left.length === 0 && byHand.length === 0) return onDone();
    // What wasn't invited stays to be looked at.
    setRefused(left);
    setNote(invitesSaid(t, sent.filter((one) => one.added)));
    if (byHand.length > 0) return setLinks(byHand);
    setChips(left.filter((one) => !one.account).map((one) => one.email));
    setAccounts(stillOut(accounts, left));
    setTyping("");
  };
  const [copying, setCopying] = useState(false);
  const copyLink = async () => {
    setNote("");
    setCopying(true);
    const answer = await callMethod("users.invites.link");
    setCopying(false);
    if (!answer.ok) return setNote(whyWords(t, answer.error));
    const address = answer.link ? `${linkOrigin()}${String(answer.link)}` : "";
    if (!address || !(await copyText(address))) return;
    const facts = await readServerFacts();
    const reach = facts && reachSaid(facts.reach);
    setNote(sentences(t, [t("linkCopied"), reach && reach.line]));
  };
  return (
    <div className="m-start">
      <div className="m-start-card m-start-team" role="form" aria-label={t("addTeammatesTitle")}>
        <h1>{t("addTeammatesTitle")}</h1>
        {links.length > 0 ? (
          <>
            <RefusedInvites t={t} refused={refused} accounts={accounts} />
            <HandOver t={t} links={links} onClose={onDone} doneWord={t("next")} />
          </>
        ) : (
          <>
            <EmailChips t={t} chips={chips} accounts={accounts} typing={typing} autoFocus placeholder={t("inviteEmailsExample", { domain: domain || "example.com" })}
              onChips={(next) => (anew(), setChips(next))} onAccounts={(next) => (anew(), setAccounts(next))} onTyping={(words) => (anew(), setTyping(words))} />
            <RefusedInvites t={t} refused={refused} accounts={accounts} />
            <div className="m-start-buttons">
              <button type="button" className="m-primary" disabled={addresses.length + accounts.length === 0 || going} aria-busy={going} onClick={() => void send()}>{t("next")}</button>
              <button type="button" className="m-outline" onClick={() => setFromServer(true)}><I.People size={16} /> {t("inviteFromServer")}</button>
              <button type="button" className="m-outline" disabled={copying} aria-busy={copying} onClick={() => void copyLink()}><I.LinkIcon size={16} /> {t("copyInviteLink")}</button>
            </div>
            <button type="button" className="m-link-button m-start-skip" onClick={onDone}>{t("skipThisStep")}</button>
          </>
        )}
        {note && <p className="m-start-note" role="status">{note}</p>}
      </div>
      {fromServer && (
        <ServerAccounts t={t} taken={addresses} accounts={accounts} onClose={() => setFromServer(false)}
          onPick={(picked, people) =>
            (anew(), setChips([...chips, ...picked.filter((one) => !chips.includes(one))]), setAccounts([...accounts, ...people]), setFromServer(false))} />
      )}
    </div>
  );
}
