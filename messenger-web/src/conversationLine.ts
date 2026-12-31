// The words of a line the messenger wrote of a conversation — its topic, its
// description, its name, who sees it or who posts in it changed, someone came or
// went, it was archived or brought back, a call in it, a canvas in it updated —
// or its bot (botSaid.ts), said in the reader's language wherever the line is
// shown or read out: the conversation, a list of them, the results of a search,
// the activity, the card of a link to it. Its own text, in English, is for apps.
import { shownFileName } from "@leafen/shared-web/fileNames";

import { viewWords } from "./AgentViews";
import { botSaid, type BotLine } from "./botSaid";
import { bridgeOf, bridgeWords } from "./BridgeLine";
import { plainLines, withEmoji } from "./mrkdwn";
import { namesTogether } from "./namesSaid";
import { orgSaid } from "./orgHere";
import { namesShown } from "./peopleNames";
import type { RawMessage } from "./raw";
import { unseenName } from "./UserMention";
import type { Word, Words } from "./words";

/** A message with what a line of the messenger's tells beside its text. */
export type ConversationLine = Pick<RawMessage, "subtype" | "text" | "topic" | "purpose" | "name" | "old_name" | "org" | "agent_views" | "metadata" | "canvas_title" | "editors" | "retention_days" | "inviter"> & Pick<BotLine, "user" | "ts"> & {
  room?: { has_ended?: boolean };
  team?: string;
  // "1" for a channel or direct messages archived as their sharing with another organization ended.
  frozen?: string | boolean;
  // Whether the conversation is a private channel.
  locked?: boolean;
  // Whether a search found it by the words of its own text (in_own_words).
  in_own_words?: boolean;
  // What stands for the channel's name (channelMark.tsx's AT), where the screen draws it.
  named?: string;
  // What stands for the topic's or the description's words (aboutOf), where the screen draws them.
  about?: string;
};

/** The lines that say no more than who did it: with them named, a word of it between ** as the conversation sets it in
 * bold, and where their name stands over them. */
export const DONE_LINES: { readonly [subtype: string]: { named: Word; alone: Word } | undefined } = {
  channel_convert_to_private: { named: "lineChannelPrivate", alone: "searchLineChannelPrivate" },
  channel_convert_to_public: { named: "lineChannelPublic", alone: "searchLineChannelPublic" },
  channel_posting_permissions: { named: "linePostingRule", alone: "searchLinePostingRule" },
};

/** The topic or the description a line says was set, as it was written; "" where it was cleared, or the line is of none. */
export function aboutOf(line: ConversationLine): string {
  const of = line.subtype === "channel_topic" ? "topic" : line.subtype === "channel_purpose" ? "purpose" : undefined;
  if (!of) return "";
  const what = of === "topic" ? "topic" : "description", text = line.text ?? "";
  return line[of] ?? (text === `cleared the channel ${what}` ? "" : text.replace(`set the channel ${what}: `, ""));
}

/** A topic's or a description's words where they are said plain, as a channel's head draws them: who and what they call on
 * by name, one the reader can't see as a private channel. What draws them draws them again as the names come (useNamesInLines). */
export const aboutWords = (about: string): string => withEmoji(plainLines(about, namesShown(), false));

// A channel put in more of its organization's workspaces, or in all of them: the server's English words
// (messenger/admin_channels.go) hold which — a public one's, that anyone there finds it now.
const IN_TEAMS = /^has added #(\S+) to (.+), (?:another|other) (.+) workspaces?\.(?: (Any) member of .*)?$/u;
const IN_ORG = /^has made #(\S+) available to all of (.+?)\.(?: (Any) member of .*)?$/u;
// One taken out of some of them, alone or as it came into others, or left in some of all of them.
const OUT_OF_TEAMS = /^has removed #(\S+) from (.+), (?:another|other) (.+) workspaces?\.$/u;
const ALSO_OUT = / It is no longer in (.+)\.$/u;
const OUT_OF_ORG = /^has removed #(\S+) from all other (.+) workspaces\. It is now in (.+?)\.(?: (Only) members there .*)?$/u;

type TeamsLine = {
  word: "InTeams" | "InTeamsClosed" | "InOrg" | "InOrgClosed" | "MovedTeams" | "OutOfTeams" | "OutOfOrg" | "OutOfOrgClosed";
  channel: string;
  workspaces: string;
  org: string;
  /** The workspaces it was taken out of, where it came into others with it. */
  gone: string;
};

// Read where nobody is named, a public one's words are a private one's.
const alone = (word: TeamsLine["word"]) => word.replace("Closed", "") as "InTeams" | "InOrg" | "MovedTeams" | "OutOfTeams" | "OutOfOrg";

/** What a line of a channel put in other workspaces, or taken out of some, says: which words of the messenger's, and the
 * channel, the workspaces and the organization they name; undefined for one it can't tell. */
