// What an app can't show of a Work Object, said where it would be: in the app's
// own words where it gives any, else in what of it is missing.
import type { Words } from "./words";

export type EntityFailure = { custom_title?: string; custom_message?: string };

export function EntityFailed({ t, failed, words, onRetry }: { t: Words; failed: EntityFailure; words: string; onRetry?: () => void }) {
  return (
    <div className="m-wo-failed" role="alert">
      <strong>{failed.custom_title || words}</strong>
      {failed.custom_message && <p>{failed.custom_message}</p>}
      {onRetry && <button type="button" className="m-outline m-small" onClick={onRetry}>{t("tryAgain")}</button>}
    </div>
  );
}
