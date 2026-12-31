// The lines the messenger writes in a conversation that are nothing to read:
// who came and went, its topic, its description and who posts there changed, a
// canvas of it updated. They wait unread for nobody, as the server counts
// (store/read.go quietLines); a new name is news to everyone in it.
const QUIET = new Set(["channel_join", "channel_leave", "channel_topic", "channel_purpose", "channel_posting_permissions", "canvas_update"]);

/** Whether a message is news to someone: neither their own, whoever sent it for them, nor a quiet line, nor one said to
 * them alone, which waits unread nowhere. */
export const isNews = (one: { user?: unknown; subtype?: string; ephemeral?: boolean }, me: string | undefined): boolean =>
  one.user !== me && !one.ephemeral && !QUIET.has(one.subtype ?? "");

// What a person sends is told live as one of these kinds: with files as file_share, though it is kept, and read later, as a plain one.
const SENT = new Set(["", "file_share", "me_message", "thread_broadcast"]);

/** Whether a message of a kind (its subtype) is someone's own words — with files, as an action, a thread's reply told to the channel too —, not a line the messenger wrote of what they did. */
export const isSent = (subtype: unknown): boolean => SENT.has(String(subtype ?? ""));
