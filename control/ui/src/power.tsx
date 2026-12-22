import { Show } from "solid-js";
import { rigState } from "./state";
import "./power.css";

export const power = () => Math.min(1, rigState()?.full ?? 0);

/** Warns before the board is too much for the pedal. */
export const Power = () => (
  <Show when={power() > 0.7 || rigState()?.late}>
    <div class="power" classList={{ high: power() > 0.85, late: rigState()?.late }} role="status">
      <span>
        {rigState()?.late ? "Too much for the pedal: remove something" : `Power ${Math.round(100 * power())}%`}
      </span>
      <i>
        <i style={{ transform: `scaleX(${power()})` }} />
      </i>
    </div>
  </Show>
);
