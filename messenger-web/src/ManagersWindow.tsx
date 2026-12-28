// Who manages a channel, a window from its details (채널 매니저 › 편집): how many
// they are, one of them to find, each taken off the list from its own line, and
// adding others (ManagersAdd.tsx). A channel with none opens adding them at once.
import { useState } from "react";

import { AT, channelText, ChannelWords, useChannelLocked } from "./channelMark";
import { Over } from "./Confirm";
import * as I from "./icons";
import { MemberRow } from "./MemberRow";
import type { Choice } from "./PeoplePicker";
import type { Words } from "./words";

export function ManagersWindow(props: { t: Words; channel: { id: string; name: string }; managers: Choice[]; me: string; onClose: () => void; onAdd: () => void; onRemove: (id: string) => void }) {
  const { t, managers } = props;
  const [query, setQuery] = useState("");
  const locked = useChannelLocked(props.channel.id), named = t("managersOf", { channel: `# ${AT}` });
  const wanted = query.trim().toLowerCase();
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-channel-rules" role="dialog" aria-label={channelText(named, props.channel.name, locked)} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2><ChannelWords said={named} name={props.channel.name} locked={locked} size={18} /></h2>
          <button type="button" className="m-icon-button" data-tab-last="" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-managers-band">
          <strong>{t("adminChManagersCount", { count: managers.length })}</strong>
          <button type="button" className="m-plain m-small" onClick={props.onAdd}>{t("add")}</button>
        </div>
        <label className="m-directory-field">
          <I.Search size={16} />
          <input value={query} placeholder={t("findMembers")} aria-label={t("findMembers")} onChange={(event) => setQuery(event.target.value)} />
        </label>
        <div className="m-managers-list">
          {managers.length === 0 && <p className="m-dim">{t("noManagers")}</p>}
          {managers.filter((one) => one.name.toLowerCase().includes(wanted)).map((one) => (
            <MemberRow key={one.id} t={t} id={one.id} name={one.name} me={props.me}>
              <span className="m-member-end">
                <button type="button" className="m-link-button" aria-label={t("removeOne", { name: one.name })} onClick={() => props.onRemove(one.id)}>{t("remove")}</button>
              </span>
            </MemberRow>
          ))}
        </div>
      </div>
    </Over>
  );
}
