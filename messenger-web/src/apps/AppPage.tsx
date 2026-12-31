// An app as whoever looks after it sets it up, its settings: a list of pages at
// the left — its settings (Basic Information, Collaborators, Socket Mode,
// Install App) and its features (App Home, Agents, Work Object Previews,
// Workflow Steps, Org Level Apps, Incoming Webhooks, Interactivity & Shortcuts,
// Slash Commands, OAuth & Permissions, Event Subscriptions, App Manifest) — and
// the page chosen. Every page changes the app through its manifest or the
// methods its tokens and secrets have.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";

import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act } from "../act";
import { callMethod } from "../api";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { listed } from "../namesSaid";
import type { Choice } from "../PeoplePicker";
import { unheard } from "../unheard";
import type { Word, Words } from "../words";
import { DeleteApp } from "./DeleteApp";
import type { OwnApp } from "./model";
import { Agents, WorkObjects } from "./settings/Agents";
import { Basics, Collaborators } from "./settings/Basics";
import { AppHome, Commands, Steps } from "./settings/Features";
import { Install, OrgLevel, SocketMode } from "./settings/Install";
import { InteractivityPage } from "./settings/Interactivity";
import { ManifestPage } from "./settings/Manifest";
import { Events, Permissions } from "./settings/Oauth";
import type { PageProps } from "./settings/parts";
import { Hooks } from "./settings/Webhooks";

type Shared = { t: Words; language: string; people: Choice[]; channels: Choice[]; say: (text: string) => void };

type Page = "general" | "collaborators" | "socket" | "install" | "home" | "agents" | "previews" | "steps" | "org" | "hooks" | "interactivity" | "commands" | "oauth" | "events" | "manifest";

/** The pages, in their order, under two headings. */
const PAGES: [Word, [Page, Word, (props: PageProps) => ReactNode][]][] = [
  ["appSettingsGroup", [
    ["general", "appBasics", Basics],
    ["collaborators", "appLookedAfter", Collaborators],
    ["socket", "appSocketPage", SocketMode],
    ["install", "appInstallPage", Install],
  ]],
  ["appFeaturesGroup", [
    ["home", "appHomePage", AppHome],
    ["agents", "appAgentsPage", Agents],
    ["previews", "appWorkObjects", WorkObjects],
    ["steps", "appSteps", Steps],
    ["org", "appOrgPage", OrgLevel],
    ["hooks", "appHooks", Hooks],
    ["interactivity", "appInteractivityPage", InteractivityPage],
    ["commands", "appCommands", Commands],
    ["oauth", "appOauthPage", Permissions],
    ["events", "appEvents", Events],
    ["manifest", "appManifest", ManifestPage],
  ]],
];

