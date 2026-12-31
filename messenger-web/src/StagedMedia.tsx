// A video or a sound in the box before it goes (useAttachments.tsx): a video
// as a small square of its first picture under a ▶, a sound with its play
// button, its shape — or, where that isn't known, a bar to move along — and its
// clock. One this browser can't play says so (onBroken), and stands as any
// other file does.
import { useForPlayer } from "@leafen/shared-web/forPlayer";
import { useRef, useState } from "react";

import { Wave } from "./ClipPlayer";
import * as I from "./icons";
import { clockOf } from "./recorder";
import type { Words } from "./words";

export function StagedVideo({ url, onBroken }: { url: string; onBroken: () => void }) {
  const address = useForPlayer(url);
  // The moment named has a phone draw it, which draws none of a video not played yet.
  return <video src={address === url ? `${url}#t=0.1` : address || undefined} preload="metadata" muted playsInline tabIndex={-1} aria-hidden="true" onError={onBroken} />;
}

export function StagedSound({ t, url, samples, given, onBroken }: { t: Words; url: string; samples?: number[]; given?: number; onBroken?: () => void }) {
  const audio = useRef<HTMLAudioElement>(null), address = useForPlayer(url);
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [read, setRead] = useState(0);
  const duration = given || read;
  const seek = (to: number) => {
    if (audio.current) audio.current.currentTime = to / 1000;
    setAt(to);
  };
  return (
    <span className="m-staged-sound">
      <audio
        ref={audio}
        src={address || undefined}
        preload="metadata"
        onLoadedMetadata={(event) => Number.isFinite(event.currentTarget.duration) && setRead(event.currentTarget.duration * 1000)}
        onPlay={() => setOn(true)}
        onPause={() => setOn(false)}
        onEnded={() => setAt(0)}
        onTimeUpdate={(event) => setAt(event.currentTarget.currentTime * 1000)}
        onError={onBroken}
      />
      <button type="button" className="m-clip-play" aria-label={t(on ? "pauseWord" : "playWord")} onClick={() => (on ? audio.current?.pause() : void audio.current?.play().catch(() => undefined))}>
        {on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      {samples?.length ? <Wave t={t} samples={samples} at={at} duration={duration} bars={16} /> : (
        <input type="range" className="m-clip-scrub" min={0} max={duration} step={100} value={at} aria-label={t("timeScrubber")} aria-valuetext={clockOf(at)}
          style={{ ["--part" as string]: `${duration ? (at / duration) * 100 : 0}%` }} onChange={(event) => seek(Number(event.target.value))} />
      )}
      <span className="m-clip-clock">{clockOf(at || duration)}</span>
    </span>
  );
}
