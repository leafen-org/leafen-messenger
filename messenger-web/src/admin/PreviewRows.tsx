// How apps' links show what they lead to, two lines of the settings: how much
// of it, which the installed apps' page says of each app; and whether an app
// may show a page of its own in it.
import type { WorkspaceSettings as Settings } from "../adminRulesWire.generated";
import type { Words } from "../words";
import { Choices, SettingRow, Tick } from "./SettingRow";

export function PreviewRows({ t, settings: set, save, onApps }: { t: Words; settings: Settings | null; save: (change: Partial<Settings>) => Promise<boolean>; onApps: () => void }) {
  return (
    <>
      <SettingRow t={t} title={t("setPreviews")} help={t("setPreviewsHelp")} value={set && set.rich_link_previews} save={(shown) => save({ rich_link_previews: shown })}>
        {(shown, put) => (
          <>
            <Choices name="link-previews" value={shown} set={put} choices={[["all_details", t("setPreviewsAll"), t("setPreviewsAllHelp")], ["limited_details", t("setPreviewsSome"), t("setPreviewsSomeHelp")]]} />
            <p><button type="button" className="m-link-button" onClick={onApps}>{t("setPreviewsApps")}</button></p>
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setEmbeds")} help={t("setEmbedsHelp")} value={set ? set.embedded_app_previews : null} save={(on) => save({ embedded_app_previews: on })}>
        {(on, put) => <Tick label={t("setEmbedsTick")} value={on} set={put} note={t("setEmbedsNote")} />}
      </SettingRow>
    </>
  );
}
