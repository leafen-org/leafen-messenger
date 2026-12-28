// A canvas, a list or any other file at a conversation's top — a tab, a line of a folder —:
// whether standing there would share it with the conversation's people, asked
// first (useTabAdding.tsx, FolderFilePick.tsx), and whether they have it by a
// tab alone, asked as the tab goes (useTabRemove.tsx).
import { callMethod } from "./api";
import type { GivenChannel, GivenUser } from "./listsWire.generated";

/** A canvas or a list, by its ID; and any file. */
export type GivenPut = { kind: "canvas" | "list"; id: string };
export type Put = GivenPut | { kind: "file"; id: string };

type Given = { owner: string; users: GivenUser[]; channels: GivenChannel[]; everyone: string; home?: string; may: boolean };

// Whom one is given to, and whether the reader may change that; null where it can't be read.
async function givenOf({ kind, id }: GivenPut): Promise<Given | null> {
  if (kind === "canvas") {
    // quiet: an ask it can do without.
    const answer = await callMethod("canvases.info", { canvas_id: id });
    return answer.ok ? { ...answer.canvas, home: answer.canvas.channel_canvas_of, may: answer.canvas.can_share } : null;
  }
  // quiet: as above.
  const answer = await callMethod("slackLists.info", { list_id: id });
  return answer.ok ? { owner: answer.list.user ?? "", users: answer.users, channels: answer.channels, everyone: answer.everyone, may: answer.list.can_share === true } : null;
}

// The people in a direct message but the reader; null where they can't be read.
async function othersIn(channel: string, me: string): Promise<string[] | null> {
  // quiet: an ask it can do without.
  const inside = await callMethod("conversations.members", { channel, limit: "100" });
  return inside.ok ? inside.members.filter((one) => one !== me) : null;
}

// Whether a file is on no message of a conversation; one that can't be read isn't asked about.
async function onNoMessage(id: string, conversation: string): Promise<boolean> {
  // quiet: an ask it can do without.
  const answer = await callMethod("files.info", { file: id });
  return answer.ok && ![answer.file.channels, answer.file.groups, answer.file.ims].some((ids) => ids?.includes(conversation));
}

/** Whether one put in a channel's canvas, or at a conversation's top, is one its people can't see and the reader may share.
 * me: the reader, of a direct message, whose people are given it by name. */
export async function unseenIn(put: Put, conversation: string, me = ""): Promise<boolean> {
  if (put.kind === "file") return onNoMessage(put.id, conversation);
  const given = await givenOf(put);
  if (!given?.may || given.everyone || given.home === conversation || given.channels.some((one) => one.id === conversation)) return false;
  if (!me) return true;
  const others = await othersIn(conversation, me);
  return others !== null && others.some((one) => one !== given.owner && !given.users.some((user) => user.id === one));
}

/** Whether a conversation's people have one by a tab alone — it was shared with them nowhere else: not from its own windows,
 * in no message there, in none of its folders — and the reader may take it from them. */
export async function byTabAlone(put: GivenPut, conversation: string): Promise<boolean> {
  const given = await givenOf(put);
  if (!given?.may || (given.home !== conversation && !given.channels.some((one) => one.id === conversation && one.at_top))) return false;
  const [said, folders, file] = await Promise.all([
    callMethod("conversations.linkShares", { file: put.id, channel: conversation }),
    callMethod("bookmarks.folders.list", { channel_id: conversation }),
    callMethod("files.info", { file: put.id }),
  ]);
  // quiet: not read, nothing is asked: the tab alone goes, and its people keep it.
  if (!said.ok || !folders.ok || !file.ok) return false;
  const { shares } = file.file;
  return said.shares.length === 0 && ![...(shares?.public?.[conversation] ?? []), ...(shares?.private?.[conversation] ?? [])].some((one) => one.ts)
    && !folders.folders.some((folder) => folder.bookmarks.some((one) => one.file?.id === put.id));
}

/** Whether anyone but the reader is in a direct message. */
export const withOthers = async (channel: string, me: string): Promise<boolean> => Boolean((await othersIn(channel, me))?.length);
