// The workspace made its own, in tabs: its emoji (the three reactions one press
// on a message gives, and its own emoji), automated messages, its icon, the
// statuses it suggests and its channel prefixes. A member has the tabs whose
// things the workspace lets them change, and of the emoji its own alone.
import { useEffect, useState } from "react";

import { accountsChanged } from "../accountMay";
import { callMethod } from "./adminCalls";
import { EmojiFace } from "../EmojiFace";
import { EmojiPicker } from "../EmojiPicker";
import { whyWords } from "../FailedLine";
import { useLive } from "../liveBus";
import { PageTabs } from "../PickOne";
import type { AccountRow } from "../workspaceRules";
import { Under } from "../Under";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { AutomatedParts } from "./AutomatedParts";
import { QuickExample } from "./QuickExample";
import { CustomEmoji } from "./CustomEmoji";
import { SuggestedStatuses } from "./SuggestedStatuses";
import { WorkspaceIconPart } from "./WorkspaceIconPart";

type Tab = "emoji" | "replies" | "icon" | "status" | "prefixes";
const TABS: [Tab, Word][] = [["emoji", "customizeEmoji"], ["replies", "autoReplies"], ["icon", "customizeIcon"], ["status", "customizeStatus"], ["prefixes", "prefixTitle"]];

export default function Customize(shared: AdminShared & { admin: boolean }) {
  const { t, say, admin } = shared;
  const [quick, setQuick] = useState<string[]>([]);
  const [picking, setPicking] = useState("");
  const [asked, setTab] = useState<Tab>(TABS.find(([id]) => id === shared.tab)?.[0] ?? "emoji");
  const [withheld, setWithheld] = useState<readonly string[]>([]);
  const [why, setWhy] = useState("");
  const read = () => void callMethod("team.prefs.get").then((answer) => {
    if (!answer.ok) return setWhy(answer.error);
    setQuick(answer.prefs.quick_reactions);
    setWithheld(answer.prefs.withheld_permissions);
  });
  useEffect(read, []);
  useLive((event) => {
    if (!admin && accountsChanged(event)) read();
  });
  const may = (row: AccountRow) => !withheld.includes(row);
  const theirs: Record<Tab, boolean> = { emoji: may("add_emoji") || may("delete_emoji"), replies: may("edit_automated_messages"), prefixes: may("edit_automated_messages"), icon: false, status: false };
  const tabs = TABS.filter(([id]) => admin || theirs[id]);
  const tab = tabs.some(([id]) => id === asked) ? asked : tabs[0]?.[0];
  const save = async (args: Record<string, unknown>) => {
    const answer = await callMethod("admin.customize.set", Object.fromEntries(Object.entries(args).map(([name, value]) => [name, typeof value === "string" ? value : JSON.stringify(value)])));
    setWhy(answer.ok ? "" : answer.error);
    if (answer.ok) say(t("adminSaved"));
    return answer.ok;
  };
  const face = (key: string, name: string, label: string, onPick: (name: string) => void) => (
    <span key={key} className="m-menu-holder">
      <button type="button" className="m-outline m-emoji-button" aria-label={label} aria-expanded={picking === key} onClick={() => setPicking(picking === key ? "" : key)}>
        <EmojiFace name={name} />
      </button>
      {picking === key && (
        <Under plain label={label} onClose={() => setPicking("")}>
          <EmojiPicker t={t} onClose={() => setPicking("")} onPick={(picked) => (setPicking(""), onPick(picked))} />
        </Under>
      )}
    </span>
  );
  return (
    <>
      <AdminHead title={t("customizeTitle")} help={t("adminCustomizeHelp")} />
      {(admin || quick.length > 0) && tab && <PageTabs label={t("customizeTitle")} tabs={tabs.map(([id, word]) => [id, t(word)] as const)} on={tab} onPick={setTab} />}
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {quick.length > 0 && (
        <div className="m-app-parts">
          {tab === "emoji" && admin && <section className="m-app-part">
            <h2>{t("quickReactions")}</h2>
            <p className="m-dim">{t("quickReactionsHelp")}</p>
            <div className="m-app-buttons">
              {quick.map((name, at) => face(`quick-${at}`, name, t("quickReaction", { count: at + 1 }), (picked) => {
                const next = quick.map((one, i) => (i === at ? picked : one));
                setQuick(next);
                void save({ quick_reactions: next });
              }))}
            </div>
            <QuickExample t={t} quick={quick} />
          </section>}
          {tab === "emoji" && <CustomEmoji {...shared} adds={admin || may("add_emoji")} />}
          {tab === "icon" && (
            <section className="m-app-part">
              <p className="m-dim">{t("customizeIconHelp")}</p>
              <WorkspaceIconPart t={t} place={shared.place} workspace={shared.workspace} upload={t("customizeUploadIcon")} />
            </section>
          )}
          {tab === "status" && <SuggestedStatuses t={t} face={face} save={save} />}
          {(tab === "replies" || tab === "prefixes") && <AutomatedParts {...shared} only={tab} />}
        </div>
      )}
    </>
  );
}
