// The last yes before an app is deleted for good, from its settings or by an
// administrator who may delete it without opening them.
import { sayWhy } from "../act";
import { callMethod } from "../api";
import { Confirm } from "../Confirm";
import type { Words } from "../words";

export function DeleteApp(props: { t: Words; id: string; say: (text: string) => void; onClose: () => void; onGone: () => void }) {
  const { t } = props;
  return (
    <Confirm t={t} danger title={t("appDeleteTitle")} yes={t("appDelete")} onClose={props.onClose}
      onYes={() => {
        props.onClose();
        void callMethod("apps.manifest.delete", { app_id: props.id }).then((answer) => (answer.ok ? (props.say(t("appDeleted")), props.onGone()) : sayWhy(answer.error)));
      }}>
      <p>{t("appDeleteAllMembers")}</p>
      <ul className="m-app-points"><li>{t("appDeleteNoOne")}</li><li>{t("appDeleteTokens")}</li></ul>
      <p>{t("appDeleteForGood")}</p>
    </Confirm>
  );
}
