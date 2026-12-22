import { Show } from "solid-js";
import type { RigState } from "./gen/rig_pb";
import { rigState } from "./state";
import "./capacity.css";

export const tooMuch = "Too much for the pedal: remove something";

/** How much of the pedal's power the board takes, from pedals that tell it. */
export function Capacity() {
  const state = (): (RigState & { full?: number; late?: boolean }) | undefined => rigState();
  const share = () => Math.min(1, state()?.full ?? 0);
  const percent = () => Math.round(share() * 100);
  return (
    <Show when={share() > 0.7 || state()?.late}>
      <div class="capacity" classList={{ high: share() > 0.85, late: state()?.late }}>
        <span>{state()?.late ? tooMuch : `${percent()}% of the power in use`}</span>
        <i>
          <i style={{ transform: `scaleX(${share()})` }} />
        </i>
      </div>
    </Show>
  );
}
