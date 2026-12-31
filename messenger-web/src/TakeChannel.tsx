import { lazy, Suspense } from "react";
import "./takeChannel.css";

const TakeLink = lazy(() => import("@leafen/shared-web/takeLink").then((module) => ({ default: module.TakeLink })));

/** Lets other Leafens take the channel by a link — its canvases, lists and workflows, never what was said in it —, by the window every service has for it (shared-web takeLink.tsx). */
export function TakeChannel({ id }: { id: string }) {
  return <div className="m-card-row m-take"><Suspense fallback={null}><TakeLink things={[{ kind: "messenger.channel", id }]} /></Suspense></div>;
}
