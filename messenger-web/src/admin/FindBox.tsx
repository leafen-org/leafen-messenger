import { sayHintWidth } from "@leafen/shared-web/overflowTitles";
import { useLayoutEffect, useRef } from "react";

/** A box a table is found in: as wide as what it says of itself where that is long, as it is in some languages (--said, admin.css). */
export function FindBox({ said, value, type, onChange }: { said: string; value: string; type?: "search"; onChange: (value: string) => void }) {
  const box = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => { if (box.current) sayHintWidth(box.current); }, [said]);
  return <input ref={box} type={type} value={value} placeholder={said} aria-label={said} onChange={(event) => onChange(event.target.value)} />;
}
