// The keys a sentence names ("⌘ F와 ⌘ G로 메신저 검색"), each in a chip of its
// own: put where the sentence has them (sentencePlaces), so every language sets
// them in its own order. One whose words still spell them out shows those.
import { KeyCap } from "@leafen/shared-web/keyCap";
import { Fragment } from "react";

/** A press: its keys one after another, or with a + between them (plus), in their order from the left in every language. */
export function Keys({ keys, plus }: { keys: string[]; plus?: boolean }) {
  return (
    <span className="m-keys" dir="ltr">
      {keys.map((key, at) => <Fragment key={key}>{at > 0 && (plus ? " + " : " ")}<KeyCap className="m-pref-chip" name={key} /></Fragment>)}
    </span>
  );
}
