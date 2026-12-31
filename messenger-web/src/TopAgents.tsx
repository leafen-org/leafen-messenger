// The agents in the top bar, each a press from being opened beside what the
// reader is at (the split view): those the workspace pinned for everyone, the
// first installed while it adds them by itself, and those the reader chose —
// with, after them, every agent there is and the window they are chosen in.
import { useContext, useState } from "react";

import { AppMark } from "./apps/AppMark";
import type { AppObject, TopAgents as Chosen } from "./appsWire.generated";
import { FolderWindow } from "./FolderWindows";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { setMyPref, useMyPref } from "./myPrefs";
import { leaveSplit, openInSplit, useSplitAgent } from "./splitView";
import { Under } from "./Under";
import type { Words } from "./words";
import "./topAgents.css";

/** An installed agent and its bot. */
type Agent = AppObject & { bot_user: string };

// The most that stand in the bar, and in a narrower window's (topAgents.css); the rest are among "more".
const MOST = 10, FEW = 5;

/** The installed apps one talks with. */
export const agentsOf = (apps: AppObject[]) => apps.filter((app): app is Agent => Boolean(app.is_installed && app.bot_user && (app.agent || app.assistant)));

/** Which agents the top bar shows, by their apps' IDs, in order: the workspace's first, then the reader's own, but what they put away. */
export function shownOf(top: Chosen, mine: string): string[] {
  const own = top.own ? mine.split(",").filter(Boolean) : [];
  const away = new Set(own.filter((one) => one.startsWith("-")).map((one) => one.slice(1)));
  return [...new Set([...top.pinned, ...top.added.filter((one) => !away.has(one)), ...own.filter((one) => !one.startsWith("-"))])];
}

export function TopAgents({ t }: { t: Words }) {
  const offers = useContext(KitPlaceContext)?.offers;
  const shown = useMyPref("agents_top_bar") !== "false";
  const mine = useMyPref("agents_pinned");
  const opened = useSplitAgent();
  const [open, setOpen] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const top = offers?.top;
  const installed = agentsOf(offers?.apps ?? []);
  const agents = (top?.agents ?? []).map((id) => installed.find((one) => one.id === id)).filter((one) => one !== undefined);
  if (!top || !shown || agents.length === 0) return null;
  const here = shownOf(top, mine).map((id) => agents.find((one) => one.id === id)).filter((one) => one !== undefined).slice(0, MOST);
  const press = (agent: Agent) => (opened?.app === agent.id ? leaveSplit(opened.id)
    : openInSplit({ kind: "place", place: { kind: "dm", id: agent.bot_user, person: { id: agent.bot_user, name: agent.name, bot: true } }, app: agent.id }));
  return (
    <>
      <div className="m-top-agents" role="group" aria-label={t("topAgents")}>
        {here.map((agent) => (
          <button key={agent.id} type="button" className="m-icon-button m-top-agent" aria-label={agent.name} title={agent.name} aria-pressed={opened?.app === agent.id} onClick={() => press(agent)}>
            <AppMark app={agent} size={20} />
          </button>
        ))}
        {(agents.length > Math.min(here.length, FEW) || top.own) && (
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("topAgentsMore")} title={t("topAgentsMore")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
              <I.Robot size={18} />
            </button>
            {open && (
              <Under label={t("topAgentsMore")} onClose={() => setOpen(false)}>{() => <>
                {agents.map((agent) => (
                  <button key={agent.id} type="button" role="menuitem" onClick={() => (setOpen(false), opened?.app === agent.id || press(agent))}><AppMark app={agent} size={20} /> <span>{agent.name}</span></button>
                ))}
                {top.own && <div className="m-menu-line" role="separator" />}
                {top.own && <button type="button" role="menuitem" onClick={() => (setOpen(false), setChoosing(true))}><I.Gear size={18} /> <span>{t("topAgentsManage")}</span></button>}
              </>}</Under>
            )}
          </span>
        )}
      </div>
      {choosing && <ChooseAgents t={t} agents={agents} top={top} mine={mine} onClose={() => setChoosing(false)} />}
    </>
  );
}

/** Which agents the reader has in their top bar: each a tick, but those their workspace pinned. */
function ChooseAgents({ t, agents, top, mine, onClose }: { t: Words; agents: Agent[]; top: Chosen; mine: string; onClose: () => void }) {
  const [picked, setPicked] = useState(() => shownOf(top, mine));
  const toggle = (id: string) => setPicked(picked.includes(id) ? picked.filter((one) => one !== id) : [...picked, id]);
  // Kept as what differs from the workspace's: an agent it adds later comes to those who chose, too.
  const save = () => setMyPref("agents_pinned", [
    ...picked.filter((one) => !top.pinned.includes(one) && !top.added.includes(one)),
    ...top.added.filter((one) => !top.pinned.includes(one) && !picked.includes(one)).map((one) => `-${one}`),
  ].join(","));
  return (
    <FolderWindow t={t} title={t("topAgents")} yes={t("save")} ready onClose={onClose} onSave={save}>
      <p className="m-field-help">{t("topAgentsHelp")}</p>
      <div className="m-top-agents-all">
        {agents.map((agent) => {
          const pinned = top.pinned.includes(agent.id);
          return (
            <label key={agent.id}>
              <input type="checkbox" checked={pinned || picked.includes(agent.id)} disabled={pinned} onChange={() => toggle(agent.id)} />
              <AppMark app={agent} size={24} />
              <span>{agent.name}{pinned && <small className="m-dim">{t("topAgentPinned")}</small>}</span>
            </label>
          );
        })}
      </div>
    </FolderWindow>
  );
}
