// An agent's Messages tab, as Slack's agent_view: what it says of itself,
// what to ask it — a press sends it — and what it does; opening it tells
// the agent the conversation its person came from or, open beside the
// conversations, the one they are at, and each they go on to.
import { useEffect, useRef } from "react";

import { callMethod } from "../api";
import { cameFrom, useOpenNow } from "../placeTrail";
import type { Words } from "../words";
import type { AppInfo } from "./AppHome";
import { SCREEN } from "./screen";

export function AgentIntro({ t, info, beside, onAsk }: { t: Words; info: AppInfo; beside?: boolean; onAsk: (words: string) => void }) {
  const agent = info.agent;
  const at = useOpenNow(), told = useRef("");
  useEffect(() => {
    if (!agent) return;
    const from = beside ? at : cameFrom();
    told.current = from;
    void callMethod("apps.home.open", { app_id: info.id, tab: "messages", screen: SCREEN, ...(from ? { context_channel_id: from } : {}) }).then(() => undefined);
  }, [info.id]);
  useEffect(() => {
    if (!agent || !beside || told.current === at) return;
    told.current = at;
    void callMethod("apps.context.set", { app_id: info.id, context_channel_id: at }).then(() => undefined);
  }, [info.id, beside, at]);
  if (!agent) return null;
  return (
    <div className="m-agent-intro">
      {agent.description && <p>{agent.description}</p>}
      {agent.suggested_prompts.length > 0 && (
        <div className="m-talk-offers" role="group" aria-label={t("agentPrompts")}>
          {agent.suggested_prompts.map((one) => (
            <button key={one.title} type="button" onClick={() => onAsk(one.message)}>{one.title}</button>
          ))}
        </div>
      )}
      {agent.actions.length > 0 && (
        <ul className="m-agent-actions" aria-label={t("agentActions")}>
          {agent.actions.map((one) => <li key={one.name}><strong>{one.name}</strong>{one.description && <span> — {one.description}</span>}</li>)}
        </ul>
      )}
    </div>
  );
}
