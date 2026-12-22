import { For, Match, Show, Switch } from "solid-js";
import { render } from "solid-js/web";
import { Board } from "./board";
import { Icon, Questions, setTab, tab, tuning } from "./parts";
import { Pedal } from "./pedal";
import { Presets } from "./presets";

import { rigState, toast, unknown } from "./state";
import { Tones } from "./tones";
import { Tuner } from "./tuner";
import "./style.css";

const tabs = [
  { name: "rig", title: "Rig" },
  { name: "presets", title: "Presets" },
  { name: "tones", title: "Tones" },
  { name: "pedal", title: "Pedal" },
];

function App() {
  return (
    <>
      <Switch>
        <Match when={tab() === "rig"}>
          <Board />
        </Match>
        <Match when={tab() === "presets"}>
          <Presets />
        </Match>
        <Match when={tab() === "tones"}>
          <Tones />
        </Match>
        <Match when={tab() === "pedal"}>
          <Pedal />
        </Match>
      </Switch>
      <nav>
        <For each={tabs}>
          {(t) => (
            <button type="button" classList={{ chosen: tab() === t.name }} onClick={() => setTab(t.name)}>
              <Icon name={t.name} />
              {t.title}
              <Show when={t.name === "pedal"}>
                <i class="dot" classList={{ ok: !!rigState(), bad: unknown() }} />
              </Show>
            </button>
          )}
        </For>
      </nav>
      <Show when={tuning()}>
        <Tuner />
      </Show>
      <Questions />
      <Show when={toast()}>
        <div class="toast">{toast()}</div>
      </Show>
    </>
  );
}

render(() => <App />, document.body);
