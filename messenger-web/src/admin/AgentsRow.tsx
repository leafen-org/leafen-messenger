// Agents in the top bar, a line of the settings: whether the first installed
// are added by themselves, those everyone has, and whether members choose more.
import type { WorkspaceSettings as Settings } from "../adminRulesWire.generated";
import type { AppObject } from "../appsWire.generated";
import { AppMark } from "../apps/AppMark";
import { ReadFailed } from "../FailedLine";
import { PeoplePicker } from "../PeoplePicker";
import { agentsOf } from "../TopAgents";
import type { Words } from "../words";
import { useEvery } from "./adminCalls";
import { SettingRow, Tick } from "./SettingRow";

export function AgentsRow({ t, settings: set, save }: { t: Words; settings: Settings | null; save: (change: Partial<Settings>) => Promise<boolean> }) {
  const all = useEvery<AppObject>("apps.list", "apps");
  const agents = agentsOf(all.items).map((one) => ({ id: one.id, name: one.name, icon: <AppMark app={one} size={20} /> }));
  // One pinned that was taken out of the workspace since is in no one's bar: it isn't among them here either, and goes as they are changed.
  const here = (pinned: string[]) => pinned.filter((id) => agents.some((one) => one.id === id));
  return (
    <SettingRow t={t} title={t("setAgents")} help={t("setAgentsHelp")} value={set && { auto: set.top_agents_auto_add, pinned: set.top_agents_pinned, own: set.top_agents_members_pin }}
      save={(given) => save({ top_agents_auto_add: given.auto, top_agents_pinned: given.pinned, top_agents_members_pin: given.own })}>
      {(given, put) => (
        <>
          <Tick label={t("setAgentsAuto")} value={given.auto} set={(auto) => put({ ...given, auto })} note={t("setAgentsAutoNote")} />
          <h4>{t("setAgentsPinned")}</h4>
          <p className="m-dim">{t("setAgentsPinnedHelp")}</p>
          {all.why && <ReadFailed t={t} why={all.why} words={t("setAgentsFailed")} onRetry={all.again} />}
          {all.known && (
            <div className="m-setting-select">
              <PeoplePicker t={t} label={t("setAgentsPinned")} placeholder={t("setAgentsPick")} choices={agents} picked={here(given.pinned)} opens most={10} tooMany={t("setAgentsMost")}
                onPick={(pinned) => put({ ...given, pinned })} />
            </div>
          )}
          <Tick label={t("setAgentsOwn")} value={given.own} set={(own) => put({ ...given, own })} />
        </>
      )}
    </SettingRow>
  );
}
