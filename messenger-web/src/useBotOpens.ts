// What the name and the picture an app or a workflow writes a message under
// open: an app's card, as a mention of it does (AppCard.tsx), a workflow's
// details beside the conversation (WorkflowPane.tsx). One the reader has
// nothing of — of another organization, or of an app gone before its bot was
// known here — opens nothing, and is words alone.
import { useContext } from "react";

import { broadcast } from "./liveBus";
import { PeopleContext } from "./usePeople";

/** Opens it at what was pressed; none where there is nothing to open. */
export function useBotOpens(bot?: string, user?: string): ((pressed: Element) => void) | undefined {
  const people = useContext(PeopleContext);
  const writer = people.users[user ?? ""];
  if (!bot || !people.open || writer?.is_external) return undefined;
  if (bot.startsWith("Wf")) return () => broadcast({ type: "open_workflow_details", workflow: bot });
  if (!writer?.profile?.api_app_id || writer.deleted) return undefined;
  return (pressed) => broadcast({ type: "open_card", user: writer.id, anchor: pressed.getBoundingClientRect() });
}
