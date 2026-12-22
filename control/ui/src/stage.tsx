import { createEffect, createSignal, For, on, Show } from "solid-js";
import { Strip } from "./gear";
import { farewell, Icon, layer, setTuning, stayAwake } from "./parts";
import { gear, near, setStage } from "./presets";
import { presetName, rig, rigState, throttle } from "./state";

/** One preset, to read from afar, and two buttons that cannot be missed. */
export function Stage() {
  let whole!: HTMLElement;
  layer(() => setStage(false));
  farewell(() => whole);
  stayAwake();
  const [wanted, setWanted] = createSignal<number>(); // ahead of the pedal, for fast steps
  const place = () => wanted() ?? rigState()?.preset ?? -1;
  createEffect(on(rigState, (state) => state?.preset === wanted() && setWanted()));
  // Like a foot switch: changes that were not saved go, without a question.
  const load = throttle((to) =>
    rig.load({ place: to }).catch((problem) => {
      setWanted();
      throw problem;
    }),
  );
  const go = (to?: number) => {
    if (to === undefined) return;
    setWanted(to);
    load(to);
  };
  return (
    <section class="page over stage" ref={whole} role="dialog" aria-label="Stage view">
      <header>
        <button type="button" class="tool" aria-label="Close" onClick={() => setStage(false)}>
          <Icon name="close" />
        </button>
        <span class="space" />
        <button type="button" class="tool" aria-label="Tuner" onClick={() => setTuning(true)}>
          <Icon name="tuner" />
        </button>
      </header>
      <div class="now" aria-live="polite">
        <b>{place() < 0 ? "–" : place() + 1}</b>
        <h2 classList={{ long: presetName(place()).length > 14 }}>{presetName(place())}</h2>
        <Show when={place() >= 0}>
          <Strip kinds={gear(place())} lit />
        </Show>
      </div>
      <div class="steps">
        <For each={[-1, 1] as const}>
          {(by) => (
            <button
              type="button"
              aria-label={by < 0 ? "Previous preset" : "Next preset"}
              disabled={near(by, place()) === undefined}
              onPointerDown={() => go(near(by, place()))}
              onKeyDown={(event) => event.key === "Enter" && go(near(by, place()))}
            >
              <Icon name={by < 0 ? "back" : "next"} />
              <span>{presetName(near(by, place()))}</span>
            </button>
          )}
        </For>
      </div>
    </section>
  );
}
