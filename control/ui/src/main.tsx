import "./base.css";
import { For, Match, Show, Switch, untrack } from "solid-js";
import { render } from "solid-js/web";
import { Board } from "./board";
import { farewell, Icon, Questions, setTab, type Tab, tab, tuning } from "./parts";
import { Pedal } from "./pedal";
import { Presets, Saving, stage } from "./presets";
import { Stage } from "./stage";
import { rigState, toast, unknown } from "./state";
import { Tones } from "./tones";
import { Tuner } from "./tuner";

const tabs: [Tab, string][] = [
  ["board", "Board"],
  ["presets", "Presets"],
  ["tones", "Tones"],
  ["pedal", "Pedal"],
];

function Toast() {
  let whole!: HTMLDivElement;
  farewell(() => whole);
  return (
    <div class="toast" ref={whole}>
      {untrack(toast)}
    </div>
  );
}

const App = () => (
  <>
    <Switch>
      <Match when={tab() === "board"}>
        <Board />
      </Match>
      <Match when={tab() === "presets"}>
        <Presets />
      </Match>
      <Match when={tab() === "pedal"}>
        <Pedal />
      </Match>
    </Switch>
    <Tones />
    <nav>
      <For each={tabs}>
        {([name, title]) => (
          <button type="button" aria-current={tab() === name ? "page" : undefined} onClick={() => setTab(name)}>
            <Icon name={name} />
            {title}
            <Show when={name === "pedal" && !rigState()}>
              <i class="dot" classList={{ bad: unknown() }} />
            </Show>
          </button>
        )}
      </For>
    </nav>
    <Show when={stage()}>
      <Stage />
    </Show>
    <Show when={tuning()}>
      <Tuner />
    </Show>
    <Saving />
    <Questions />
    <div role="status">
      <Show when={toast()} keyed>
        <Toast />
      </Show>
    </div>
  </>
);

render(() => <App />, document.body);
