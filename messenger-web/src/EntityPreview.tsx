// A Work Object's full-size preview at the head of its details: a page of the
// app's own in a frame shut in, or its picture or its PDF, opened as large as
// the window; or why the app can't give one. The server says which, and only
// what may show here (entity_previews.go).
import { useEffect, useState } from "react";

import { openPdf, type OpenedPdf } from "@leafen/shared-web/pdfPages";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";

import { Over } from "./Confirm";
import { EntityFailed } from "./EntityFailed";
import * as I from "./icons";
import { Picture } from "./OutsidePicture";
import { PdfPageHere } from "./PdfPageHere";
import type { Words } from "./words";
import "./entityPreview.css";

export type Preview =
  | { kind: "embed"; url: string; same_origin?: boolean }
  | { kind: "image" | "pdf"; url: string }
  | { kind: "failed"; code: string; message?: string };

export function EntityPreview({ t, preview, title }: { t: Words; preview: Preview; title: string }) {
  const [large, setLarge] = useState(false);
  if (preview.kind === "failed") {
    const why = preview.code === "file_not_supported" ? "woPreviewKind" : preview.code === "file_size_exceeded" ? "woPreviewLarge" : "woPreviewFailed";
    return <EntityFailed t={t} failed={{ custom_message: preview.message }} words={t(why)} />;
  }
  // It runs shut in, told nothing of who looks or where, and says nothing to this page.
  if (preview.kind === "embed")
    return <iframe key={preview.url} className="m-wo-embed" title={title} src={preview.url} sandbox={preview.same_origin ? "allow-scripts allow-same-origin" : "allow-scripts"} referrerPolicy="no-referrer" allow="" loading="lazy" />;
  return (
    <>
      <button type="button" className="m-wo-preview" aria-label={t("woPreviewOpen")} title={t("woPreviewOpen")} onClick={() => setLarge(true)}>
        {preview.kind === "image" ? <Picture className="m-wo-image" address={preview.url} alt="" roomy /> : <><I.File size={20} /> <span>{t("woPreview")}</span></>}
      </button>
      {large && (
        <Over onClose={() => setLarge(false)}>
          <div className={`m-modal m-wo-large${preview.kind === "pdf" ? " m-wo-paper" : ""}`} role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <h2>{title}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setLarge(false)}><I.Close size={18} /></button>
            </div>
            <div className="m-wo-large-body">
              {preview.kind === "image" ? <Picture className="m-wo-image" address={preview.url} alt={title} roomy /> : <PdfPages t={t} url={preview.url} />}
            </div>
          </div>
        </Over>
      )}
    </>
  );
}

/** A PDF's pages, read through the server from the app that has it. */
function PdfPages({ t, url }: { t: Words; url: string }) {
  const [opened, setOpened] = useState<{ pdf: OpenedPdf["document"]; size: [number, number] } | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let live = true, close = () => undefined as void;
    setOpened(null);
    setFailed(false);
    (async () => {
      const answer = await fetchSignedIn(url);
      if (!answer.ok) throw new Error(String(answer.status));
      const read = await openPdf({ data: new Uint8Array(await answer.arrayBuffer()) });
      close = read.close;
      if (!live) return close();
      const first = (await read.document.getPage(1)).getViewport({ scale: 1 });
      if (live) setOpened({ pdf: read.document, size: [first.width, first.height] });
    })().catch(() => live && setFailed(true));
    return () => {
      live = false;
      close();
    };
  }, [url]);
  if (!opened) return <p role={failed ? "alert" : "status"}>{t(failed ? "woPreviewFailed" : "loadingWord")}</p>;
  return Array.from({ length: opened.pdf.numPages }, (_, page) => <PdfPageHere key={page} pdf={opened.pdf} page={page} size={opened.size} className="m-wo-page" />);
}
