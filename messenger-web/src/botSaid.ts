// The words of a line the messenger's own bot writes — messages moved as people
// were added to a direct message, a channel's reminder set or come — in the
// reader's language, wherever a message is read as words alone: a list of
// conversations, what a search found, a screen reader, a copy. The words the
// server keeps of it, in English or its setter's language, are for apps.
import { movedOf, movedWords, type Moved } from "./MovedLine";
import { reminderOf, reminderWords, type ReminderSaid } from "./ReminderLine";
import { MESSENGER } from "./ui";
import { words } from "./words";

/** A message as the server writes it, or as the screens hold it (raw.ts), what it tells already read. */
export type BotLine = { user?: string; subtype?: string; ts?: string; metadata?: unknown; moved?: Moved; reminder?: ReminderSaid };

/** What the bot's line tells of messages moved, or of a channel's reminder: none of a message of anyone else's, whatever it carries. */
export function botLineOf(raw: BotLine): Pick<BotLine, "moved" | "reminder"> {
  const own = raw.user === MESSENGER;
  return { moved: own ? movedOf(raw.metadata) : undefined, reminder: own || raw.subtype === "reminder_add" ? reminderOf(raw.metadata) : undefined };
}

/** The line's words; undefined for any other message. */
export function botSaid(message: BotLine, names: Record<string, string>): string | undefined {
  const { moved, reminder } = message.moved || message.reminder ? message : botLineOf(message);
  if (moved) return movedWords(words(), moved, names);
  return reminder && reminderWords(words(), reminder, new Date(Number(message.ts ?? 0) * 1000));
}
