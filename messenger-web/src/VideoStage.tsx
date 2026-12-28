// A video opened large (FileViewer.tsx): it plays at once and fills the
// window, its controls along the window's own foot (bar) — to play, its sound
// and its clock at the start, its speed, its captions and holding it at the
// corner at the end, a bar to move along over them. A press on it plays or
// pauses it, two fill the screen.
import { useEffect } from "react";
import { createPortal } from "react-dom";

import { Captions, Scrubber, SpeedMenu, useMedia, useSource } from "./ClipPlayer";
import { playingOf, type Playing } from "./corner";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { clockOf } from "./recorder";
import type { Words } from "./words";

export function VideoStage({ t, file, bar, onHold, onMissed }: { t: Words; file: ShownFile; bar: HTMLElement | null; onHold?: (how: Playing) => void; onMissed: () => void }) {
  const player = useMedia(file.clip?.duration ?? 0, undefined, true);
  const source = useSource(player.media, file.url);
  useEffect(() => void player.media.current?.play().catch(() => undefined), []);
  const sound = t(player.quiet ? "soundOn" : "soundOff");
  return (
    <div className="m-viewer-stage m-viewer-video">
      <video ref={player.media} src={source} poster={file.clip?.still ?? file.still} playsInline onClick={player.toggle} onError={onMissed}
        onDoubleClick={(event) => void event.currentTarget.requestFullscreen?.().catch(() => undefined)} {...player.events} />
      {bar && createPortal(
        <>
          <Scrubber t={t} player={player} />
          <button type="button" className="m-icon-button" aria-label={t(player.on ? "pauseWord" : "playWord")} title={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
            {player.on ? <span className="m-pause-mark" /> : <I.Play size={20} filled />}
          </button>
          <button type="button" className="m-icon-button" aria-pressed={player.quiet} aria-label={sound} title={sound} onClick={() => player.setQuiet(!player.quiet)}>
            {player.quiet ? <I.SpeakerOff size={20} /> : <I.Speaker size={20} />}
          </button>
          <span className="m-clip-clock">{clockOf(player.at)}/{clockOf(player.duration)}</span>
          <span className="m-viewer-gap" />
          <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
          <Captions t={t} />
          {onHold && (
            <button type="button" className="m-icon-button" aria-label={t("pinToCorner")} title={t("pinToCorner")} onClick={() => player.media.current && onHold(playingOf(player.media.current))}>
              <I.Copy size={20} />
            </button>
          )}
        </>,
        bar,
      )}
    </div>
  );
}
