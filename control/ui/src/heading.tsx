import { onCleanup, onMount, Show } from "solid-js";
import { known, scenes, severalScenes, stage } from "./feet";
import { Fitted } from "./fitted";
import { Bypassed } from "./pedal";
import { tooMuch } from "./power";
import { loading, next, playing } from "./presets";
import { playing as scene } from "./scenes";
import { presetName, rigState, soundState } from "./state";
import { chain } from "./turn";
import { Down, quiet, softly } from "./volume";
import "./heading.css";

/** Tells the styles where a part is: a message lies on it. */
function place(part: HTMLElement) {
  onMount(() => {
    const watch = new ResizeObserver(() => {
      const { top, height, left, right } = part.getBoundingClientRect();
      const { style } = document.body;
      style.setProperty("--middle", `${top + height / 2}px`);
      style.setProperty("--from", `${left}px`);
      style.setProperty("--to", `${innerWidth - right}px`);
    });
    for (const one of [part, document.body]) watch.observe(one);
    onCleanup(() => watch.disconnect());
  });
}

/** What plays, to read from afar while the feet play. Always as high, so that nothing moves under the foot. */
export function Heading() {
  const gone = () => !!stage() && known().length > 0 && known().every(({ connected }) => !connected);
  const state = () => {
    if (loading() !== undefined) return "Loading…";
    const edited = playing() < 0 ? "Not saved yet" : "Edited";
    return [
      severalScenes() && scenes()[scene()],
      next() === undefined && rigState()?.changed && chain.length > 0 && edited,
      gone() && "The controller is not here now",
      !quiet() && softly() && `${softly()} by foot`,
    ]
      .filter(Boolean)
      .join(" · ");
  };
  return (
    <header class="heading" aria-live="polite">
      <h1>
        <Fitted
          text={presetName(playing())}
          before={playing() < 0 ? "" : `${playing() + 1}`}
          sizes={[104, 94, 84, 72, 64, 56, 50, 46, 42, 38, 35, 32, 29, 26, 24, 20, 17, 15]}
        />
      </h1>
      <Show
        when={soundState()?.bypass}
        fallback={
          <Show
            when={quiet()}
            fallback={
              <Show when={rigState()?.late && chain.length}>
                <p class="pill late">{tooMuch}</p>
              </Show>
            }
          >
            <Down />
          </Show>
        }
      >
        <Bypassed />
      </Show>
      <p class="short plays" ref={place}>
        {state()}
      </p>
    </header>
  );
}
