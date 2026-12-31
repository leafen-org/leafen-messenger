// The search box over a list of files — to pick from, the Files tab's, a
// conversation's —, with what it suggests under it as one types: finding all
// that match, which Enter does, and the files whose names hold what is typed,
// each picked as it is pressed.
import { Apart } from "@leafen/shared-web/boxFault";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { KeyCap } from "@leafen/shared-web/keyCap";
import { readsFromRight, wayOf } from "@leafen/shared-web/readingSides";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useRef, useState, type KeyboardEvent } from "react";

import { FileFace } from "./FileFace";
import { fileName, useFilesNamed } from "./filesNamed";
import * as I from "./icons";
import { marked } from "./nameMatch";
import type { Filed } from "./readFiles";
import { Catch, Drawn } from "./Under";
import type { Words } from "./words";

// How many files it names.
const MOST = 5;

export function FileFind(props: {
  t: Words;
  // What the box asks for, and which files it finds among (files.list's arguments): any by themselves.
  label?: string;
  among?: Record<string, string>;
  still?: boolean;
  // What its list is found by already, as the box is drawn anew.
  found?: string;
  onFind: (words: string) => void;
  onPick: (file: Filed) => void;
}) {
  const { t, label = t("searchFiles") } = props;
  const [typed, setTyped] = useState(props.found ?? "");
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState(0);
  const box = useRef<HTMLInputElement>(null);
  const words = typed.trim(), wanted = words.toLowerCase();
  const named = useFilesNamed(t, words, props.among).slice(0, MOST);
  const shows = open && words !== "";
  const at = Math.min(chosen, named.length);
  const type = (next: string) => {
    setTyped(next);
    setChosen(0);
    setOpen(true);
    if (!next.trim()) props.onFind("");
  };
  const take = (row: number) => {
    setOpen(false);
    if (row > 0) props.onPick(named[row - 1]);
    else props.onFind(words);
  };
  const onKey = (event: KeyboardEvent) => {
    if (imeComposing(event)) return;
    if (fieldEnter(event) && words) (event.preventDefault(), take(shows ? at : 0));
    if (!shows) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setChosen((at + (event.key === "ArrowDown" ? 1 : named.length)) % (named.length + 1));
    }
  };
  // Drawn under a pointer at rest, a row isn't chosen by it: a move chooses.
  const row = (index: number, children: React.ReactNode) => (
    <div key={index} id={`m-file-suggest-${index}`} role="option" aria-selected={index === at} className="m-quick-row" onMouseMove={() => setChosen(index)}
      onMouseDown={(event) => event.preventDefault()} onClick={() => take(index)}>
      {children}
      {index === at && <kbd className="m-quick-enter">Enter</kbd>}
    </div>
  );
  return (
    <div className="m-file-find">
      {shows && <Catch keepFocus onClose={() => setOpen(false)} />}
      <div className="m-dms-find m-files-find">
        <I.Search size={18} />
        <span className="m-quick-input" dir={typed && readsFromRight() ? wayOf(typed) : undefined}>
          <input ref={box} autoFocus={!props.still} value={typed} role="combobox" aria-expanded={shows} aria-controls="m-file-suggests" aria-activedescendant={shows ? `m-file-suggest-${at}` : undefined}
            aria-label={label} placeholder={label} onChange={(event) => type(event.target.value)} onKeyDown={onKey} />
          {typed && at === 0 && <span className="m-quick-rest" aria-hidden="true"><span className="m-quick-typed">{typed}</span>{` — ${t("search")}`}</span>}
        </span>
        {typed && <button type="button" className="m-quick-clear" onClick={() => (type(""), box.current?.focus())}>{t("clearWord")}</button>}
      </div>
      {shows && (
        <Apart onClose={() => setOpen(false)}><Drawn>{() => <div className="m-file-suggest">
          <div id="m-file-suggests" role="listbox" aria-label={t("searchSuggestions")}>
            {row(0, <><span className="m-quick-icon"><I.Search size={16} /></span><span className="m-quick-name">{sentencePlaces({ query: <strong>{words}</strong> }, (place) => t("showResultsFor", place))}</span></>)}
            {named.length > 0 && <div className="m-quick-line" role="separator" />}
            {named.map((file, index) => row(index + 1, <><FileFace file={file} size={14} /><span className="m-quick-name">{marked(fileName(t, file), wanted)}</span></>))}
          </div>
          <div className="m-quick-foot"><KeyCap className="" name="↑" /><KeyCap className="" name="↓" />{t("selectWord")}</div>
        </div>}</Drawn></Apart>
      )}
    </div>
  );
}
