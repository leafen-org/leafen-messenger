// Canvases, lists and workflows by their links: which a text names, and what
// a card shows of one — its name and how it begins, a workflow's what it says
// of itself —, read once for every place that shows it and again as it changes.
import { useEffect, useRef, useState } from "react";

import { ownAddress } from "./address";
import { callMethod, list } from "./api";
import { beginning } from "./canvasBeginning";
import { useLive } from "./liveBus";
import type { Column, Item, View } from "./list/model";
import { watch } from "./watching";

export type GivenLink = { kind: "canvas" | "list" | "workflow" | "section"; id: string; part?: string; origin?: string };

// The most cards under one message.
const MOST = 3;

/** The canvases, lists, workflows and shared sections links name, each once, the first few. */
export function givenIn(links: string[]): GivenLink[] {
  const found: GivenLink[] = [];
  for (const link of links) {
    const at = ownAddress(link);
    const id = at.kind === "shortcut" ? at.link : at.kind === "canvas" || at.kind === "list" || at.kind === "section" ? at.id : "";
    if (!id || found.some((one) => one.id === id) || found.length === MOST) continue;
    const origin = "origin" in at && at.origin ? { origin: at.origin } : {};
    found.push(at.kind === "shortcut" ? { kind: "workflow", id, ...origin } : at.kind === "section" ? { kind: "section", id }
      : { kind: at.kind as "canvas" | "list", id, part: at.kind === "canvas" ? at.section : at.kind === "list" ? at.item : undefined, ...origin });
  }
  return found;
}

export type GivenCard =
  | { title: string; begins: string }
  | { title: string; columns: Column[]; views: View[]; tasks: boolean; items: Item[]; count: number }
  | { title: string; workflow: string; description: string; image?: string; trigger?: string; link?: string; origin?: string };

// How many of a list's items a card draws; those read for them, some being others' subtasks.
const ITEMS = 3;
const READ = 12;
// How long a card waits for more changes before it is read again: of its list's items, of its canvas's words.
const SOON = { list: 500, canvas: 2000 };

async function readCard(one: GivenLink): Promise<GivenCard | null> {
  // A shared section's is each reader's own, kept as it is now (sharedSections.ts).
  if (one.kind === "section") return null;
  if (one.kind === "workflow") {
    // One of another server's is asked there, and started there.
    const answer = await callMethod("workflows.info", { link: one.id, ...(one.origin ? { origin: one.origin } : {}) });
    const workflow = answer.ok ? (answer.workflow as { id: string; title: string; description?: string; image?: string; trigger?: string }) : null;
    return workflow && { title: workflow.title, workflow: workflow.id, description: workflow.description ?? "", image: workflow.image, trigger: workflow.trigger,
      ...(one.origin ? { link: one.id, origin: one.origin } : {}) };
  }
  // One of another server's is met there by its link's address, and read by way of here from then on.
  const from: Record<string, string> = one.origin ? { origin: one.origin } : {};
  if (one.kind === "canvas") {
    const answer = await callMethod("canvases.getContent", { canvas_id: one.id, content_type: "html", ...from });
    if (!answer.ok) return noted(one, answer.error);
    return { title: String(answer.title ?? ""), begins: beginning(String(answer.content ?? "")) };
  }
  if (one.origin && !(await callMethod("slackLists.info", { list_id: one.id, ...from })).ok) return null;
  // Read with its first items: shown on a card, it isn't opened yet (slackLists.info notes that).
  const answer = await callMethod("slackLists.items.list", { list_id: one.id, bare: "true", limit: String(READ), include_list: "true" });
  if (!answer.ok) return noted(one, answer.error);
  const about = answer.list;
  if (!about) return null;
  const { schema, views, todo_mode } = about.list_metadata;
  const items = (list<Item>(answer, "items") ?? []).filter((item) => !item.parent_record_id).slice(0, ITEMS).map((item) => ({ ...item, cells: item.cells ?? {} }));
  return { title: about.title ?? "", columns: schema, views, tasks: todo_mode, items, count: about.item_count ?? about.list_limits.row_count };
}

// Those that aren't there because they were deleted, not for the reader's having no part in them.
const deleted = new Set<string>();

async function noted(one: GivenLink, why: string): Promise<null> {
  if (/_not_found$/.test(why) && !one.origin) {
    const answer = await callMethod("files.info", { file: one.id });
    if (!answer.ok && answer.error === "file_deleted") deleted.add(one.id);
  }
  return null;
}

/** Whether one read as nothing (useGivenCard's null) was deleted. */
export const wasDeleted = (one: GivenLink) => deleted.has(one.id);

const read = new Map<string, GivenCard | null>();
const asking = new Map<string, Promise<GivenCard | null>>();

export function cardOf(one: GivenLink): Promise<GivenCard | null> {
  let asked = asking.get(one.id);
  if (!asked) {
    asked = readCard(one).then((card) => (card && deleted.delete(one.id), read.set(one.id, card), asking.delete(one.id), card));
    asking.set(one.id, asked);
  }
  return asked;
}

/** Whether one was read here for the reader: another server's link then opens here, not there. */
export const isReadHere = (id: string) => Boolean(read.get(id));

/** A canvas's or a list's card: null where there is none to show the
 * reader, undefined until it is read. */
export function useGivenCard(one: GivenLink): GivenCard | null | undefined {
  const [card, setCard] = useState(() => read.get(one.id));
  useEffect(() => {
    let here = true;
    void cardOf(one).then((now) => here && setCard(now));
    return () => void (here = false);
  }, [one.id]);
  // A list's items and how a canvas begins are followed while a card shows them; many changed at once are read together.
  const followed = one.kind === "list" || one.kind === "canvas" ? one.kind : undefined;
  useEffect(() => (followed ? watch(one.id, true) : undefined), [followed, one.id]);
  const timer = useRef(0);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const soon = (wait: number) => {
    timer.current ||= window.setTimeout(() => {
      timer.current = 0;
      // After one being read already, which may have missed the last change.
      void Promise.resolve(asking.get(one.id)).then(() => cardOf(one)).then(setCard);
    }, wait);
  };
  useLive((event) => {
    if ((event.type === "file_change" || event.type === "file_deleted") && event.file_id === one.id) void cardOf(one).then(setCard);
    else if (followed && (event.type === "hello" || (event.type === "canvas_changed" && event.file_id === one.id)
      || ((event.type === "list_items_changed" || event.type === "list_changed") && event.list_id === one.id))) soon(SOON[followed]);
  });
  return card;
}
