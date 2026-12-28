// The workspace's access logs: its people's sign-ins to the server, one line
// for each device — a program at an address — under each day it signed in on,
// and under the day it was last used; the latest first, a hundred to a page
// with Previous and Next. They are the server's records (team.accessLogs reads
// them by its rule); a country is all Leafen knows of an address.
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { useEffect, useState } from "react";

import { callMethod, list, nextCursor } from "./adminCalls";
import { whyWords } from "../FailedLine";
import type { AccessLog as Login } from "../teamWire.generated";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

const CLIENT: Record<string, Word> = { browser: "accessBrowser", android: "accessAndroid", ios: "accessIOS", app: "accessAppPassword" };
const PAGE = "100";

export default function AccessLogs({ t, language }: AdminShared) {
  // The cursors that led to each page read, the first's "".
  const [pages, setPages] = useState<string[]>([""]);
  const [logins, setLogins] = useState<Login[] | null>(null);
  const [next, setNext] = useState("");
  const [why, setWhy] = useState("");
  const cursor = pages[pages.length - 1]!;
  useEffect(() => {
    let alive = true;
    setLogins(null);
    const time_zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    void callMethod("team.accessLogs", { count: PAGE, time_zone, ...(cursor && { cursor }) }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setWhy("");
      setLogins(list(answer, "logins") ?? []);
      setNext(nextCursor(answer));
    });
    return () => {
      alive = false;
    };
  }, [cursor]);
  const day = new Intl.DateTimeFormat(language, { dateStyle: "full" });
  const time = new Intl.DateTimeFormat(language, { timeStyle: "short" });
  const days: [string, Login[]][] = [];
  for (const one of logins ?? []) {
    const heading = day.format(new Date(one.date_first * 1000));
    const last = days[days.length - 1];
    if (last && last[0] === heading) last[1].push(one);
    else days.push([heading, [one]]);
  }
  const what = (one: Login) => {
    const client = CLIENT[one.client] ? t(CLIENT[one.client]!) : one.client;
    return one.device && one.client !== "android" && one.client !== "ios" ? `${client} · ${one.device}` : client;
  };
  return (
    <>
      <AdminHead title={t("accessTitle")} help={t("accessHelp")} />
      {why && <p className="m-failed-line" role="alert">{why}</p>}
      <div className="m-access-logs">
        {days.map(([heading, lines]) => (
          <section key={heading}>
            <h3>{heading}</h3>
            {lines.map((one) => (
              <div key={`${one.user_id} ${one.date_last} ${one.ip} ${one.device}`} className="m-access-line">
                <strong>{one.real_name || one.user_id}</strong>
                <span>{t(one.count ? "accessUsed" : "accessLastUsed", { time: time.format(new Date(one.date_first * 1000)), what: what(one) })}</span>
                <span className="m-dim">
                  {joinSentences([one.ip ? t("accessWhere", { ip: one.ip, country: one.country || t("accessNoCountry") }) : t("accessNoIP"),
                    one.count > 1 && t("accessMore", { count: one.count - 1, when: time.format(new Date(one.date_last * 1000)) }),
                    one.count > 0 && (one.date_used ?? 0) - one.date_last > 60 && t("accessUsedUntil", { when: time.format(new Date(one.date_used! * 1000)) })])}
                </span>
              </div>
            ))}
          </section>
        ))}
        {logins && logins.length === 0 && <p className="m-empty">{t("accessNone")}</p>}
        <div className="m-access-pages">
          <button type="button" className="m-outline" disabled={pages.length < 2} onClick={() => setPages(pages.slice(0, -1))}>{t("accessPrevious")}</button>
          <button type="button" className="m-outline" disabled={!next} onClick={() => setPages([...pages, next])}>{t("accessNext")}</button>
        </div>
      </div>
    </>
  );
}
