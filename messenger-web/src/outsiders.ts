// Who of the people read is of another organization, met in a shared
// channel: known as people are read (the workspace, one met since), so the
// sidebar lists one only with a direct message of theirs— never everyone of
// another organization.
const outside = new Set<string>();

/** Keeps who of some people read is of another organization. */
export function keepOutsiders(people: { id: string; is_external?: boolean }[]) {
  for (const one of people) {
    if (one.is_external) outside.add(one.id);
    else outside.delete(one.id);
  }
}

export function isOutsider(id: string): boolean {
  return outside.has(id);
}

/** Whether another organization alone says that someone is in a channel, and what they may do there: one of another
 * organization, in a channel another keeps. */
export function theirsToSay(channel: { conversation_host_id?: string }, id: string): boolean {
  return Boolean(channel.conversation_host_id) && isOutsider(id);
}
