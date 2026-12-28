// The list a field opens (SelectField, TimeField): under it, or over it where
// there is no room below, kept whole on the screen; the one chosen has a check,
// the one the arrows or the pointer are at the chosen blue.
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { seenFoot, stayByField } from "./byField";
import * as I from "./icons";

// about is a line under a choice's name in the list, as the role list has; part
// is the heading its part of the list stands under; count is a number at the
// row's end, as a channel's member filter says how many each holds. icon stands
// before its name, in the list and in the field once chosen, as the share
// window's link access has (a lock, an eye, a bubble, a pencil).
export type Choice = { value: string; label: string; about?: string; part?: string; count?: number; icon?: ReactNode };

// foot is a row at the list's end that is no choice but goes somewhere, as
// the role list's "다른 회사와 함께 일하고 있습니까?".
export type Foot = { label: string; about: string; onPick: () => void };

/** How a field's list lies by it. */
export type Lies = {
  // A field among a screen's own (a list's filter, a pane's order) rather
  // than a window's: a smaller one, 36 high in 15px words, its list as wide as
  // it or, where a choice's words need more, as they do.
  small?: boolean;
  // A small field in a message: its list goes over it, off what is written
  // under the messages, and under it only where the window has no room above;
  // nothing in it is marked till the pointer or an arrow is at it.
  inMessage?: boolean;
  // The list's width where wider than the field, as a member filter's: 8
  // under the field, its end 20 inside the field's. A window's field's list is
  // the field's, 12 out to its left and 10 to its right — its choices' words
  // under the field's — over the field's last 4.
  listWidth?: number;
  // A small field at a window's foot whose list lies as a window's field's
  // does, this wide at least, opening down while a few rows have room there.
  listLeast?: number;
  // A clock's times: each on one line, the list as wide as the longest needs and
  // nine of them high; it goes with its field as what they are in scrolls or a
  // phone's keys come up, and stays over the keys.
  times?: boolean;
};

export function SelectList(props: Lies & {
  label: string;
  // The field as it shows, which the list lies by.
  by: () => Element | null | undefined;
  options: Choice[];
  value: string;
  // The one the arrows or the pointer are at, −1 for none.
  at: number;
  onAt: (at: number) => void;
  onPick: (one: Choice) => void;
  foot?: Foot;
}) {
  const { at, options } = props;
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const lie = () => {
      const box = list.current;
      const at = props.by()?.getBoundingClientRect();
      if (!box || !at) return;
      const foot = props.times ? seenFoot() : window.innerHeight;
      const below = foot - at.bottom - 8;
      const lies = props.listLeast !== undefined;
      const up = props.inMessage
        ? at.top - 12 >= Math.min(box.offsetHeight, 300) || at.top > below
        : below < Math.min(box.scrollHeight, lies ? 120 : 240) && at.top > below;
      const most = Math.max(120, Math.min(props.times ? 264 : 300, (up ? at.top : foot - at.bottom) - (lies ? 8 : 12)));
      const wide = props.listWidth !== undefined && props.listWidth > at.width;
      const over = lies || (!wide && !props.small);
      // Its words' own width.
      const own = lies ? props.listLeast! : props.small || props.times ? words : 0;
      const width = wide ? props.listWidth! : Math.min(Math.max(at.width + (over ? 22 : 0), own), window.innerWidth - 16);
      const sides = sidesOf(at);
      const start = Math.max(8, Math.min(over ? sides.start - 12 : wide ? sides.end - 20 - width : sides.start, window.innerWidth - width - 8));
      const gap = wide ? 8 : over ? -4 : 4;
      setPlace({ insetInlineStart: start, width, maxHeight: most, ...(up ? { bottom: window.innerHeight - at.top + Math.abs(gap) } : { top: at.bottom + gap }) });
    };
    const words = Math.ceil(list.current?.getBoundingClientRect().width ?? 0);
    lie();
    return props.times ? stayByField(list.current, lie) : undefined;
  }, []);
  const shown = at < 0 && props.times ? options.findIndex((one) => one.value === props.value) : at;
  useEffect(() => {
    list.current?.querySelector(`[data-at="${shown}"]`)?.scrollIntoView({ block: "nearest" });
  }, [shown, place]);
  return (
    // A press in it, on its scroll bar too, leaves the field in use.
    <div ref={list} className={`m-select-list${props.times ? " m-select-times" : ""}`} role="listbox" aria-label={props.label} style={place} onMouseDown={(event) => event.preventDefault()}>
      {options.map((one, index) => (
        <Fragment key={one.value}>
          {one.part && one.part !== options[index - 1]?.part && <div className="m-select-part" role="presentation">{one.part}</div>}
          <div
            role="option"
            aria-selected={one.value === props.value}
            data-at={index}
            className={index === at ? "m-select-at" : undefined}
            onMouseMove={() => props.onAt(index)}
            onClick={() => props.onPick(one)}
          >
            {one.value === props.value && <span className="m-select-tick" aria-hidden="true"><I.Check size={12} /></span>}
            {one.icon && <span className="m-select-icon" aria-hidden="true">{one.icon}</span>}
            {one.count === undefined ? one.label : <><span>{one.label}</span><span className="m-select-count">{one.count}</span></>}
            {one.about && <small>{one.about}</small>}
          </div>
        </Fragment>
      ))}
      {props.foot && (
        <div role="option" aria-selected={false} className="m-select-foot" onClick={props.foot.onPick}>
          {props.foot.label}
          <small>{props.foot.about}</small>
          <I.OpenInNew size={16} />
        </div>
      )}
    </div>
  );
}
