// A list's name and what it is for, at its top.
import { useEffect, useRef, useState } from "react";

import { fieldEnter } from "@leafen/shared-web/fieldKeyBoundary";
import { useSavedAsItGoes } from "@leafen/shared-web/typedOver";
import { leftSaying } from "@leafen/shared-web/writtenTogether";
import type { Words } from "../words";

/** The list's title and what it is for, written in their places. One whose
 * title is still what every new list's is shows it as what stands in an empty
 * field: what is typed is its title, not put into those words. */
export function ListTitle(props: { t: Words; title: string; description: string; writes: boolean; onNext: () => void; onTitle: (title: string) => void; onDescription: (text: string) => void }) {
  const { t, writes } = props;
  const given = props.title === t("untitledList") ? "" : props.title;
  const [title, setTitle] = useState(given);
  const [description, setDescription] = useState(props.description);
  // Someone else's change comes in unless it is being written here; it is there once that is left, with what was typed.
  const writing = useRef(""), opened = useRef("");
  useEffect(() => void (writing.current !== "title" && setTitle(given)), [given]);
  useEffect(() => void (writing.current !== "description" && setDescription(props.description)), [props.description]);
  const leaveTitle = () => {
    writing.current = "";
    const said = title.trim() ? leftSaying(opened.current, title.trim(), given)?.trim() : "";
    setTitle(said || given);
    if (said) props.onTitle(said);
  };
  const leaveDescription = () => {
    writing.current = "";
    const said = leftSaying(opened.current, description.trim(), props.description);
    setDescription(said ?? props.description);
    if (said !== null) props.onDescription(said);
  };
  // Closed over it, what was typed is kept as if it were left.
  useSavedAsItGoes(() => (writing.current === "title" ? leaveTitle() : writing.current === "description" ? leaveDescription() : undefined));
  // Enter ends it; its name's goes on to the first item.
  const onEnter = (event: React.KeyboardEvent<HTMLElement>, next?: () => void) => {
    if (!fieldEnter(event)) return;
    event.preventDefault();
    event.currentTarget.blur();
    next?.();
  };
  return (
    <div className="m-list-title">
      <input
        value={title}
        readOnly={!writes}
        maxLength={255}
        aria-label={t("listName")}
        placeholder={t("untitledList")}
        onFocus={() => ((writing.current = "title"), (opened.current = title))}
        onChange={(event) => setTitle(event.target.value)}
        onKeyDown={(event) => onEnter(event, props.onNext)}
        onBlur={leaveTitle}
      />
      {(writes || description) && (
        <input
          className="m-list-about"
          value={description}
          readOnly={!writes}
          aria-label={t("listAbout")}
          placeholder={t("listAbout")}
          onFocus={() => ((writing.current = "description"), (opened.current = description))}
          onChange={(event) => setDescription(event.target.value)}
          onKeyDown={onEnter}
          onBlur={leaveDescription}
        />
      )}
    </div>
  );
}