export function AppPage(props: Shared & { id: string; onClose: () => void }) {
  const { t, id } = props;
  const [app, setApp] = useState<OwnApp | null>(null);
  const [why, setWhy] = useState("");
  const [page, setPage] = useState<Page>("general");
  // The tokens and addresses made here, shown this once: kept with the page,
  // whatever is read or drawn again, until it is left.
  const [made, setMade] = useState<Record<string, string>>({});
  const keep = (answer: Record<string, unknown> | null, names: string[]) => {
    if (answer) setMade((now) => ({ ...now, ...Object.fromEntries(names.flatMap((name) => (answer[name] ? [[name, String(answer[name])]] : []))) }));
  };
  // Each read of the app counts up: an older one's answer, come late, is not taken.
  const reads = useRef(0), hooks = useRef<string[]>([]);
  const load = useCallback(async () => {
    const read = ++reads.current;
    const answer = await callMethod("apps.info", { app_id: id });
    if (read !== reads.current) return;
    if (answer.ok) {
      const now = answer.app as OwnApp;
      setApp(now);
      setWhy("");
      // A webhook taken away since takes its address with it: nothing posts there any more, and it isn't left to copy.
      const here = (now.installation?.webhooks ?? []).map((hook) => hook.id);
      const gone = hooks.current.filter((one) => !here.includes(one));
      hooks.current = here;
      if (gone.length > 0) setMade((made) => {
        const { webhook_url, webhook_id, ...rest } = made;
        return webhook_id && gone.includes(webhook_id) ? rest : made;
      });
    } else setWhy(answer.error);
  }, [id]);
  useEffect(() => {
    setApp(null);
    setWhy("");
    setMade({});
    setPage("general");
    void load();
  }, [load]);
  useLive((event) => {
    // Installed here: its tokens and its webhook's address, shown this once.
    if (event.type === "app_installed_here" && event.app === id) {
      const answer = event.answer as Record<string, unknown> & { incoming_webhook?: { id?: string; url?: string } };
      const hook = answer.incoming_webhook?.url;
      // Those of its last installation, and no other's.
      setMade(({ bot_token, user_token, webhook_url, webhook_id, ...now }) => now);
      keep({ ...answer, ...(hook ? { webhook_url: linkOrigin() + hook, webhook_id: answer.incoming_webhook?.id } : {}) }, ["bot_token", "user_token", "webhook_url", "webhook_id"]);
      setPage("install");
      void load();
    }
    if (event.type === "apps_changed" || unheard(event, /^apps_changed$/)) void load();
  });
  // A read that failed with nothing read yet says why in the page's place;
  // one that failed after leaves what was read, with why and a way to read
  // again.
  // One that isn't there says so, as a page that can't be found: trying again won't find it.
  if (why && !app) return (
    <div className="m-page m-wf-page">
      <p role="alert">{why === "no_permission" ? t("appSettingsNotYours") : whyWords(t, why)}</p>
      {why === "invalid_app_id" || why === "no_permission"
        ? <button type="button" className="m-outline" onClick={props.onClose}>{t("kitBack")}</button>
        : <button type="button" className="m-outline" onClick={() => void load()}>{t("tryAgain")}</button>}
    </div>
  );
  if (!app) return <div className="m-page m-wf-page" aria-busy="true" />;
  const shown = PAGES.flatMap(([, pages]) => pages).find(([one]) => one === page)!;
  const Shown = shown[2];
  return (
    <div className="m-page m-wf-page">
      <div className="m-page-head">
        <button type="button" className="m-icon-button" aria-label={t("kitBack")} onClick={props.onClose}><I.ArrowLeft size={18} /></button>
        <h1>{app.name}</h1>
      </div>
      {app.manifest ? (
        <div className="m-app-settings">
          <nav className="m-app-nav" aria-label={t("appSettingsNav", { app: app.name })}>
            {PAGES.map(([heading, pages]) => (
              <div key={heading} className="m-app-nav-group">
                <h3>{t(heading)}</h3>
                {pages.map(([one, word]) => (
                  <button key={one} type="button" aria-current={one === page ? "page" : undefined} onClick={() => setPage(one)}>{t(word)}</button>
                ))}
              </div>
            ))}
          </nav>
          <div className="m-app-page">
            <h2 className="m-app-page-title">{t(shown[1])}</h2>
            {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)} <button type="button" className="m-plain m-small" onClick={() => void load()}>{t("tryAgain")}</button></p>}
            <Shown key={`${page}-${app.id}`} {...props} app={app} reload={load} made={made} keep={keep} onPage={setPage} />
          </div>
        </div>
      ) : (
        <>
          <p>{app.description || t("appSaysNothing")}</p>
          {app.settings_kept && <Kept {...props} app={app} />}
        </>
      )}
    </div>
  );
}

/** To an administrator of a workspace it is in, whose settings are others' to open: why, whom of theirs to ask, and what is
 * theirs to do — taking it out of their own workspace, or, where that is the organization's only one, out of everywhere, and
 * deleting it. */
function Kept({ t, app, people, say, onClose }: Shared & { app: OwnApp; onClose: () => void }) {
  const [asking, setAsking] = useState("");
  const look = app.collaborators.flatMap((id) => people.find((one) => one.id === id)?.name ?? []);
  return (
    <div className="m-app-part">
      <p>{t(app.can_delete ? "appSettingsOrgs" : "appSettingsNotYours")}</p>
      {look.length > 0 && <p>{t("appSettingsAskThem", { names: listed(look) })}</p>}
      <div className="m-app-buttons">
        {/* Said by a server that knows of deleting; one that doesn't says only that the settings are kept, of an app installed here. */}
        {(app.is_installed || !app.can_delete) && <button type="button" className="m-plain m-danger" onClick={() => setAsking("remove")}>{t("appRemove")}</button>}
        {app.can_delete && <button type="button" className="m-plain m-danger" onClick={() => setAsking("delete")}>{t("appDelete")}</button>}
      </div>
      {asking === "remove" && (
        <Confirm t={t} danger title={t("appRemove")} help={t("appRemoveAsk", { name: app.name })} yes={t("appRemove")} onClose={() => setAsking("")}
          onYes={() => {
            setAsking("");
            void act(app.can_delete ? "apps.remove" : "admin.apps.uninstall", { app_id: app.id }).then((went) => went && onClose());
          }} />
      )}
      {asking === "delete" && <DeleteApp t={t} id={app.id} say={say} onClose={() => setAsking("")} onGone={onClose} />}
    </div>
  );
}
