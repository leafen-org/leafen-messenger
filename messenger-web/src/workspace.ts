// What the messenger reads of its workspace on opening and when it changes:
// its people's names, the conversations the reader sees, and what waits
// unread in them.
import { readMyPrefs } from "./myPrefs";
import { callMethod } from "./api";
import type { ClientCountsAnswer } from "./clientWire.generated";
import { readEvery } from "./every";
import { keepBots } from "./botPeople";
import { channelChanges } from "./channelChanges";
import { marksTold } from "./leftMarks";
import { keepOutsiders } from "./outsiders";
import { loadSkinTone } from "./emoji";
import { peopleChanges } from "./peopleChanges";
import { keepMentionNames, shownName } from "./quick";
import type { Counts, RawChannel } from "./raw";
import type { Counted } from "./unreadCounts";
import { readPeople } from "./readPeople";
import type { UserObject } from "./usersWire.generated";
import { keepRules } from "./workspaceRules";

/** Who is no one to pick or talk to: those who left, and the bots. */
export type Gone = Map<string, "left" | "bot">;

// The page's first reading takes the preferences its screens asked for as it opened.
let first = true;

// Null when any of it couldn't be read: a failure is never an empty workspace. home is the reader's own.
export async function readWorkspace(home: string): Promise<{
  // Everyone in it, the bots and those of other organizations met there too.
  people: UserObject[];
  names: Record<string, string>;
  gone: Gone;
  channels: RawChannel[];
  counted: Counted;
} | null> {
  const mine = readMyPrefs(first);
  first = false;
  void mine.then((came) => void (came && loadSkinTone()));
  await marksTold();
  const reading = channelChanges.begin(), who = peopleChanges.begin();
  const [users, conversations, counts, prefs] = await Promise.all([
    readPeople(),
    // Archived channels too: one opened from the channel browser is shown as
    // archived; the sidebar leaves them out but for the one open.
    readEvery<RawChannel>("conversations.list", "channels", { types: "public_channel,private_channel,im,mpim" }),
    callMethod("client.counts"),
    // What each of the reader's workspaces sets (workspaceRules.ts): how names show, before they are written.
    callMethod("team.prefs.get", { every: "true" }),
    // …and the reader's own choice of them (myPrefs.ts keeps it).
    mine,
  ]);
  if (prefs.ok) keepRules(prefs, home);
  if (!users.ok || !conversations.ok || !counts.ok) return (reading.end([]), who.end([]), null);
  // One renamed, starred, archived, made or gone while the list was on its way is so still.
  const channels = reading.end(conversations.items);
  // …as is one of the people renamed, deactivated or come meanwhile.
  const people = who.end(users.items);
  // Every name, a departed person's too, for the messages they left; who
  // has left (deleted) or is a bot is no one to pick or talk to.
  const names: Record<string, string> = {};
  const gone: Gone = new Map();
  keepMentionNames(people);
  keepOutsiders(people);
  keepBots(people);
  for (const user of people) {
    names[user.id] = shownName(user);
    if (user.deleted || user.is_bot) gone.set(user.id, user.is_bot ? "bot" : "left");
  }
  return { people, names, gone, channels, counted: countsOf(counts) };
}

// What waits unread in each conversation, and what calls on the reader there.
function countsOf(counts: ClientCountsAnswer): Counted {
  const waiting: Counts = {};
  const calling: Counts = {};
  const latest: Counted["latest"] = {};
  for (const count of [...(counts.channels ?? []), ...(counts.ims ?? []), ...(counts.mpims ?? [])]) {
    waiting[count.id] = count.unread_count;
    calling[count.id] = count.mention_count;
    latest[count.id] = count.latest;
  }
  return { waiting, calling, latest };
}

/** The counts alone, null when they couldn't be read. */
export async function readCounts(): Promise<Counted | null> {
  await marksTold();
  const counts = await callMethod("client.counts");
  return counts.ok ? countsOf(counts) : null;
}