export function teamsLine(line: ConversationLine): TeamsLine | undefined {
  const text = line.text ?? "", also = ALSO_OUT.exec(text), open = !line.locked;
  const together = (names: string) => namesTogether(names.split(", "));
  const said = (word: TeamsLine["word"], channel: string, workspaces: string, org: string, gone = ""): TeamsLine =>
    ({ word, channel, workspaces: workspaces && together(workspaces), org: orgSaid(org, line), gone: gone && together(gone) });
  const teams = IN_TEAMS.exec(also ? text.slice(0, also.index) : text);
  if (teams) return said(also ? "MovedTeams" : teams[4] && open ? "InTeams" : "InTeamsClosed", teams[1]!, teams[2]!, teams[3]!, also?.[1]);
  const some = OUT_OF_ORG.exec(text);
  if (some) return said(some[4] && open ? "OutOfOrg" : "OutOfOrgClosed", some[1]!, some[3]!, some[2]!);
  const out = OUT_OF_TEAMS.exec(text);
  if (out) return said("OutOfTeams", out[1]!, out[2]!, out[3]!);
  const org = IN_ORG.exec(text);
  return org ? said(org[3] && open ? "InOrg" : "InOrgClosed", org[1]!, "", org[2]!) : undefined;
}

/** The line's words: with who did it, as the conversation says it, or without, where the name stands
 * over them; undefined for any other message. */
export function conversationLine(t: Words, line: ConversationLine, who?: string): string | undefined {
  // Read as it was found, without who a line brought over begins with.
  if (line.in_own_words) return aboutWords((line.text ?? "").replace(/^<@[^>]+>\s*/, ""));
  const about = aboutOf(line), said = line.about ?? aboutWords(about);
  const done = DONE_LINES[line.subtype ?? ""];
  if (done) return who === undefined ? t(done.alone) : t(done.named, { who }).replaceAll("**", "");
  switch (line.subtype) {
    case "channel_topic":
      if (!about) return who === undefined ? t("searchLineTopicCleared") : t("lineTopicCleared", { who });
      return who === undefined ? t("searchLineTopic", { said }) : t("lineTopic", { who, said });
    case "channel_purpose":
      if (!about) return who === undefined ? t("searchLinePurposeCleared") : t("linePurposeCleared", { who });
      return who === undefined ? t("searchLinePurpose", { said }) : t("linePurpose", { who, said });
    case "channel_name": {
      if (line.name === undefined) return undefined;
      const names = { old: line.old_name ?? "", name: line.name };
      return who === undefined ? t("searchLineRenamed", names) : t("lineRenamed", { who, ...names });
    }
    case "channel_teams": {
      const teams = teamsLine(line);
      if (!teams) return undefined;
      const { word, workspaces, org, gone } = teams, said = { channel: line.named ?? teams.channel, workspaces, org, gone };
      return who === undefined ? t(`searchLine${alone(word)}`, said) : t(`line${word}`, { who, ...said });
    }
    // Who came and who went, each by themselves: the conversation tells of those one after another together (SystemLine.tsx).
    case "channel_join":
      if (who === undefined || line.named === undefined) return t("searchLineJoined");
      return line.inviter ? t("addedBy", { name: who, inviter: namesShown()[line.inviter] ?? unseenName(), channel: line.named }) : t("joined", { name: who, channel: line.named });
    case "channel_leave":
      return who === undefined || line.named === undefined ? t("searchLineLeft") : t("leftChannel", { name: who, channel: line.named });
    // How long its messages are kept from now on: so many days, for good, or as the workspace's are.
    case "retention_changed": {
      const days = line.retention_days ?? "";
      if (days === "default") return who === undefined ? t("searchLineKeptDefault") : t("retentionChangedDefault", { name: who });
      if (days === "0") return who === undefined ? t("searchLineKeptAll") : t("retentionChangedAll", { name: who });
      const count = Number(days);
      return who === undefined ? t("searchLineKeptDays", { count }) : t("retentionChangedDays", { name: who, count });
    }
    case "bot_add":
      return line.name === undefined ? undefined : t("lineIntegration", { app: line.name });
    case "channel_archive":
      return t(line.frozen ? "searchLineFrozen" : "searchLineArchived");
    case "channel_unarchive":
      return t(line.frozen ? "searchLineReopened" : "searchLineUnarchived");
    case "mpim_name": {
      const name = line.name || line.old_name;
      if (!name) return undefined;
      if (who === undefined) return t(line.name ? "searchLineGroupNamed" : "searchLineGroupUnnamed", { name });
      return t(line.name ? "lineGroupNamed" : "lineGroupUnnamed", { who, name });
    }
    // A canvas tab's update, which the server gives no words of its own; one not everyone there may open comes with no name.
    case "canvas_update": {
      const names = namesShown(), editors = (line.editors || line.user || "").split(",").filter(Boolean);
      return t("canvasUpdated", { name: namesTogether(editors.map((id) => names[id] ?? unseenName())), canvas: line.canvas_title === undefined ? t("canvas") : withEmoji(shownFileName(line.canvas_title)) || t("untitled") });
    }
    case "agent_views_added":
      return t("viewsAdded", { views: (line.agent_views ?? []).map((one) => viewWords(t, one)).join(", ") });
    case "slack_bridge": {
      const said = bridgeOf(line.metadata);
      return said && bridgeWords(t, said, who || unseenName());
    }
    case "huddle_thread":
      return t(line.room && !line.room.has_ended ? "huddleHappening" : "huddleHappened");
    default:
      return botSaid(line, namesShown());
  }
}

/** What a search of messages is told: the words here of the lines it finds by them, beside their own — a channel's
 * archived, brought back, renamed. */
export const linesSaid = (t: Words): string =>
  JSON.stringify({ channel_archive: t("searchLineArchived"), channel_unarchive: t("searchLineUnarchived"), channel_name: t("searchLineRenamed", { old: "{old}", name: "{name}" }) });
