// What another organization's people may do in a channel shared with them —
// post and bring their coworkers in, or only post —, chosen as they are
// invited (OutsideSteps.tsx) and, later, among the channel's organizations
// (ChannelOrganizations.tsx).
import type { Words } from "./words";

export function OutsidePermission({ t, legend, limited, onLimited }: { t: Words; legend: string; limited: boolean; onLimited: (limited: boolean) => void }) {
  return (
    <fieldset className="m-steps-set">
      <legend>{legend}</legend>
      <Choice on={!limited} pick={() => onLimited(false)} title={t("connectPermFull")} about={t("connectPermFullAbout")} />
      <Choice on={limited} pick={() => onLimited(true)} title={t("connectPermPost")} about={t("connectPermPostAbout")} />
    </fieldset>
  );
}

function Choice(props: { on: boolean; pick: () => void; title: string; about: string }) {
  return (
    <label className="m-steps-choice">
      <input type="radio" name="outside-permission" checked={props.on} onChange={props.pick} />
      <span><strong>{props.title}</strong><br /><span className="m-dim">{props.about}</span></span>
    </label>
  );
}
