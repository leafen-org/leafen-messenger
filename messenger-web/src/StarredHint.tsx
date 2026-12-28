// Starred with nothing in it: under its head, "중요한 사항은 여기로 끌어
// 놓으세요" in the sidebar's own words, a row dragged onto it starred as over
// any of the section (SectionBlock.tsx).
import type { Words } from "./words";

export function StarredHint({ t }: { t: Words }) {
  return (
    <div className="m-starred-hint" role="presentation">
      <span>{t("starredDropHere")}</span>
    </div>
  );
}
