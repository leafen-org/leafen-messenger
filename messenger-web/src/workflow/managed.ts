// The workflows the reader manages, by their IDs, a message's writer among them: what one posted is its managers' to
// change and delete (messageRights.ts). Kept from the last list of workflows read (useSlash.ts).
import { useSyncExternalStore } from "react";

import type { WorkflowObject } from "../workflowsWire.generated";

let managed = new Set<string>();
const drawn = new Set<() => void>();
const hear = (look: () => void) => (drawn.add(look), () => void drawn.delete(look));

export function noteManaged(workflows: Pick<WorkflowObject, "id" | "can_manage">[]) {
  managed = new Set(workflows.filter((one) => one.can_manage).map((one) => one.id));
  drawn.forEach((look) => look());
}

/** Whether the reader manages the workflow that posted something. */
export const useManagesWorkflow = (id: string): boolean => useSyncExternalStore(hear, () => managed.has(id));
