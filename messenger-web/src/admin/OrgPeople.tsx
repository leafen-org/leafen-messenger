// The organization's people (Workspaces › Organization members), for its owners
// and administrators where it has several workspaces: what each is in all of it,
// which workspaces they are in, and, in a person's menu, what the reader may make
// them (the server says which) — its primary owner handing it on in their own.
import { useState } from "react";

import { useLive } from "../liveBus";
import * as I from "../icons";
import { useOrgStanding } from "../orgAdmin";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { act, callMethod, list, nextCursor } from "./adminCalls";
import { AdminHead, type AdminShared } from "./AdminPage";
import { FindBox } from "./FindBox";
import { FilterGroup, TableFilter } from "./TableTools";
import type { OrgMember } from "../adminMembersWire.generated";
import "./orgPeople.css";

type Role = OrgMember["role"];

const ROLES: Record<Role, Word> = { primary_owner: "orgPrimaryOwner", owner: "orgOwner", admin: "orgAdmin", member: "roleMember" };
// What of one workspace alone is more than theirs in the organization.
const THERE: Record<string, Word> = { primary_owner: "rolePrimaryOwner", owner: "roleOwner", admin: "roleAdmin", multi_channel_guest: "roleGuest", single_channel_guest: "roleSingleGuest" };
const MADE: Record<string, [string, Word]> = {
  owner: ["admin.users.setOwner", "orgMadeOwner"], admin: ["admin.users.setAdmin", "orgMadeAdmin"], member: ["admin.users.setRegular", "orgMadeMember"],
};
const makes = (one: OrgMember, to: Role): Word => (to === "owner" ? "orgMakeOwner" : to === "admin" ? "orgMakeAdmin" : one.role === "owner" ? "orgEndOwner" : "orgEndAdmin");

/** What someone is in a workspace beside what they are in all of it: a workspace
 * of their own, or one they are a guest of. */
const beside = (one: OrgMember, role: string): Word | undefined =>
  role === "primary_owner" ? (one.role === "primary_owner" ? undefined : THERE[role]) : role.endsWith("_guest") || one.role === "member" || (one.role === "admin" && role === "owner") ? THERE[role] : undefined;

export default function OrgPeople(props: AdminShared) {
  const { t, say } = props;
  const standing = useOrgStanding(true);
  const [find, setFind] = useState("");
  const [only, setOnly] = useState(new Set<string>());
  const [menu, setMenu] = useState("");
  const wanted = find.trim();
  const [count, setCount] = useState(0);
  const read = useRead<OrgMember>(`org-people|${only.size}|${wanted}`, async (cursor) => {
    const answer = await callMethod("admin.organization.members", { query: wanted, ...(only.has("leads") ? { leads: "true" } : {}), ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    setCount(answer.total_count);
    return { items: list(answer, "members") ?? [], next: nextCursor(answer) };
  });
  useLive((event) => {
    if (event.type === "user_change" || event.type === "team_join" || event.type === "workspace_changed") read.reload();
  });
  const make = async (one: OrgMember, to: Role) => {
    setMenu("");
    const [method, said] = MADE[to]!;
    // Refused, what they are now may be why.
    if (await act(method, { team_id: standing?.enterprise_id ?? "", user_id: one.id })) say(t(said, { name: one.name }));
    read.reload();
  };
  const hands = (one: OrgMember) => one.id === props.me && Boolean(standing?.can_transfer);
  return (
    <>
      <AdminHead title={t("orgPeople")} help={t(standing?.is_owner ? "orgPeopleHelp" : "orgPeopleRead")} />
      <div className="m-admin-bar">
        <span>{read.known && t(only.size > 0 || wanted ? "filteredCount" : "memberCount", { count })}</span>
        <span className="m-admin-bar-gap" />
        <TableFilter t={t} count={only.size} onReset={() => setOnly(new Set())}>
          <FilterGroup title={t("orgRole")} chosen={only} onChange={setOnly} choices={[["leads", t("orgLeads")]]} />
        </TableFilter>
        <FindBox said={t("adminFindMember")} value={find} onChange={setFind} />
      </div>
      <div className="m-admin-table m-admin-rows m-org-people">
        <table>
          <thead><tr><th>{t("adminName")}</th><th /><th>{t("orgRole")}</th><th>{t("adminWorkspaces")}</th><th>{t("adminEmail")}</th><th>{t("adminMemberId")}</th></tr></thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id}>
                <td><span className="m-admin-who"><Avatar name={one.name} size={20} id={one.id} /> {one.name}</span></td>
                <td>
                  <span className="m-menu-holder">
                    {(one.may.length > 0 || hands(one)) && (
                      <button type="button" className="m-icon-button" aria-label={t("adminActionsFor", { name: one.name })} aria-haspopup="menu" aria-expanded={menu === one.id} onClick={() => setMenu(one.id)}><I.Dots size={16} /></button>
                    )}
                    {menu === one.id && (
                      <Under label={t("adminActionsFor", { name: one.name })} onClose={() => setMenu("")}>{() => <>
                        {hands(one) && <button type="button" role="menuitem" onClick={() => props.onPart("orgTransferOwnership")}>{t("orgTransfer")}</button>}
                        {one.may.map((to) => (
                          <button key={to} type="button" role="menuitem" className={to === "member" ? "m-danger" : undefined} onClick={() => void make(one, to)}>{t(makes(one, to))}</button>
                        ))}
                      </>}</Under>
                    )}
                  </span>
                </td>
                <td>{t(one.is_frontline ? "frontlineWord" : ROLES[one.role])}</td>
                <td className="m-org-people-in">
                  {one.teams.map((team) => {
                    const more = beside(one, team.role);
                    return <span key={team.id}>{team.name}{more && <small className="m-dim"> {t(more)}</small>}</span>;
                  })}
                </td>
                <td>{one.email}</td>
                <td>{one.id}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("membersFailed")} />
        {read.known && read.items.length === 0 && !read.why && <p className="m-empty">{t("kitNone")}</p>}
      </div>
    </>
  );
}
