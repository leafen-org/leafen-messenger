// What an app asks to administer, on the page that asks for a person's yes
// (AllowPage.tsx): whole, never folded away, what this yes opens of it, or what
// it doesn't and why. What opens is the server's to say.
import type { AppAdministers } from "../appsWire.generated";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { ADMIN_SCOPES, type AdminScope } from "./scopeGroups";

const known = (scope: string): scope is AdminScope => (ADMIN_SCOPES as readonly string[]).includes(scope);

/** What each of an administrator's scopes lets an app do, what changes something first. */
export function administersSaid(t: Words, scopes: string[]): string[] {
  const reads = (scope: string) => Number(scope.endsWith(":read"));
  return [...scopes].sort((one, other) => reads(one) - reads(other)).map((scope) => (known(scope) ? t(`scopeYou_${scope}` satisfies Word) : scope));
}

export function Administers({ t, app, org, asks, over, placed }: {
  t: Words;
  app: string;
  /** The organization's name, where the app may be installed over it. */
  org: string;
  asks: AppAdministers;
  /** Whether it is being installed over the whole organization. */
  over: boolean;
  /** Whether it is made to be installed over a whole organization. */
  placed: boolean;
}) {
  const opens = over && asks.opens;
  const shut = opens ? [] : asks.scopes.filter((scope) => !asks.heard.includes(scope));
  return (
    <>
      {opens && (
        <section className="m-allow-admin" aria-label={t("appAdminCan", { app, org })}>
          <h4><I.Warning size={20} /><span>{t("appAdminCan", { app, org })}</span></h4>
          <ul>{administersSaid(t, asks.scopes).map((row) => <li key={row}>{row}</li>)}</ul>
          <p>{t("appAdminAsYou")}</p>
        </section>
      )}
      {shut.length > 0 && <Shut t={t} rows={administersSaid(t, shut)} why={t(placed ? "appAdminNotOwner" : "appAdminNotPlaced")} />}
      {asks.nothing.length > 0 && <Shut t={t} rows={asks.nothing} why={t("appAdminNothing")} />}
    </>
  );
}

function Shut({ t, rows, why }: { t: Words; rows: string[]; why: string }) {
  return (
    <section className="m-allow-admin m-allow-admin-shut" aria-label={t("appAdminNot")}>
      <h4>{t("appAdminNot")}</h4>
      <ul>{rows.map((row) => <li key={row}>{row}</li>)}</ul>
      <p>{why}</p>
    </section>
  );
}
