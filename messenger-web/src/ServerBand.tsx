// The server's standing, as every app on the server says it
// (@leafen/shared-web/serverStanding): moved to another server that took its
// data over, paused, or a standby — in a band along the bottom of the
// panel, in the documents' words, with the way to the other server when its
// address is known; or that another server is at its address for now, with
// the way to use that one.
import { useEffect, useState } from "react";
import { goOnWithServerHere } from "@leafen/shared-web/commonSignIn";
import { followServerStanding, type ServerBand as Band } from "@leafen/shared-web/serverStanding";

import { bandClearOfCard } from "./earlyCard";
import type { Words } from "./words";

/** Follows the server's standing from the screen's root: the band to show, null for none. */
export function useServerBand(): Band | null {
  const [band, setBand] = useState<Band | null>(null);
  useEffect(() => followServerStanding((next) => setBand(next)), []);
  return band;
}

export function ServerBand({ t, band }: { t: Words; band: Band }) {
  const open = (address: string) => window.location.assign(new URL(window.location.pathname + window.location.search, address).toString());
  if (band.kind === "paused") {
    return (
      <div className="m-server-band" role="alert" ref={bandClearOfCard} data-server-paused="">
        <span>{t(band.handingOver ? "serverHandingOver" : "serverPaused")}</span>
      </div>
    );
  }
  if (band.kind === "another") {
    return (
      <div className="m-server-band" role="alert" ref={bandClearOfCard} data-another-server="">
        <span>{t("serverAnother")}</span>
        <button type="button" className="m-outline m-small" onClick={goOnWithServerHere}>{t("serverAnotherGo")}</button>
      </div>
    );
  }
  if (band.kind === "moved") {
    return (
      <div className="m-server-band" role="alert" ref={bandClearOfCard} data-server-moved="">
        <span>{band.address ? t("serverMovedText") : t("serverMovedNoAddress")}</span>
        {band.address && <button type="button" className="m-outline m-small" onClick={() => open(band.address)}>{t("serverMovedOpen")}</button>}
      </div>
    );
  }
  return (
    <div className="m-server-band" role="alert" ref={bandClearOfCard} data-server-standby="">
      <span>{band.address ? t("serverStandbyOf", { address: band.address }) : t("serverStandby")}</span>
      {band.address && <button type="button" className="m-outline m-small" onClick={() => open(band.address)}>{t("serverOpenPrimary")}</button>}
    </div>
  );
}
