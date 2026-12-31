// The page handing the workspace, or the whole organization of several (org), on
// to another primary owner: what it means at the left, whom at the right, and
// then the person proves again that it is them, in the window every service
// shares (shared-web/reauthWindow).
import { useEffect, useState } from "react";
import { askReauth } from "@leafen/shared-web/reauthWindow";
import { REAUTH_REQUIRED } from "@leafen/shared-web/reauth";

import { callMethod, callProven, list, nextCursor } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { noted } from "../namesSaid";
import { apartIn } from "../peopleNames";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import type { Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

const FULL = ["owner", "admin", "member"];

type Heirs = { why: string } | { action: string; people: Choice[] };

// A full member of the workspace with an account here: not a guest, one who left, or one invited who hasn't come.
async function ofWorkspace(t: Words, me: string): Promise<Heirs> {
  const [mine, members] = await Promise.all([callMethod("admin.workspace.ownership"), callMethod("admin.users.list")]);
  if (!mine.ok) return { why: whyWords(t, mine.error) };
  if (!mine.can_transfer) return { why: t("ownTransferOwner") };
  if (!members.ok) return { why: whyWords(t, members.error) };
  const may = (list(members, "users") ?? []).filter((one) => one.id !== me && one.is_active && !one.is_invited_user && FULL.includes(one.role));
  return { action: mine.action ?? "", people: may.map((one) => ({ id: one.id, name: one.full_name || one.username || one.id, note: one.email })) };
}

// Those of the organization the server says it may be handed on to.
async function ofOrganization(t: Words): Promise<Heirs> {
  const mine = await callMethod("admin.organization.standing");
  if (!mine.ok) return { why: whyWords(t, mine.error) };
  if (!mine.can_transfer) return { why: t("why_not_org_primary_owner") };
  const people: Choice[] = [];
  for (let cursor = "", more = true; more; more = Boolean(cursor)) {
    const answer = await callMethod("admin.organization.members", { limit: "1000", ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: whyWords(t, answer.error) };
    people.push(...(list(answer, "members") ?? []).filter((one) => one.can_own).map((one) => ({ id: one.id, name: one.name, note: one.email })));
    cursor = nextCursor(answer);
  }
  return { action: mine.action ?? "", people };
}

export default function TransferOwnership({ t, language, workspace, me, say, onPart, org }: AdminShared & { org?: boolean }) {
  const back = () => onPart(org ? "orgPeople" : "members");
  const [people, setPeople] = useState<Choice[] | null>(null);
  const [action, setAction] = useState("");
  const [to, setTo] = useState<string[]>([]);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void (org ? ofOrganization(t) : ofWorkspace(t, me)).then((heirs) => {
      if ("why" in heirs) return setWhy(heirs.why);
      setAction(heirs.action);
      setPeople(heirs.people);
    });
  }, [t, me, org]);
  // Two of one name are told apart where it is asked and said done, as in the list.
  const heir = people?.find((one) => one.id === to[0]);
  const apart = heir ? apartIn(heir, people!) : "";
  const name = apart ? noted(heir!.name, apart) : (heir?.name ?? "");
  const hand = async () => {
    const proof = await askReauth({ action, title: t(org ? "orgTransferAsk" : "ownTransferAsk", { name }), words: t("ownTransferForGood"), confirm: t("ownTransferYes"), danger: true, language });
    if (proof === null) return;
    setGoing(true);
    setWhy("");
    const answer = await callProven(org ? "admin.organization.transferOwnership" : "admin.workspace.transferOwnership", { user_id: to[0]! }, proof);
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error === REAUTH_REQUIRED ? t("ownTransferAgain") : whyWords(t, answer.error));
    say(t(org ? "orgTransferred" : "ownTransferred", { name }));
    back();
  };
  return (
    <>
      <AdminHead title={t(org ? "orgTransfer" : "ownTransfer")} />
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {people && (
        <section className="m-transfer-card">
          <div>
            <h2>{t("ownTransferForGood")}</h2>
            <p>{t("ownTransferNow")}</p>
            <p>{org ? t("orgTransferMeans") : t("ownTransferMeans", { workspace })}</p>
          </div>
          <div>
            <div className="m-wf-field">
              <span>{t("ownTransferTo")}</span>
              <PeoplePicker t={t} label={t("ownTransferTo")} placeholder={t("findMembers")} choices={people} picked={to} opens onPick={(ids) => setTo(ids.slice(-1))} />
              {people.length === 0 && <small className="m-dim">{t("ownTransferNobody")}</small>}
            </div>
            <div className="m-delete-buttons">
              <button type="button" className="m-red" disabled={to.length === 0 || going} onClick={() => void hand()}>{t("ownTransferYes")}</button>
              <button type="button" className="m-outline" onClick={back}>{t("cancel")}</button>
            </div>
          </div>
        </section>
      )}
    </>
  );
}
