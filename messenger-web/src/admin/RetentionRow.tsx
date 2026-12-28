// The "데이터 보존" line: for public channels, private channels and direct
// messages each, messages never deleted (keeping what they said before they
// were changed or deleted, or not), or deleted after so many days or years, and
// who may set a conversation's own. A shorter keeping asks first.
import { NumberBox } from "@leafen/shared-web/numberBox";

import { messengerLanguage, type Words } from "../words";
import { Choices, SettingRow } from "./SettingRow";

export type Keeping = { days: number; edits: boolean };
export type Retention = Partial<Record<Kind, Keeping>>;
type Kind = "public" | "private" | "dms";
export type Override = "none" | "member" | "admin";
// While a line is changed: the unit its period is typed in, and that what is typed says no period yet.
type Given = Keeping & { by?: "days" | "years"; unread?: boolean };
type Shown = Record<Kind, Given> & { override: Override };
const OVERRIDES: [Override, "setOverrideNone" | "setOverrideMember" | "setOverrideAdmin"][] = [
  ["none", "setOverrideNone"],
  ["member", "setOverrideMember"],
  ["admin", "setOverrideAdmin"],
];
const KINDS: [Kind, "setRetentionPublic" | "setRetentionPrivate" | "setRetentionDms"][] = [
  ["public", "setRetentionPublic"],
  ["private", "setRetentionPrivate"],
  ["dms", "setRetentionDms"],
];

export function RetentionRow(o: {
  t: Words;
  // The kinds' keeping now, and the rules' keep_messages a kind without its
  // own follows; null while read.
  retention: Retention | null;
  keepMessages: number | null;
  override: Override;
  save: (retention: Retention, override: Override) => Promise<boolean>;
  askFirst: (help: string) => Promise<boolean>;
}) {
  const { t } = o;
  const now: Shown | null = o.retention && o.keepMessages !== null
    ? { ...(Object.fromEntries(KINDS.map(([kind]) => [kind, o.retention?.[kind] ?? { days: o.keepMessages ?? 0, edits: false }])) as Record<Kind, Given>), override: o.override }
    : null;
  const save = async (next: Shown) => {
    const shorter = now && KINDS.some(([kind]) => next[kind].days > 0 && (now[kind].days === 0 || next[kind].days < now[kind].days));
    if (shorter && !(await o.askFirst(t("setRetentionAsk")))) return false;
    return o.save(Object.fromEntries(KINDS.map(([kind]) => [kind, { days: next[kind].days, edits: next[kind].edits }])) as Retention, next.override);
  };
  return (
    <SettingRow t={t} title={t("setRetention")} help={t("setRetentionHelp")} value={now} save={save} ready={(given) => !KINDS.some(([kind]) => given[kind].unread)}>
      {(given, put) => (
        <>
          {KINDS.map(([kind, word]) => {
            const one = given[kind];
            const choice = one.days > 0 ? "custom" : one.edits ? "edits" : "plain";
            const years = one.by ? one.by === "years" : one.days > 0 && one.days % 365 === 0;
            return (
              <div key={kind} className="m-setting-retention">
                <h4>{t(word)}</h4>
                <select aria-label={t(word)} value={choice}
                  onChange={(event) => put({ ...given, [kind]: event.target.value === "custom" ? { days: one.days || 365, edits: false } : { days: 0, edits: event.target.value === "edits" } })}>
                  <option value="edits">{t("setRetentionEdits")}</option>
                  <option value="plain">{t("setRetentionPlain")}</option>
                  <option value="custom">{t("setRetentionCustom")}</option>
                </select>
                {choice === "custom" && (
                  <label className="m-setting-line">
                    <span>{t("setRetentionAfter")}</span>
                    <NumberBox whole least={1} most={years ? 100 : 36500} language={messengerLanguage()} value={one.unread ? null : years ? one.days / 365 : one.days} aria-label={t("setRetentionAfter")}
                      onNumber={(many) => put({ ...given, [kind]: { ...one, days: many === null ? one.days : many * (years ? 365 : 1), edits: false, by: years ? "years" : "days", unread: many === null } })} />
                    <select aria-label={t("setRetentionUnit")} value={years ? "years" : "days"}
                      onChange={(event) => {
                        const by = event.target.value as "days" | "years";
                        // What says no period yet says none in the other unit either, till it is read anew.
                        const days = by === "years" && !one.unread ? Math.max(1, Math.round(one.days / 365)) * 365 : one.days;
                        put({ ...given, [kind]: { days, edits: false, by, unread: one.unread } });
                      }}>
                      <option value="days">{t("setRetentionDays")}</option>
                      <option value="years">{t("setRetentionYears")}</option>
                    </select>
                  </label>
                )}
              </div>
            );
          })}
          <h4>{t("setOverride")}</h4>
          <Choices name="retention-override" value={given.override} set={(override) => put({ ...given, override })}
            choices={OVERRIDES.map(([value, word]) => [value, t(word)])} />
        </>
      )}
    </SettingRow>
  );
}

/** The "파일 내역" and "캔버스 및 리스트 내역" lines: all kept, kept so many days only, all kept
 * with the deleted ones, or so many days with the deleted ones; a shorter keeping asks first. */
export function HistoryRow(o: {
  t: Words;
  kind: "files" | "canvases";
  value: { days: number; deleted: boolean } | null;
  save: (value: { days: number; deleted: boolean }) => Promise<boolean>;
  askFirst: (help: string) => Promise<boolean>;
}) {
  const { t } = o;
  const words = o.kind === "files"
    ? (["setFilesTitle", "setFilesHelp", "setFilesWarn", "setFilesKeep", "setFilesAll", "setFilesDays", "setFilesAllDeleted", "setFilesDaysDeleted"] as const)
    : (["setCanvasesTitle", "setCanvasesHelp", "setCanvasesWarn", "setCanvasesKeep", "setCanvasesAll", "setCanvasesDays", "setCanvasesAllDeleted", "setCanvasesDaysDeleted"] as const);
  const save = async (next: { days: number; deleted: boolean; unread?: boolean }) => {
    const now = o.value;
    if (now && next.days > 0 && (now.days === 0 || next.days < now.days) && !(await o.askFirst(t("setRetentionAsk")))) return false;
    return o.save(next);
  };
  return (
    <SettingRow<{ days: number; deleted: boolean; unread?: boolean }> t={t} title={t(words[0])} help={t(words[1])} value={o.value} save={save} ready={(given) => !given.unread}>
      {(given, put) => {
        const choice = `${given.days > 0 ? "days" : "all"}${given.deleted ? "-deleted" : ""}`;
        return (
          <>
            <p className="m-setting-warn" role="note">{t(words[2])}</p>
            <h4>{t(words[3])}</h4>
            <select aria-label={t(words[3])} value={choice}
              onChange={(event) => put({ days: event.target.value.startsWith("days") ? given.days || 30 : 0, deleted: event.target.value.endsWith("deleted") })}>
              <option value="all">{t(words[4])}</option>
              <option value="days">{t(words[5])}</option>
              <option value="all-deleted">{t(words[6])}</option>
              <option value="days-deleted">{t(words[7])}</option>
            </select>
            {given.days > 0 && (
              <label className="m-setting-line">
                <span>{t("setHistoryPeriod")}</span>
                <NumberBox whole least={1} most={36500} language={messengerLanguage()} value={given.days} aria-label={t("setHistoryPeriod")}
                  onNumber={(days) => put({ ...given, days: days ?? given.days, unread: days === null })} />
                <span>{t("setRetentionDays")}</span>
              </label>
            )}
          </>
        );
      }}
    </SettingRow>
  );
}
