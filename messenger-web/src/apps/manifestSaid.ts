// What is wrong with a manifest in the reader's words. The server says it as
// the Web API's manifest methods do, to whoever calls them; the pages an app is
// made and set up on say each in the screen's language, known by its sentence
// here, with the names and numbers in it. One not known here is said as it came.
import type { Word, Words } from "../words";
import type { Problem } from "./model";

// Each sentence, %s a name in it and %d a number, and the words it is said in,
// which take them in their order as {a}, {b} and {c}. The first that fits is it.
const SAID: [string, Word][] = [
  ["Missing required field `%s`", "manifestMissing"],
  ["Must be at most %d characters", "manifestMostLetters"],
  ["Must be %d characters or fewer", "manifestMostLetters"],
  ["Must be %d to %d characters", "manifestLetters"],
  ["Must have %d to %d", "manifestCount"],
  ["At most %d", "manifestMost"],
  ["An app with bot scopes has a bot user", "manifestBotUser"],
  ["Bot user requires bot scope", "manifestBotScope"],
  ["The display_name cannot be converted to a username: ``", "manifestBotName"],
  ["The display_name is invalid: `%s`", "manifestBotNameOdd"],
  ["Must be a / and a word in lowercase", "manifestCommand"],
  ["Named twice", "manifestTwice"],
  ["Must be there unless Socket Mode is on", "manifestCommandUrl"],
  ["Event Subscription requires either Request URL or Socket Mode Enabled", "manifestEventsUrl"],
  ["Interactivity requires either Request URL or Socket Mode Enabled", "manifestInteractivityUrl"],
  ["Functions require either Request URL or Socket Mode Enabled", "manifestFunctionsUrl"],
  ["Must have a name and a callback_id of its own", "manifestShortcut"],
  ["Must be `%s` or `%s`", "manifestEither"],
  ["Must be GET or POST", "manifestGetOrPost"],
  ["Must be `%s`", "manifestOnly"],
  ["Must be a web address", "manifestAddress"],
  ["Must begin with https:// and be at most %d characters", "manifestSecureAddress"],
  ["Invalid redirect URLs `%s`", "manifestRedirect"],
  ["PKCE cannot be disabled once enabled", "manifestPkce"],
  ["Illegal bot scope found `%s`", "manifestNoBotScope"],
  ["Illegal user scope found `%s`", "manifestNoUserScope"],
  ["%s event is missing scope(s): %s", "manifestEventScope"],
  ["App ID and event type cannot both be wildcards", "manifestWildcards"],
  ["user_connection and user_connection_status_requested must be in /settings/event_subscriptions/bot_events", "manifestConnections"],
  ["An app with agent_view can't also have assistant_view", "manifestAgentOrAssistant"],
  ["Must be named by letters, numbers, - and _, at most %d", "manifestNamedPlainly"],
  ["Must be named by a word of at most %d characters", "manifestNamedWord"],
  ["Unknown type `%s`", "manifestNoType"],
  ["Unknown function `%s`", "manifestNoFunction"],
  ["Unknown provider `%s`", "manifestNoProvider"],
  ["Must be one of its attributes", "manifestAttribute"],
  ["Must be an ID of its own", "manifestOwnId"],
  ["Steps of type `%s` aren't supported", "manifestNoStep"],
  ["Slack Function `%s` requires scopes that are not present in bot_scopes: [%s]. To use this function, add these bot scopes to your manifest.", "manifestFunctionScopes"],
  ["`{{%s}}` names no step before it", "manifestNoStepBefore"],
  ["`{{%s}}` names no input of the workflow", "manifestNoInput"],
  ["A settings/event_subscriptions/bot_events function_executed event subscription is required when app has at least %d function", "manifestFunctionEvent"],
  ["Function_runtime requires /settings/org_deploy_enabled to be true", "manifestFunctionOrg"],
  ["Agent View should include `assistant:write` bot scope", "manifestAgentScope"],
  ["Agent View should use `%s` bot event subscription", "manifestAgentEvent"],
  ["Must be a manifest: %s", "manifestUnread"],
];

const KNOWN = SAID.map(([sentence, word]) => ({
  word,
  fits: new RegExp(`^${sentence.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/%s/g, "([\\s\\S]*?)").replace(/%d/g, "(\\d+)")}$`),
}));

/** What is wrong, in the reader's words. */
export function problemSaid(t: Words, problem: Problem): string {
  for (const { word, fits } of KNOWN) {
    const found = fits.exec(problem.message);
    if (!found) continue;
    const [, a = "", b = "", c = ""] = found;
    // An event's name is told with a capital: by its own name, as the manifest has it.
    return t(word, { a: word === "manifestEventScope" ? a.charAt(0).toLowerCase() + a.slice(1) : a, b, c });
  }
  // What a YAML or JSON reader says of words it can't read, as it says it.
  return problem.pointer === "/" ? t("manifestUnread", { a: problem.message }) : problem.message;
}

/** Everything wrong at once, in a line: where one change is refused on a page that shows no manifest. */
export const problemsSaid = (t: Words, problems: Problem[]): string => [...new Set(problems.map((one) => problemSaid(t, one)))].join(" ");
