// Picking an emoji: the category row (search first), the one shown underlined;
// a search field that has the focus, over the reader's frequently used ones,
// those that say how work goes, and every category, in grids of nine, each
// one's name staying over it; a category pressed, that one alone; and the
// pointed-at emoji with its name below,
// beside the skin tone button. The arrow keys move through the grids (↓ from
// the search field, or the category pressed, to the first, a column kept from
// one grid to the next, ↑ from the first row back to it) and Enter picks.
import { useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { Apart } from "@leafen/shared-web/boxFault";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";

import { useMemberMay } from "./accountMay";
import { CATEGORIES, emojiTitle, findEmoji, frequentlyUsed, noteUsed, ownEmojis, skinTone, setSkinTone, tonedChar, tonedName, TONES, useEmojiNames, WORK, type Emoji } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { useShiftedIn } from "./Submenu";
import type { Words } from "./words";
import { HOME } from "./workspaceRules";

const CATEGORY_WORD = {
  people: "catPeople",
  nature: "catNature",
  food: "catFood",
  travel: "catTravel",
  activity: "catActivity",
  objects: "catObjects",
  symbols: "catSymbols",
  flags: "catFlags",
  own: "catOwn",
} as const;

const COLUMNS = 9;

/** Where an arrow key goes from a cell of the picker's grids. */
function moved(grids: HTMLElement[][], at: [number, number], key: string): [number, number] | "search" | null {
  const [g, i] = at;
  const cells = grids[g];
  if (key === aheadKey()) return i + 1 < cells.length ? [g, i + 1] : g + 1 < grids.length ? [g + 1, 0] : null;
  if (key === backKey()) return i > 0 ? [g, i - 1] : g > 0 ? [g - 1, grids[g - 1].length - 1] : "search";
  const column = i % COLUMNS;
  if (key === "ArrowDown") {
    if (Math.floor(i / COLUMNS) < Math.floor((cells.length - 1) / COLUMNS)) return [g, Math.min(i + COLUMNS, cells.length - 1)];
    return g + 1 < grids.length ? [g + 1, Math.min(column, grids[g + 1].length - 1)] : null;
  }
  if (key === "ArrowUp") {
    if (i >= COLUMNS) return [g, i - COLUMNS];
    if (g === 0) return "search";
    const above = grids[g - 1];
    return [g - 1, Math.min(Math.floor((above.length - 1) / COLUMNS) * COLUMNS + column, above.length - 1)];
  }
  return null;
}

/** starts: the workflows putting one there starts, by name, said at the foot. Apart from what it is picked for: one that can't be drawn closes alone (shared-web boxFault.tsx). */
export const EmojiPicker = (its: Shown) => <Apart onClose={its.onClose}><Picker {...its} /></Apart>;
type Shown = { t: Words; style?: CSSProperties; starts?: (name: string) => string; onPick: (name: string) => void; onClose: () => void };

function Picker(props: Shown) {
  useEmojiNames();
  const { t } = props;
  // Wherever it opens, it stands whole in the window.
  const whole = useShiftedIn<HTMLDivElement>();
  const [query, setQuery] = useState("");
  // The category pressed, shown alone; none: all of them, to search in.
  const [only, setOnly] = useState<string | null>(null);
  const [pointed, setPointed] = useState<Emoji | null>(null);
  const may = useMemberMay(HOME);
  // The reader's skin tone (1 is none), and whether its row of hands is open.
  const [tone, setTone] = useState(skinTone);
  const [tones, setTones] = useState(false);
  const body = useRef<HTMLDivElement>(null);
  const row = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const found = useMemo(() => findEmoji(query), [query]);
  const used = useMemo(() => frequentlyUsed(), []);
  const own = useMemo(() => ownEmojis(), []);
  const pick = (emoji: Emoji) => {
    noteUsed(emoji.name);
    props.onPick(tonedName(emoji, tone.tone));
  };
  const gridsNow = () => [...(body.current?.querySelectorAll<HTMLElement>(".m-emoji-grid") ?? [])].map((grid) => [...grid.querySelectorAll<HTMLElement>(".m-emoji")]);
  const arrow = (event: KeyboardEvent, from: [number, number] | "search") => {
    // Tab and the rest are not the grids'.
    if (!event.key.startsWith("Arrow")) return;
    const grids = gridsNow();
    const to = from === "search" ? (event.key === "ArrowDown" && grids[0]?.length ? ([0, 0] as [number, number]) : null) : moved(grids, from, event.key);
    if (from === "search" && !to) return;
    event.preventDefault();
    if (to === "search") (search.current ?? row.current?.querySelector<HTMLElement>('[aria-pressed="true"]'))?.focus();
    else if (to) grids[to[0]][to[1]].focus();
  };
  const grid = (emojis: Emoji[], first?: boolean) => (
    <div className="m-emoji-grid" data-tips="none">
      {emojis.map((emoji, index) => (
        <button
          key={emoji.name}
          type="button"
          className={`m-emoji${first && index === 0 ? " m-emoji-chosen" : ""}`}
          aria-label={emojiTitle(emoji.name)}
          onMouseEnter={() => setPointed(emoji)}
          onFocus={() => setPointed(emoji)}
          onClick={() => pick(emoji)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              event.preventDefault();
              props.onClose();
              return;
            }
            const grids = gridsNow();
            const g = grids.findIndex((cells) => cells.includes(event.currentTarget));
            if (g >= 0) arrow(event, [g, grids[g].indexOf(event.currentTarget)]);
          }}
        >
          {emoji.picture ? <EmojiFace name={emoji.name} /> : tonedChar(emoji, tone.tone)}
        </button>
      ))}
    </div>
  );
  const shown = pointed ?? found[0];
  const started = shown ? props.starts?.(shown.name) : "";
  const categories = [...CATEGORIES, ...(own.length > 0 ? [{ id: "own", emojis: own }] : [])];
  const show = (category: string | null) => {
    setQuery("");
    setPointed(null);
    setOnly(category);
    body.current?.scrollTo({ top: 0 });
    // Its field, drawn again, takes the focus by itself.
    if (category === null) search.current?.focus();
  };
  const group = (name: string, emojis: Emoji[], first?: boolean) => (
    <section key={name}>
      <h4>{name}</h4>
      {grid(emojis, first)}
    </section>
  );
  // The row of hands: none chosen yet, the six in order; once one is, the other
  // five and then it, marked.
  const order = tone.chosen ? [...TONES.filter((one) => one !== tone.tone), tone.tone] : TONES;
  return (
    <div ref={whole.ref} className="m-emoji-picker" role="dialog" aria-label={t("emoji")} style={{ ...props.style, ...whole.style }} onClick={(event) => event.stopPropagation()}>
      <div className="m-emoji-categories" data-tips="none" ref={row} onKeyDown={(event) => event.key === "ArrowDown" && arrow(event, "search")}>
        <button type="button" aria-label={t("searchEmoji")} aria-pressed={!only} onClick={() => show(null)}>
          <I.Search size={18} />
        </button>
        {categories.map(({ id, emojis }) => (
          <button key={id} type="button" aria-label={t(CATEGORY_WORD[id as keyof typeof CATEGORY_WORD])} aria-pressed={only === id} onClick={() => show(id)}>
            {id === "own" ? <I.Smile size={18} /> : emojis[0]?.char}
          </button>
        ))}
      </div>
      {!only && <input
        ref={search}
        className="m-emoji-search"
        autoFocus
        value={query}
        placeholder={t("searchEmoji")}
        onChange={(event) => {
          // The foot shows the first found, until another is pointed at.
          setQuery(event.target.value);
          setPointed(null);
        }}
        onKeyDown={(event) => {
          if (imeComposing(event)) return;
          if (fieldEnter(event) && found[0]) {
            event.preventDefault();
            pick(found[0]);
          } else if (event.key === "Escape") {
            event.preventDefault();
            props.onClose();
          } else if (event.key === "ArrowDown") {
            arrow(event, "search");
          }
        }}
      />}
      <div className="m-emoji-body" ref={body}>
        {query.trim() ? (
          found.length > 0 ? group(t("searchResults"), found, true) : <><h4>{t("searchResults")}</h4><p className="m-dim">{t("noEmoji")}</p></>
        ) : (
          <>
            {!only && group(t("frequentlyUsed"), used)}
            {!only && group(t("catWork"), WORK)}
            {categories.filter(({ id }) => !only || id === only).map(({ id, emojis }) => group(t(CATEGORY_WORD[id as keyof typeof CATEGORY_WORD]), emojis))}
          </>
        )}
      </div>
      <div className="m-emoji-foot" data-starts={started || undefined}>
        {!pointed && may("add_emoji") && (
          <button type="button" className="m-plain m-small" onClick={() => (props.onClose(), broadcast({ type: "add_emoji" }))}>{t("addEmoji")}</button>
        )}
        {shown && (
          <>
            <span className="m-emoji-big">{shown.picture ? <EmojiFace name={shown.name} /> : tonedChar(shown, tone.tone)}</span>
            <span className="m-emoji-name">
              <strong>{emojiTitle(shown.name)}</strong>
              {/* A long name of a workflow gives way to the words that say it starts. */}
              <span>{started ? sentencePlaces({ workflow: <span className="m-emoji-starts">{started}</span> }, (at) => t("reactionStarts", at)) : `:${emojiTitle(shown.name)}:`}</span>
            </span>
          </>
        )}
        <div className="m-skin-holder">
          <button type="button" className="m-skin-button" aria-label={t("skinTone")} aria-expanded={tones} onClick={() => setTones(!tones)}>
            <span>{handOf(tone.tone)}</span>
            {!tone.chosen && !started && t("skinTone")}
          </button>
          {tones && (
            <SkinRow t={t}>
              {order.map((one) => (
                <button
                  key={one}
                  type="button"
                  role="menuitemradio"
                  aria-checked={tone.chosen && one === tone.tone}
                  className={tone.chosen && one === tone.tone ? "m-emoji-chosen" : undefined}
                  onClick={() => {
                    setSkinTone(one);
                    setTone({ tone: one, chosen: true });
                    setTones(false);
                  }}
                >
                  {handOf(one)}
                </button>
              ))}
            </SkinRow>
          )}
        </div>
      </div>
    </div>
  );
}

/** The row of skin tones, kept inside the window as it opens. */
function SkinRow(props: { t: Words; children: ReactNode }) {
  const { ref, style } = useShiftedIn<HTMLDivElement>();
  return (
    <div ref={ref} className="m-skin-row" role="menu" aria-label={props.t("skinTone")} style={style}>
      {props.children}
    </div>
  );
}

/** The raised hand in a skin tone: the skin tone button's face. */
function handOf(tone: number): string {
  return tone > 1 ? "✋" + String.fromCodePoint(0x1f3fb + tone - 2) : "✋";
}
