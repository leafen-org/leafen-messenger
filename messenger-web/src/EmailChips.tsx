// The addresses people are invited by: each a chip with the paper plane it goes
// by, made as a comma, a space or Enter ends one and at once for pasted ones;
// taken out by the chips' keys (chipPick.ts). Before them stand those picked
// from the server's accounts who have no address (ServerAccounts.tsx), by name.
// The invite window has it, and the step after a new workspace is named.
import type { KeyboardEvent } from "react";

import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { takesValues, typedValues, valuesSoFar } from "@leafen/shared-web/typedValues";

import { useChipPick } from "./chipPick";
import * as I from "./icons";
import type { InviteAccount } from "./invitesWire.generated";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** Addresses written in words, each apart. */
export function splitAddresses(words: string): string[] {
  return typedValues(words, "spaces", "semicolons");
}

export function EmailChips(props: {
  t: Words;
  chips: string[];
  accounts: InviteAccount[];
  // What is being typed, not yet a chip.
  typing: string;
  onChips: (chips: string[]) => void;
  onAccounts: (accounts: InviteAccount[]) => void;
  onTyping: (words: string) => void;
  placeholder: string;
  autoFocus?: boolean;
}) {
  const { t, chips, accounts, typing } = props;
  const type = (words: string) => {
    const { ended, typing: last } = valuesSoFar(words, "spaces", "semicolons");
    if (ended.length) props.onChips([...chips, ...ended.filter((one, at) => !chips.includes(one) && ended.indexOf(one) === at)]);
    props.onTyping(last);
  };
  const keys = useChipPick(accounts.length + chips.length, (at) => (at < accounts.length
    ? props.onAccounts(accounts.filter((_, other) => other !== at)) : props.onChips(chips.filter((_, other) => other !== at - accounts.length))));
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (keys.keys(event) || imeComposing(event)) return;
    if (fieldEnter(event) && typing.trim()) (event.preventDefault(), type(`${typing},`));
  };
  return (
    <span className="m-name-field m-chip-field m-invite-emails">
      {accounts.map((one, at) => (
        <span key={one.id} className="m-chip" {...keys.chip(at)}>
          {one.image ? <img className="m-avatar m-avatar-photo" src={one.image} alt="" style={{ width: 20, height: 20 }} aria-hidden="true" /> : <Avatar name={one.name} size={20} />}
          {one.name}
          <button type="button" aria-label={t("close")} onClick={() => props.onAccounts(accounts.filter((other) => other !== one))}><I.Close size={14} /></button>
        </span>
      ))}
      {chips.map((one, at) => (
        <span key={one} className="m-chip" {...keys.chip(accounts.length + at)}>
          <I.Send size={14} />
          {one}
          <button type="button" aria-label={t("close")} onClick={() => props.onChips(chips.filter((other) => other !== one))}><I.Close size={14} /></button>
        </span>
      ))}
      <input
        autoFocus={props.autoFocus}
        value={typing}
        aria-label={t("emailAddresses")}
        placeholder={accounts.length + chips.length === 0 ? props.placeholder : ""}
        {...takesValues(type, props.onTyping)}
        {...keys.words}
        onKeyDown={onKey}
      />
    </span>
  );
}
