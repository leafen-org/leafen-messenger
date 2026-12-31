// What a message no person wrote is by, beside its writer's name: a workflow,
// one here by its ID and one brought over by what its bot was where it came
// from, or an app.
import { useContext } from "react";

import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function BotWord({ t, bot, user }: { t: Words; bot?: string; user?: string }) {
  const { users } = useContext(PeopleContext);
  return <span className="m-bot-word">{t(bot?.startsWith("Wf") || users[user ?? ""]?.is_workflow_bot ? "wfWorkflowWord" : "appWord")}</span>;
}
