// Where a manifest is written: in JSON or YAML by its tabs, its lines numbered
// and folded in the room there is, its names and values in colors of their own,
// and those with something wrong underlined and marked with what it is.
import { memo } from "react";

import { sayWhy } from "../act";
import { callMethod } from "../api";
import type { Words } from "../words";
import { problemSaid } from "./manifestSaid";
import { lineOf, partsOf, writtenIn, written, type WrittenIn } from "./manifestWords";
import type { Problem } from "./model";

/** The manifest's words in the other of the two: JSON as it is read here,
 * YAML as the server reads it; null where they can't be read. */
async function turned(words: string, as: WrittenIn): Promise<string | null> {
  if (as === "yaml") {
    try {
      return written(JSON.parse(words), as);
    } catch {
      return null;
    }
  }
  const answer = await callMethod("apps.manifest.validate", { manifest: words });
  if (answer.ok) return answer.manifest ? written(answer.manifest, as) : null;
  if (!(answer as { errors?: Problem[] }).errors) sayWhy(answer.error);
  return null;
}

/** The two it is written in, the one it is in chosen; one with errors stays in its own. */
export function ManifestKinds({ t, words, wrong, onTurn }: { t: Words; words: string; wrong: boolean; onTurn: (words: string, as: WrittenIn) => void }) {
  const now = writtenIn(words);
  return (
    <div className="m-tabs" role="tablist" aria-label={t("appManifestHead")}>
      {(["json", "yaml"] as const).map((one) => (
        <button key={one} type="button" role="tab" aria-selected={one === now} disabled={wrong && one !== now}
          onClick={() => one !== now && void turned(words, one).then((next) => next !== null && onTurn(next, one))}>{one.toUpperCase()}</button>
      ))}
    </div>
  );
}

// A line as it is drawn: its number, and its words over the ones written in the field, which are only taken there.
const Line = memo(function Line({ line, at, as, wrong }: { line: string; at: number; as: WrittenIn; wrong?: string }) {
  const start = line.length - line.trimStart().length;
  return (
    <li data-wrong={wrong !== undefined || undefined}>
      <b title={wrong}>{at}</b>
      {line.slice(0, start)}
      <span>{partsOf(line.slice(start), as).map((part, index) => (part.kind ? <i key={index} data-kind={part.kind}>{part.words}</i> : part.words))}</span>
    </li>
  );
});

export function ManifestEditor({ t, label, words, problems, tall, onChange }: { t: Words; label: string; words: string; problems: Problem[]; tall?: boolean; onChange: (words: string) => void }) {
  const wrong = new Map<number, string[]>();
  for (const one of problems) wrong.set(lineOf(words, one), [...(wrong.get(lineOf(words, one)) ?? []), problemSaid(t, one)]);
  const as = writtenIn(words);
  return (
    <div className={tall ? "m-words-edit-field m-app-manifest m-app-manifest-tall" : "m-words-edit-field m-app-manifest"}>
      <div className="m-app-manifest-words" dir="ltr">
        <ol aria-hidden="true">
          {words.split("\n").map((line, at) => <Line key={at} line={line} at={at + 1} as={as} wrong={wrong.get(at + 1)?.join("\n")} />)}
        </ol>
        <textarea aria-label={label} aria-invalid={problems.length > 0 || undefined} spellCheck={false} value={words} onChange={(event) => onChange(event.target.value)} />
      </div>
    </div>
  );
}
