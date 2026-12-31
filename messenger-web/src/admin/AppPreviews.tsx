// How much one installed app's links show of what they lead to, in a window
// from its row: as the workspace's settings say, or as is said of it alone.
import { useState } from "react";

import type { InstalledApp } from "../adminAppsWire.generated";
import { FolderWindow } from "../FolderWindows";
import type { Words } from "../words";
import { act } from "./adminCalls";
import { Choices } from "./SettingRow";

export function AppPreviews({ t, one, onClose, onDone }: { t: Words; one: InstalledApp; onClose: () => void; onDone: (shown: InstalledApp["rich_link_preview_type"]) => void }) {
  const [shown, setShown] = useState(one.rich_link_preview_type ?? "default_to_global_setting");
  const save = async () => {
    const went = await act("admin.apps.config.set", { app_id: one.app.id, rich_link_preview_type: shown });
    if (went) onDone(shown);
    return went;
  };
  return (
    <FolderWindow t={t} title={t("appPreviewsTitle", { app: one.app.name })} yes={t("save")} ready onClose={onClose} onSave={save}>
      <Choices name="app-previews" value={shown} set={setShown} choices={[
        ["default_to_global_setting", t("appPreviewsSetting")], ["all_details", t("setPreviewsAll"), t("setPreviewsAllHelp")],
        ["limited_details", t("setPreviewsSome"), t("setPreviewsSomeHelp")], ["no_preview", t("appPreviewsNone"), t("appPreviewsNoneHelp")],
      ]} />
    </FolderWindow>
  );
}
