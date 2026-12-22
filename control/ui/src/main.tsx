import "./base.css";
import { ErrorBoundary, For, type JSX, Match, Show, Switch, untrack } from "solid-js";
import { render } from "solid-js/web";
import { Board } from "./board";
import { Asked } from "./controls";
import { farewell, Icon, Missing, Questions, setTab, type Tab, tab, tuning } from "./parts";
import { Pedal } from "./pedal";
import { Presets, Saving } from "./presets";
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

/** Keeps what breaks to its page, and shows a way out. */
const Safe = (properties: { page?: Tab; children: JSX.Element }) => (
  <ErrorBoundary
    fallback={(problem, again) => (
      <section class="page" hidden={!!properties.page && tab() !== properties.page}>
        <Missing icon="mute" title="This page stopped" text="The pedal plays on. Open the page again.">
          <button type="button" class="wide strong" onClick={again}>
            Open again
          </button>
          <button type="button" class="link" onClick={() => location.reload()}>
            Start the app again
          </button>
          <small class="dim">{String(problem?.message ?? problem)}</small>
        </Missing>
      </section>
    )}
  >
    {properties.children}
  </ErrorBoundary>
);

const App = () => (
  <Safe>
    <Switch>
      <Match when={tab() === "board"}>
        <Safe page="board">
          <Board />
        </Safe>
      </Match>
      <Match when={tab() === "presets"}>
        <Safe page="presets">
          <Presets />
        </Safe>
      </Match>
      <Match when={tab() === "pedal"}>
        <Safe page="pedal">
          <Pedal />
        </Safe>
      </Match>
    </Switch>
    <Safe page="tones">
      <Tones />
    </Safe>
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
    <Show when={tuning()}>
      <Tuner />
    </Show>
    <Saving />
    <Asked />
    <Questions />
    <div role="status">
      <Show when={toast()} keyed>
        <Toast />
      </Show>
    </div>
  </Safe>
);

render(() => <App />, document.body);
