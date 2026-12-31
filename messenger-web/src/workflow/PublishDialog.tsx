// The window publishing a workflow: its picture, name and what it says of
// itself as people will see it, who may start it; then its link, and a channel
// to have it at the top of, or what starts it. And who may do what with it.
import { useRef, useState } from "react";

import { act, acted, sayCant } from "../act";
import { Over } from "../Confirm";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { PHOTO_MOST_MB, tooHeavy } from "../photoMost";
import { whenLabel } from "../schedule";
import { SelectField } from "../SelectField";
import type { Words } from "../words";
import { HOME, useRules } from "../workspaceRules";
import { useKnown } from "./context";
import { MOST_TITLE, type Workflow } from "./model";
import { Card, Published, publishedAt } from "./Published";
import { ShutOut } from "./ShutOut";
import { startMoment } from "./startWords";
import { WorkflowMark } from "./WorkflowMark";

/** A picture for a workflow's bot, and putting another on it. */
function usePicture(workflow: Workflow) {
  const [image, setImage] = useState(workflow.image ?? "");
  const put = async (file: File | undefined, t: Words) => {
    if (!file) return;
    if (tooHeavy(file)) return sayCant(t("photoTooLarge", { size: PHOTO_MOST_MB }));
    const form = new FormData();
    form.set("workflow_id", workflow.id);
    form.set("image", file);
    const answer = await acted("workflows.setPhoto", form);
    if (answer.ok) setImage(answer.profile.image_512 ?? "");
  };
  return { image, put };
}

/** A workflow's picture beside its name — how many letters are left in it — and what it says of itself. */
function DetailsFields(props: { picture: ReturnType<typeof usePicture>; title: string; about: string; onTitle: (title: string) => void; onAbout: (about: string) => void }) {
  const { t } = useKnown();
  const file = useRef<HTMLInputElement>(null);
  return (
    <div className="m-wf-details">
      <div className="m-wf-publish-mark">
        <WorkflowMark workflow={{ image: props.picture.image }} size={72} />
        <button type="button" className="m-plain m-small" onClick={() => file.current?.click()}>{t("wfUploadPicture")}</button>
        <input ref={file} type="file" accept="image/*" hidden onChange={(event) => (void props.picture.put(event.target.files?.[0], t), (event.target.value = ""))} />
      </div>
      <div>
        <label className="m-wf-field">
          <span>{t("wfName")}</span>
          <span className="m-wf-counted">
            <input autoFocus maxLength={MOST_TITLE} value={props.title} onFocus={(event) => event.target.select()} onChange={(event) => props.onTitle(event.target.value)} />
            <small>{MOST_TITLE - props.title.length}</small>
          </span>
        </label>
        <label className="m-wf-field"><span>{t("wfAbout")}</span><input maxLength={72} placeholder={t("wfNewAbout")} value={props.about} onChange={(event) => props.onAbout(event.target.value)} /></label>
      </div>
    </div>
  );
}

export function PublishDialog(props: { workflow: Workflow; place: string; say: (text: string) => void; onClose: () => void; onPublished: () => void; onPermissions: () => void }) {
  const { t, language } = useKnown();
  const { workflow } = props;
  const trigger = workflow.definition?.trigger ?? {};
  const [title, setTitle] = useState(workflow.title);
  const [about, setAbout] = useState(workflow.description);
  const [usable, setUsable] = useState(workflow.usable ?? "everyone");
  const [outside, setOutside] = useState(workflow.outside ?? false);
  const offered = useRules(HOME).workflowsOutside && usable !== "managers";
  const picture = usePicture(workflow);
  const [going, setGoing] = useState(false);
  // Published: where it is started from ("" for what starts by itself).
  const [done, setDone] = useState<ReturnType<typeof publishedAt> | null>(null);
  const publish = async () => {
    setGoing(true);
    const named = await act("workflows.update", { workflow_id: workflow.id, title: title.trim(), description: about.trim(), usable, ...(offered ? { outside: String(outside) } : {}) });
    const answer = named ? await acted("workflows.publish", { workflow_id: workflow.id }) : null;
    setGoing(false);
    if (!answer?.ok) return;
    props.onPublished();
    setDone(publishedAt(answer));
  };
  if (done) return <Published workflow={{ ...workflow, title: title.trim(), description: about.trim(), image: picture.image }} {...done} say={props.say} onClose={props.onClose} />;
  const at = trigger.type === "schedule" ? startMoment(trigger) : null;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfPublishTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfPublishTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dim">{t("wfPublishCheck")}</p>
        <ShutOut kept={workflow} onClose={props.onClose} />
        <DetailsFields picture={picture} title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        <h3 className="m-wf-publish-part">{t("wfPermissions")}</h3>
        <WhoField place={props.place} value={usable} onChange={setUsable} />
        {usable === "chosen" && <p className="m-dim">{t("wfChosenInPermissions")}</p>}
        {offered && <OutsideCheck on={outside} onChange={setOutside} />}
        {at && at.getTime() > Date.now() && <p className="m-dim m-wf-next">{t("wfRunsNext", { when: whenLabel(t, language, at) })}</p>}
        <button type="button" className="m-link-button m-wf-more-permissions" onClick={props.onPermissions}>{t("wfMorePermissions")}</button>
        {trigger.type === "link" && <Preview workflow={{ title: title || t("wfUntitled"), description: about, image: picture.image }} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={going || !title.trim()} onClick={() => void publish()}>{t("wfPublish")}</button>
        </div>
      </div>
    </Over>
  );
}

