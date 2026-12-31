// A list of words an app's pages keep in its manifest: scopes, events, addresses.
import { useState } from "react";

import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";
import * as I from "../../icons";
import type { PageProps } from "./parts";

/** A list of words kept in the manifest — scopes, events, addresses —, each
 * taken out by its own button, one more added by typing it; one that must
 * stay (kept) can't be taken out. */
export function WordList({ t, label, words, off, onChange, placeholder, kept }: {
  t: PageProps["t"]; label: string; words: string[]; off: boolean; placeholder?: string; onChange: (words: string[]) => void; kept?: (word: string) => boolean;
}) {
  const [typed, setTyped] = useState("");
  const add = () => {
    const word = typed.trim();
    if (word && !words.includes(word)) onChange([...words, word]);
    setTyped("");
  };
  return (
    <div className="m-app-words">
      {words.length > 0 ? (
        <ul className="m-app-word-list">
          {words.map((word) => (
            <li key={word}>
              <code>{word}</code>
              <button type="button" className="m-icon-button" aria-label={t("orgPlaceTakeOut", { workspace: word })} disabled={off || kept?.(word)}
                onClick={() => onChange(words.filter((one) => one !== word))}><I.Trash size={14} /></button>
            </li>
          ))}
        </ul>
      ) : <p className="m-dim">{t("appListEmpty")}</p>}
      <div className="m-app-row">
        <input aria-label={label} value={typed} placeholder={placeholder} onChange={(event) => setTyped(event.target.value)} onKeyDown={(event) => fieldEnter(event) && (event.preventDefault(), add())} />
        <button type="button" className="m-plain" disabled={off || !typed.trim()} onClick={add}>{label}</button>
      </div>
    </div>
  );
}
