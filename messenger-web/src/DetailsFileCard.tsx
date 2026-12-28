// A file's card in its details: the card its message has — its mark, its name
// and its kind —, a document's over the head of its first page, opening it large
// when pressed; one that shows nothing of itself is downloaded.
import { EmojiWords } from "./EmojiFace";
import { kindOf, kindWords, markOf } from "./fileKinds";
import { downloadFile, onlyKept, openFile } from "./fileOpening";
import { FirstPage } from "./FirstPage";
import { PressLine, type ShownFile } from "./MessageFiles";
import type { Words } from "./words";

export function DetailsFileCard({ t, language, file, sender, at }: { t: Words; language: string; file: ShownFile; sender: string; at?: Date }) {
  const kept = onlyKept(file);
  return (
    <div className="m-files-cards m-details-files">
      <button type="button" className={`m-file-card m-file-opens${kept ? "" : " m-file-paged"}`} onClick={() => (kept ? downloadFile(file) : openFile(file, sender, at))}>
        <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name, file.mimetype)}</span>
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title || file.name} /></strong>
          <small className="m-file-kind">{kindWords(t, file.name, file.mimetype, file.filetype)}</small>
          <PressLine t={t} file={file} />
        </span>
        {!kept && <FirstPage language={language} file={file} />}
      </button>
    </div>
  );
}
