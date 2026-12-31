// Who installs apps, a line of the permissions: every member, or those who look
// after the workspace's apps alone. Then members ask them for one: who they are
// is the owners' to choose, whether members may ask and have to say why, and
// where they are told — each in their messages, or in one channel.
import { ListPick } from "../ListPick";
import type { Choice } from "../PeoplePicker";
import { PeoplePicker } from "../PeoplePicker";
import type { Words } from "../words";
import { Where, type To } from "./InvitesRow";
import type { WorkspaceRules as Rules, WorkspaceSettings as Permits } from "../adminRulesWire.generated";
import { Choices, SettingRow, Tick } from "./SettingRow";

type Given = To & { who: string; managers: string; chosen: string[]; requests: boolean; reasons: boolean };

export function AppsRow(props: {
  t: Words; place: string; owner: boolean; rules: Rules | null; permits: Permits | null; people: Choice[];
  save: (change: Partial<Rules>) => Promise<boolean>; savePermits: (change: Partial<Permits>) => Promise<boolean>;
}) {
  const { t, rules, permits } = props;
  const now: Given | null = rules && permits && {
    who: rules.apps, managers: permits.app_managers, chosen: permits.app_managers_chosen, requests: permits.app_requests_allowed, reasons: permits.app_requests_comment,
    to: permits.app_requests_channel ? "channel" : "admins", channel: permits.app_requests_channel,
  };
  const save = async (given: Given) => (await props.savePermits({
    ...(props.owner && { app_managers: given.managers, app_managers_chosen: given.managers === "chosen" ? given.chosen : [] }),
    app_requests_allowed: given.requests, app_requests_comment: given.reasons, app_requests_channel: given.to === "channel" ? given.channel : "",
  })) && props.save({ apps: given.who });
  return (
    <SettingRow<Given> t={t} title={t("ruleApps")} help={t("ruleAppsHelp")} value={now} save={save}
      ready={(given) => given.who === "all" || !given.requests || given.to === "admins" || Boolean(given.channel)}>
      {(given, put) => (
        <>
          <ListPick aria-label={t("ruleApps")} value={given.who} onChange={(event) => put({ ...given, who: event.target.value })}>
            <option value="all">{t("ruleAll")}</option>
            <option value="admins">{t("ruleAppsManagers")}</option>
          </ListPick>
          {given.who === "admins" && (
            <>
              {props.owner && (
                <>
                  <h4>{t("permAppsManagers")}</h4>
                  <p className="m-dim">{t("permAppsManagersHelp")}</p>
                  <Choices name="app_managers" value={given.managers} set={(managers) => put({ ...given, managers })}
                    choices={[["owners", t("permConnectDMsOwners")], ["", t("permAppsManagersAdmins")], ["chosen", t("permAppsManagersChosen")]]} />
                  {given.managers === "chosen" && (
                    <div className="m-setting-select">
                      <PeoplePicker t={t} label={t("permAppsManagersChosen")} placeholder={t("wfPickPeople")} choices={props.people} picked={given.chosen}
                        onPick={(chosen) => put({ ...given, chosen })} />
                    </div>
                  )}
                </>
              )}
              <Tick label={t("permAppsRequests")} value={given.requests} set={(requests) => put({ ...given, requests })} />
              {given.requests && (
                <>
                  <Tick label={t("permAppsReasons")} value={given.reasons} set={(reasons) => put({ ...given, reasons })} />
                  <Where t={t} title={t("permAppsWhere")} everyone="permAppsEveryManager" place={props.place} given={given} put={put} />
                </>
              )}
            </>
          )}
        </>
      )}
    </SettingRow>
  );
}
