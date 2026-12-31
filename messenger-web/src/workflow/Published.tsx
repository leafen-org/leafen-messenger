// A workflow just published: its link and a channel to have it in, or a
// picture of what starts it by itself; and its card, as a message with its link
// shows it.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { useChannelMay } from "../accountMay";
import { act, sayDone } from "../act";
import { useActsIn } from "../adminPlaces";
import { Over } from "../Confirm";
import { GuideLink } from "../guide";
import * as I from "../icons";
import { simpleNow } from "../oneAtATime";
import { openInSplit } from "../splitView";
import { aboutWorkflow } from "./aboutWorkflow";
import { Confetti } from "./Confetti";
import { useKnown } from "./context";
import { PickOne } from "./fields";
import type { Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { ShutOut, type Kept } from "./ShutOut";
import { StartsOn, startsItself, startSign } from "./StartsOn";
import { startLine } from "./startWords";
import { WorkflowMark } from "./WorkflowMark";
import "./publish.css";

/** Where one published is started ("" for what starts by itself), the address its card goes by in messages, and the channels it can't post in. */
export const publishedAt = (answer: { link?: string; webhook?: string; trigger_id?: string } & Kept) =>
  ({ kept: { shut_out: answer.shut_out, held_back: answer.held_back }, link: answer.link ?? "", webhook: answer.webhook ?? "", share: answer.trigger_id ? `/messenger/shortcuts/${answer.trigger_id}` : (answer.link ?? "") });

/** A workflow as a message with its link shows it. */
export function Card(props: { workflow: { title: string; description: string; image?: string; trigger?: string }; onStart?: () => void }) {
  const { t } = useKnown();
  return (
    <div className="m-wf-shown">
      <WorkflowMark workflow={props.workflow} size={36} />
      <span><strong>{props.workflow.title}</strong><small><StartsOn t={t} trigger={props.workflow.trigger} then={aboutWorkflow(t, props.workflow)} /></small></span>
      {!startsItself(props.workflow.trigger) && <button type="button" className="m-green m-small" disabled={!props.onStart} onClick={props.onStart}>{t("wfStart")}</button>}
    </div>
  );
}

/** What is said of a workflow as it is published: where it is started, and a channel to have it. */
export function Published(props: ReturnType<typeof publishedAt> & { workflow: Workflow; say: (text: string) => void; onClose: () => void }) {
  const known = useKnown();
  const { t } = known;
  const [channel, setChannel] = useState("");
  const may = useChannelMay(useActsIn(channel));
  // Featured there too, its button in the channel's message box.
  const [feature, setFeature] = useState(false);
  const [sharing, setSharing] = useState(false);
  const [going, setGoing] = useState(false);
  if (sharing) return <ShareDialog workflow={props.workflow} link={props.share} say={props.say} onClose={props.onClose} />;
  const address = `${linkOrigin()}${props.link || props.webhook}`;
  const title = t("wfPublished", { name: props.workflow.title });
  const names = (value: string) => known.names[value] ?? known.channels.find((one) => one.id === value)?.name ?? known.fileTitles[value] ?? value;
  // Bookmarked in the channel's Workflows tab, and featured when asked; the tab then stands open beside.
  const add = async () => {
    const what = { channel_id: channel, trigger_ids: props.link.split("/").at(-1)! };
    setGoing(true);
    const went = (await act("workflows.bookmarks.add", what)) && (!feature || (await act("workflows.featured.add", what)));
    setGoing(false);
    if (!went) return;
    props.onClose();
    if (simpleNow()) sayDone(t("wfAddedThere", { channel: names(channel) }));
    else openInSplit({ kind: "conversation", id: channel, tab: "workflows" });
  };
  const trigger = props.workflow.definition?.trigger ?? {};
  const Sign = startSign(trigger.type);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <Confetti />
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {(props.link || props.webhook) && (
          <div className="m-wf-field">
            <span>{t(props.link ? "wfLinkWord" : "wfWebAddress")}</span>
            <div className="m-wf-row">
              <input readOnly value={address} onFocus={(event) => event.target.select()} />
              <button type="button" className="m-plain" onClick={() => void copyText(address).then((copied) => copied && props.say(t("linkCopied")))}>{t("copyLink")}</button>
            </div>
            <small className="m-dim">{t(props.link ? "wfLinkHelp" : "wfKeepAddress")}</small>
          </div>
        )}
        {props.link ? (
          <>
            {may("manage_channel_workflows") && (
              <div className="m-wf-field">
                <span>{t("wfAddToChannel")}</span>
                <PickOne label={t("wfAddToChannel")} placeholder={t("wfPickChannel")} choices={known.channels} value={channel} onPick={setChannel} />
              </div>
            )}
            {channel && (
              <label className="m-wf-check">
                <input type="checkbox" checked={feature} onChange={(event) => setFeature(event.target.checked)} />
                <span>{t("wfFeatureInChannel")}<small>{t("wfFeatureInChannelHelp")}</small></span>
              </label>
            )}
            <Card workflow={props.workflow} />
          </>
        ) : (
          <figure className="m-wf-started">
            <span aria-hidden="true"><i><Sign size={28} /></i><b /><WorkflowMark workflow={props.workflow} size={56} /><b /><i><I.Check size={28} /></i></span>
            <figcaption>{startLine(t, known.language, trigger, names)}</figcaption>
          </figure>
        )}
        <ShutOut kept={props.kept} onClose={props.onClose} />
        <p><GuideLink to="workflows" marked>{t("wfLearnManage")}</GuideLink></p>
        <div className="m-modal-buttons">
          {props.share && <button type="button" className="m-plain" onClick={() => setSharing(true)}>{t("share")}</button>}
          {channel
            ? <button type="button" className="m-green" disabled={going} onClick={() => void add()}>{t("wfAddThere")}</button>
            : <button type="button" className="m-green" onClick={props.onClose}>{t("doneWord")}</button>}
        </div>
      </div>
    </Over>
  );
}
