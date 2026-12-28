// A canvas where it is shown: in a conversation's tab or as a page of its
// own. The editor is a good part of the messenger's weight, so it comes as a
// canvas is first opened. Opened from the activity at a thread, the thread alone
// (CanvasThread.tsx), until its canvas is asked for.
import { lazy, Suspense, useState } from "react";

import type { CanvasProps } from "./canvas/CanvasPane";
import { ScreenBoundary } from "./ScreenBoundary";

const CanvasPane = lazy(() => import("./canvas/CanvasPane"));
const CanvasThread = lazy(() => import("./canvas/CanvasThread"));

export function CanvasTab({ threadAlone, ...props }: CanvasProps & { threadAlone?: boolean }) {
  const { comment } = props;
  const [whole, setWhole] = useState<unknown>(null);
  return (
    <ScreenBoundary key={props.id} t={props.t}>
      <Suspense fallback={<div className="m-older" aria-busy="true" />}>
        {threadAlone && comment && whole !== props.asked ? <CanvasThread {...props} comment={comment} onWhole={() => setWhole(props.asked)} /> : <CanvasPane {...props} />}
      </Suspense>
    </ScreenBoundary>
  );
}
