// What an app's blocks hold as they are drawn and pressed, and each press
// told to the app: a message's, a window's or a home's alike, by where they
// are (at).
import { useContext, useEffect, useMemo, useRef, useState } from "react";

import { callMethod, list } from "../api";
import type { Word } from "../words";
import type { Kit } from "./context";
import { blocksOf, holds, startState, type Element, type Group, type Option, type State } from "./model";
import { KitPlaceContext, SCREEN } from "./screen";

/** Where blocks are: a message of a conversation, one only its reader sees,
 * or a view. */
export type At = Record<string, string>;

/** What is given, by what it says: the same object for as long as it says the same, though whoever draws it makes it
 * anew each time. */
function useSaid<T>(given: T): T {
  const kept = useRef(given);
  if (kept.current !== given && JSON.stringify(kept.current) !== JSON.stringify(given)) kept.current = given;
  return kept.current;
}

const inInput = (blocks: unknown, block: string) => blocksOf(blocks).find((one) => one.block_id === block && one.type === "input");

/** held: what was written in them before, elsewhere (a window taken out of its page). */
export function useKitState(o: { at: At; blocks: unknown; errors?: Record<string, Word>; held?: State }): { kit: Kit | null; state: State } {
  const place = useContext(KitPlaceContext);
  const blocks = useSaid(o.blocks), at = useSaid(o.at);
  const [state, setState] = useState<State>(() => startState(blocksOf(blocks), o.held ?? {}, place?.channel));
  const [going, setGoing] = useState("");
  const latest = useRef(state);
  latest.current = state;
  // Changed by its app, what was written stays where it can; what stays as it was draws nothing.
  const first = useRef(true);
  useEffect(() => {
    if (first.current) first.current = false;
    else setState((now) => {
      const next = startState(blocksOf(blocks), now, place?.channel);
      return JSON.stringify(next) === JSON.stringify(now) ? now : next;
    });
  }, [blocks]);
  const later = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const kit = useMemo<Kit | null>(() => {
    if (!place) return null;
    const run = async (block: string, element: Element, more: Record<string, unknown>, held: State) => {
      setGoing(element.action_id ?? "");
      const answer = await callMethod("apps.actions.run", {
        ...at,
        action: JSON.stringify({ ...more, type: element.type, action_id: element.action_id, block_id: block }),
        state: JSON.stringify(held),
        screen: SCREEN,
      });
      setGoing("");
      if (!answer.ok) place.failed(answer.error);
    };
    return {
      ...place,
      state,
      going,
      errors: o.errors && Object.fromEntries(Object.entries(o.errors).map(([block, word]) => [block, place.t(word)])),
      hold: (block, element, value) => {
        const held = { type: element.type!, [holds(element)]: value };
        const next = { ...latest.current, [block]: { ...latest.current[block], [element.action_id ?? ""]: held } };
        latest.current = next;
        setState(next);
        // Inside an input nothing is told until it is sent in, unless the
        // app asks for it (dispatch_action); words are told by Enter, or a
        // moment after they change where the app asks that.
        const input = inInput(blocks, block);
        if (input && !input.dispatch_action) return;
        const words = element.type?.endsWith("_input") && element.type !== "file_input";
        if (words && !element.dispatch_action_config?.trigger_actions_on?.includes("on_character_entered")) return;
        clearTimeout(later.current);
        later.current = setTimeout(() => void run(block, element, held, latest.current), words ? 400 : element.type === "checkboxes" || element.type?.startsWith("multi_") ? 300 : 0);
      },
      run: (block, element, more = {}) => {
        const input = inInput(blocks, block);
        if (input && !input.dispatch_action) return;
        void run(block, element, more, latest.current);
      },
      load: async (block, action, words) => {
        const answer = await callMethod("apps.options.load", { ...at, block_id: block, action_id: action, value: words, screen: SCREEN });
        return { options: list<Option>(answer, "options") ?? [], groups: list<Group>(answer, "option_groups") ?? [], why: answer.ok ? undefined : answer.error };
      },
    };
  }, [place, state, going, blocks, o.errors, at]);
  return { kit, state };
}
