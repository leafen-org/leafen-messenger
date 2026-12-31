// What a channel may be named: lower-case letters of any script, digits, hyphens and
// underscores, as the server has it. A code channel goes by its session's title
// instead, which may be none of that.

/** A name as the dialog making a channel makes it while one types. */
export function channelName(typed: string): string {
  return typed.toLowerCase().replace(/\s/g, "-").slice(0, 80);
}

/** Whether a channel may be made by a name as it is. */
export const namesChannel = (name: string) => /^[\p{Ll}\p{Lo}\p{Lm}\p{M}\p{N}_-]{1,80}$/u.test(name);
