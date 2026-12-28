// "▾ 템플릿 [신규]" over the canvases and the lists of the Files tab: three
// templates side by side, each a card — what it looks like over the theme's
// color, its name and what it is for —, its ▾ folding the row and "모두 보기"
// opening the gallery (TemplateGallery.tsx); a card shows its template alone.
// Both are ours, the first three, whatever was made here. Over all the files
// stand the first two of each, a canvas's and a list's in turn, on one row that
// goes across; the whole galleries are the canvases' and the lists' own.
import { lazy, Suspense, useState, type ReactNode } from "react";

import { builtInHTML, CANVAS_TEMPLATES, canvasFromTemplate } from "./canvas/builtInTemplates";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { TEMPLATES } from "./list/templates";
import { broadcast } from "./liveBus";
import { makeList } from "./NewList";
import { CanvasTemplates, ListTemplates } from "./TemplateGallery";
import type { Words } from "./words";

const CanvasRead = lazy(() => import("./canvas/CanvasRead"));

type Card = { of: "canvas" | "list"; key: string; title: string; about: string; face: ReactNode };

export function FileTemplatesRow(props: { t: Words; names: Record<string, string>; kind: "all" | "canvas" | "list" }) {
  const { t, kind } = props;
  const [folded, setFolded] = useState(false);
  // The gallery open, of canvases or of lists, at a template ("" for the first).
  const [gallery, setGallery] = useState<{ of: "canvas" | "list"; at: string } | null>(null);
  const cardsOf = (of: "canvas" | "list", many: number): Card[] => of === "list"
    ? TEMPLATES.slice(0, many).map((one) => ({
        of,
        key: one.key,
        title: t(one.title),
        about: t(one.about),
        face: (
          <span className="m-template-sheet" aria-hidden="true">
            <span className="m-template-sheet-row m-template-sheet-head"><I.CheckCircle size={14} /><span>{t(one.fields[0]!.word)}</span><span>{t(one.fields[1]!.word)}</span></span>
            {[0, 1].map((row) => <span key={row} className="m-template-sheet-row"><I.Circle size={14} /><span /><span /></span>)}
          </span>
        ),
      }))
    : CANVAS_TEMPLATES.slice(0, many).map((one) => ({
        of,
        key: one.key,
        title: t(one.title),
        about: t(one.about),
        face: (
          <span className="m-template-canvas" aria-hidden="true">
            <Suspense fallback={null}><CanvasRead t={t} id={one.key} built={{ title: t(one.title), html: builtInHTML(t, one) }} /></Suspense>
          </span>
        ),
      }));
  const lists = kind === "all" ? cardsOf("list", 2) : [];
  const cards = kind === "all" ? cardsOf("canvas", 2).flatMap((one, at) => [one, lists[at]!]) : cardsOf(kind, 3);
  const copy = async (id: string) => {
    setGallery(null);
    const answer = await canvasFromTemplate(t, id);
    if (answer.ok) broadcast({ type: "open_canvas", file: String(answer.canvas_id) });
  };
  return (
    <section className="m-file-templates" aria-label={t("templatesWord")}>
      <div className="m-file-templates-head">
        <button type="button" className="m-file-templates-fold" aria-expanded={!folded} onClick={() => setFolded(!folded)}>
          <I.Caret size={12} />
          <span>{t("templatesWord")}</span>
          <span className="m-file-templates-new">{t("newBadge")}</span>
        </button>
        {kind !== "all" && <button type="button" className="m-link-button" onClick={() => setGallery({ of: kind, at: "" })}>{t("filesTemplatesSeeAll")}</button>}
      </div>
      {!folded && (
        <div className="m-file-templates-cards" data-across={kind === "all" ? "" : undefined}>
          {cards.map((card) => (
            <button key={card.key} type="button" className="m-file-template" onClick={() => setGallery({ of: card.of, at: card.key })}>
              <span className="m-file-template-face">{card.face}</span>
              <strong><EmojiWords text={card.title} /></strong>
              <small>{card.about}</small>
            </button>
          ))}
        </div>
      )}
      {gallery?.of === "list" && (
        <ListTemplates t={t} names={props.names} first={gallery.at || undefined} alone={gallery.at !== ""} onClose={() => setGallery(null)}
          onPick={(args) => (setGallery(null), void makeList(t, args))} />
      )}
      {gallery?.of === "canvas" && (
        <CanvasTemplates t={t} names={props.names} first={gallery.at || undefined} alone={gallery.at !== ""} onClose={() => setGallery(null)} onPick={(id) => void copy(id)} />
      )}
    </section>
  );
}
