// The audit log's records of settings in words: which setting, as the settings
// page calls it, with what it was and what it is from then on.
import { listed } from "../namesSaid";
import { themeWord } from "../Themes";
import type { Word, Words } from "../words";
import type { AuditLog as Entry } from "../adminSecurityWire.generated";
import { SETTING_WORDS, type SettingWord } from "./settingWords.generated";

type Said = (t: Words, value: unknown) => string;
const MOST_NAMES = 5;

const oneOf = (words: Record<string, Word>): Said => (t, value) => {
  const word = words[String(value ?? ("false" in words ? false : ""))];
  return word ? t(word) : String(value ?? "");
};
const names = (t: Words, all: string[]): string =>
  all.length === 0 ? t("logNothing") : listed(all.length > MOST_NAMES ? [...all.slice(0, MOST_NAMES), t("logMoreNames", { count: all.length - MOST_NAMES })] : all);
const plain: Said = (t, value) => (Array.isArray(value) ? names(t, value.map(String)) : String(value ?? "") || t("logNothing"));
const things: Said = (t, value) => names(t, (Array.isArray(value) ? value : []).map((one: { id?: string; name?: string }) => one.name || one.id || ""));
const channels: Said = (t, value) => names(t, (Array.isArray(value) ? value : []).map((one: { id?: string; name?: string }) => `#${one.name || one.id}`));
const days = (all: Word): Said => (t, value) => (Number(value) > 0 ? t("ruleDays", { count: Number(value) }) : t(all));
const kept: Said = (t, value) => {
  const one = (value ?? {}) as { days?: number; edits?: boolean };
  return one.days ? t("ruleDays", { count: one.days }) : t(one.edits ? "setRetentionEdits" : "setRetentionPlain");
};
const minutes: Said = (t, value) => {
  const count = Number(value);
  if (count <= 0) return t(count < 0 ? "ruleAnyTime" : "ruleNever");
  if (count % 1440 === 0 && count > 1440) return t("ruleDays", { count: count / 1440 });
  return count % 60 === 0 ? t("ruleHours", { count: count / 60 }) : t("ruleMinutes", { count });
};
const language: Said = (t, value) => {
  const code = String(value ?? "");
  try {
    return new Intl.DisplayNames([code], { type: "language" }).of(code) || code;
  } catch {
    return code || t("logNothing");
  }
};

const FIELDS: Record<string, Word> = {
  real_name: "fullName", display_name: "displayName", title: "jobTitle", pronouns: "pronouns", phone: "phoneNumber", name_pronunciation: "namePronunciation",
  start_date: "logFrom", photo: "profilePhoto", fields: "logOwnFields",
};
/** A part of a profile, as the profile calls it. */
export const fieldSaid = (t: Words, name: string): string => (FIELDS[name] ? t(FIELDS[name]) : name);

// A setting's value in its page's words, as messenger/setting_words.json has them; null for words people wrote,
// which are the page's to show: the record says that they changed.
function valueSaid({ of, as, empty }: SettingWord): Said | null {
  if (of) return oneOf(of);
  const some = as === "things" ? things : channels;
  switch (as) {
    case "words": case "parts": case "partNames": return null;
    case "days": return days(empty!);
    case "kept": return kept;
    case "minutes": return minutes;
    case "language": return language;
    case "theme": return (t, value) => t(themeWord(String(value ?? "")));
    case "things": case "channels": return (t, value) => (empty && !(Array.isArray(value) && value.length) ? t(empty) : some(t, value));
    default: return plain;
  }
}

// The channels an update put back among those new members come into.
const putBack = (one: Entry): unknown[] => {
  const [had, has] = [one.details.previous_value, one.details.new_value].map((list) => (Array.isArray(list) ? (list as { id?: string }[]) : []));
  return (has ?? []).filter(({ id }) => !had?.some((before) => before.id === id));
};

/** What a changed setting is said as, "" for a record of anything else. */
export function settingSaid(t: Words, one: Entry): string {
  const setting = one.action.startsWith("pref.") ? SETTING_WORDS[one.action.replace(/^pref\./, "")] : undefined;
  if (!setting) return "";
  const { what } = setting, value = valueSaid(setting);
  if (one.action === "pref.enterprise_default_channels" && one.details.given_before === true) return t("logDefaultsBack", { channels: channels(t, putBack(one)) });
  if (!value) return t("logSettingPlain", { what: t(what) });
  return t("logSetting", { what: t(what), from: value(t, one.details.previous_value), to: value(t, one.details.new_value) });
}
