// A question asked in a window before something goes, and its answer: one
// stands at a time, another asked meanwhile answering the first no.
import { broadcast } from "./liveBus";

export function oneAsk<Asked extends object>(type: string) {
  let answer: ((go: boolean) => void) | null = null;
  return {
    ask: (asked: Asked): Promise<boolean> =>
      new Promise((resolve) => {
        answer?.(false);
        answer = resolve;
        broadcast({ type, ...asked });
      }),
    /** The reader's answer. */
    answered: (go: boolean) => {
      answer?.(go);
      answer = null;
    },
  };
}