function OutsideCheck(props: { on: boolean; onChange: (on: boolean) => void }) {
  const { t } = useKnown();
  return (
    <label className="m-wf-check">
      <input type="checkbox" checked={props.on} onChange={(event) => props.onChange(event.target.checked)} />
      <span>{t("wfOutsideToo")}</span>
    </label>
  );
}

function WhoField(props: { place: string; value: NonNullable<Workflow["usable"]>; onChange: (value: NonNullable<Workflow["usable"]>) => void }) {
  const { t } = useKnown();
  return (
    <div className="m-wf-field">
      <span>{t("wfWhoMayUse")}</span>
      <SelectField label={t("wfWhoMayUse")} value={props.value} onChange={(value) => props.onChange(value as "everyone")} options={[
        { value: "everyone", label: t("wfEveryoneIn", { place: props.place }) }, { value: "chosen", label: t("wfChosenPeople") }, { value: "managers", label: t("wfOnlyManagers") },
      ]} />
    </div>
  );
}

/** How it will show, under its words. */
function Preview(props: { workflow: { title: string; description: string; image?: string } }) {
  const { t } = useKnown();
  return (
    <div className="m-wf-field">
      <span>{t("wfPreview")}</span>
      <small className="m-dim">{t("wfPreviewAbout")}</small>
      <Card workflow={props.workflow} />
    </div>
  );
}

/** A workflow's picture, name and what it says of itself ("워크플로 세부정보"), from its builder's head. */
export function DetailsDialog(props: { workflow: Workflow; onClose: () => void; onKeep: (next: Partial<Workflow>) => void }) {
  const { t } = useKnown();
  const { workflow } = props;
  const [title, setTitle] = useState(workflow.title);
  const [about, setAbout] = useState(workflow.description);
  const picture = usePicture(workflow);
  const { image } = picture;
  const changed = title.trim() !== workflow.title || about.trim() !== workflow.description || image !== (workflow.image ?? "");
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfDetails")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfDetails")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <DetailsFields picture={picture} title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        <Preview workflow={{ title: title || t("wfUntitled"), description: about, image }} />
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!title.trim()} onClick={() => (changed ? props.onKeep({ title: title.trim(), description: about.trim(), image }) : props.onClose())}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

/** Who edits, starts and copies a workflow ("권한"). */
export function PermissionsDialog(props: { workflow: Workflow; place: string; onClose: () => void; onSaved: () => void }) {
  const known = useKnown();
  const { t } = known;
  const { workflow } = props;
  const [managers, setManagers] = useState(workflow.managers ?? []);
  const [chosen, setChosen] = useState(workflow.chosen ?? []);
  const [usable, setUsable] = useState(workflow.usable ?? "everyone");
  const [copyable, setCopyable] = useState(workflow.copyable ?? "everyone");
  // Whether connected organizations find and run it too, where the workspace lets them.
  const [outside, setOutside] = useState(workflow.outside ?? false);
  const offered = useRules(HOME).workflowsOutside && usable !== "managers";
  const save = async () => {
    const went = await act("workflows.update", { workflow_id: workflow.id, managers: managers.join(","), chosen: JSON.stringify(usable === "chosen" ? chosen : []), usable, copyable,
      ...(offered ? { outside: String(outside) } : {}) });
    if (went) props.onSaved();
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfPermissions")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfPermissions")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-wf-field">
          <span>{t("wfManagers")}</span>
          <PeoplePicker t={t} label={t("wfManagers")} placeholder={t("wfPickPeople")} choices={known.people} picked={managers} onPick={setManagers} />
          <small className="m-dim">{t("wfManagersHelp")}</small>
        </div>
        <WhoField place={props.place} value={usable} onChange={setUsable} />
        {usable === "chosen" && <PeoplePicker t={t} label={t("wfChosenPeople")} placeholder={t("wfPickPeople")} choices={known.people} picked={chosen} onPick={setChosen} />}
        {offered && (
          <OutsideCheck on={outside} onChange={setOutside} />
        )}
        <div className="m-wf-field">
          <span>{t("wfWhoMayCopy")}</span>
          <SelectField label={t("wfWhoMayCopy")} value={copyable} onChange={(value) => setCopyable(value as "everyone")}
            options={[{ value: "everyone", label: t("wfEveryoneUses") }, { value: "managers", label: t("wfOnlyManagers") }]} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={managers.length === 0 || (usable === "chosen" && chosen.length === 0)} onClick={() => void save()}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
