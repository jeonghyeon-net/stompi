import { createEffect, createRoot, createSignal, onCleanup, Show } from "solid-js";
import { stage, tread } from "./feet";
import { Target_Action } from "./gen/controllers_pb";
import { Icon } from "./icons";
import "./volume.css";

export const volume = () => stage()?.volume ?? 1;
/** A foot turned the volume down to nothing, and leaves it there. */
export const [quiet, setQuiet] = createSignal(false);
createRoot(() =>
  createEffect(() => {
    if (volume() > 0.001) return setQuiet(false);
    const timer = setTimeout(() => setQuiet(true), 1500);
    onCleanup(() => clearTimeout(timer));
  }),
);

/** Without a foot, whatever holds the volume. */
export const turnUp = () => tread({ action: Target_Action.VOLUME, to: 1 });
/** How loud a foot left everything, if it is not all the way up. */
export const softly = () => (volume() < 0.995 ? `Volume ${Math.round(100 * volume())}%` : undefined);

/** On every page until something is heard again: where messages lie, or in a line of its own. */
export const Silence = (properties: { inline?: boolean }) => (
  <Show when={quiet()}>
    <div class={properties.inline ? "hushed" : "toast hushed"}>
      No sound: volume is down.
      <button type="button" onClick={turnUp}>
        Full volume
      </button>
    </div>
  </Show>
);

/** The same where the feet play. */
export const Down = () => (
  <button type="button" class="pill bypassed" onClick={turnUp}>
    <Icon name="mute" />
    <span>
      Volume is down. <span>Tap for full volume</span>
    </span>
  </button>
);
