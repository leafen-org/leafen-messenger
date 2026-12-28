// A day, a time or a number half written in the browser's own field — a month
// with no day — reads as empty: kept then, it would clear what was there, or
// ask for everything where a part was meant. A window that isn't a form, whose
// fields the browser looks at by itself, asks here before it keeps them.

/** Whether something half written stands in a window's fields; the browser says so at the first of them. */
export function halfWritten(within: Element | null | undefined): boolean {
  const field = [...(within?.querySelectorAll("input") ?? [])].find((one) => one.validity.badInput);
  field?.reportValidity();
  return Boolean(field);
}
