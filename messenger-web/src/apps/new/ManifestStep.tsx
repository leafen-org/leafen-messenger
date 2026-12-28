// "Paste a manifest": the manifest as it is, in JSON or YAML, begun with an
// example, read as it is written — what is wrong is said at its line, and it goes
// on once that is fixed —, what is left to do for it in a band over it, and the
// workspace it is made in.
import { useMemo, type ReactNode } from "react";

import { GuideLink } from "../../guide";
import * as I from "../../icons";
import type { Place } from "../../sidebar";
import type { Words } from "../../words";
import { ManifestEditor, ManifestKinds } from "../ManifestEditor";
import { FixErrors, LintList, useManifestLint } from "../ManifestLint";
import type { Manifest, Problem } from "../model";
import { PlaceField, StepWindow } from "./NameStep";
import { FIRST_MANIFEST } from "./templates";

/** The manifest as its words have it now, in JSON; what the server last read of them, in YAML or half written. */
function readNow(words: string, read?: Manifest): Manifest | undefined {
  try {
    return JSON.parse(words) as Manifest;
  } catch {
    return read;
  }
}

export function ManifestStep(props: {
  t: Words;
  text: string;
  place: string;
  places: Place[];
  /** That workspace, where it isn't the one shown. */
  elsewhere?: string;
  going: boolean;
  /** What it was refused for, going on. */
  problems: Problem[];
  said: ReactNode;
  onText: (text: string) => void;
  onPlace: (place: string) => void;
  onClose: () => void;
  onBack: () => void;
  onNext: () => void;
}) {
  const { t } = props;
  const lint = useManifestLint(props.elsewhere ? { team_id: props.elsewhere } : {}, props.text, props.text === FIRST_MANIFEST || props.text.trim() === "");
  const manifest = useMemo(() => readNow(props.text, lint.read), [props.text, lint.read]);
  const { bot = [], user = [] } = manifest?.oauth_config?.scopes ?? {};
  const errors = props.problems.length ? props.problems : lint.errors;
  const ready = props.text.trim() !== "" && props.place !== "" && !props.going && errors.length === 0;
  const foot = (
    <>
      <button type="button" className="m-plain" onClick={props.onBack}>{t("stepBack")}</button>
      <button type="submit" className="m-green" disabled={!ready}>{t("next")}</button>
    </>
  );
  return (
    <StepWindow t={t} title={t("appCreateManifest")} step={t("appStepOf", { at: "1", all: "2" })} onClose={props.onClose} onSubmit={() => ready && props.onNext()} foot={foot} wide>
      <div className="m-app-field">
        <span className="m-app-field-label">{t("appManifestHead")}</span>
        <p className="m-app-step-say">{t("appManifestAbout")} <GuideLink to="apps-and-bots">{t("appManifestLearn")}</GuideLink></p>
        {bot.length + user.length === 0 && <p className="m-app-tip"><I.Info size={18} /> <span>{t("appManifestScopesTip")} <GuideLink to="apps-and-bots">{t("appScopesLearn")}</GuideLink></span></p>}
        {manifest?.settings?.socket_mode_enabled === true && <p className="m-app-tip"><I.Info size={18} /> <span>{t("appManifestSocketTip")}</span></p>}
        <FixErrors t={t} words={props.text} errors={errors} saving={false} />
        <div className="m-app-manifest-bar">
          <ManifestKinds t={t} words={props.text} wrong={errors.length > 0} onTurn={props.onText} />
          <GuideLink to="apps-and-bots">{t("appManifestExample")}</GuideLink>
        </div>
        <ManifestEditor t={t} label={t("appManifestHead")} words={props.text} problems={errors} onChange={props.onText} />
        <LintList t={t} errors={errors} warnings={[]} words={props.text} />
      </div>
      {props.said}
      <PlaceField t={t} place={props.place} places={props.places} onPlace={props.onPlace} />
    </StepWindow>
  );
}
