// The two pages the workspace's data comes and goes by, a tab each; bringing
// it in is the owners' alone.
import { PageTabs } from "../PickOne";
import type { AdminShared } from "./AdminPage";

export function DataTabs({ t, owner, onPart, at }: AdminShared & { at: "import" | "export" }) {
  if (!owner) return null;
  return (
    <PageTabs label={t("adminExport")} tabs={[["import", t("adminImportTab")], ["export", t("adminExportTab")]] as const} on={at} onPick={(part) => at !== part && onPart(part)} />
  );
}
