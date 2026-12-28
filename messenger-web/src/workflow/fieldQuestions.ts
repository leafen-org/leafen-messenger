// The questions a form asks a list's fields by ("다른 단계에서 필드 가져오기", a
// list's "양식" starter): each of the kind its field holds.
import { many } from "../list/model";
import type { ListColumn } from "./context";
import { newID, type Question } from "./model";

// The fields a form can't ask: the list fills them, or no answer of a form's is what they hold.
const UNASKED = ["created_by", "last_edited_by", "created_time", "last_edited_time", "vote", "attachment", "message", "reference", "canvas", "checkbox", "completed", "todo_completed"];
// The question a field is asked by.
const ASKED: Record<string, Question["type"]> = {
  number: "number", rating: "number", date: "date", due_date: "date", todo_due_date: "date", select: "select", multi_select: "multi_select",
  user: "user", assignee: "user", todo_assignee: "user", channel: "channel", rich_text: "rich_text",
};
const SEVERAL: Record<string, Question["type"]> = { select: "multi_select", user: "users", channel: "channels" };

const optionsOf = (column: ListColumn) => (column.options?.choices ?? []).map((choice) => choice.label);
/** The fields of a list a form asks: those its screen shows, a choice's once it has any. */
export const askable = (columns: ListColumn[]) =>
  columns.filter((column) => !column.hidden && !UNASKED.includes(column.type) && (!["select", "multi_select"].includes(column.type) || optionsOf(column).length > 0));

/** The question a field is asked by, none it can't go without. */
export function asked(column: ListColumn): Question {
  const one = ASKED[column.type] ?? "short";
  const type = many(column) ? (SEVERAL[one] ?? one) : one;
  return { id: newID("q"), label: column.name, type, required: false, ...(type === "select" || type === "multi_select" ? { options: optionsOf(column) } : {}) };
}
