import "./base.css";
import { ErrorBoundary, For, type JSX, Match, Show, Switch, untrack } from "solid-js";
import { render } from "solid-js/web";
import { Board, clearBoard } from "./board";
import { Asked } from "./controls";
import { Icon } from "./icons";
import { farewell, live, setJoining, setTab, setTuning, type Tab, tab, tuning } from "./layers";
import { forget, Missing, Questions } from "./parts";
import { Network, Pedal } from "./pedal";
import { Presets, Saving } from "./presets";
import { rigState, setToast, toast, unknown } from "./state";
import { setTrail } from "./store";
import { Tones } from "./tones";
import { Tuner } from "./tuner";
import { setAsked } from "./turn";

const tabs: [Tab, string][] = [
  ["board", "Board"],
  ["presets", "Presets"],
  ["tones", "Tones"],
  ["pedal", "Pedal"],
];

function Toast() {
  let whole!: HTMLDivElement;
  farewell(() => whole);
  const now = untrack(toast);
  return (
    <div class="toast" ref={whole}>
      {now?.text}
      <Show when={now?.run}>
        {(run) => (
          <button
            type="button"
            onClick={() => {
              setToast();
              run()();
            }}
          >
            {now?.label}
          </button>
        )}
      </Show>
    </div>
  );
}

/** Closes whatever lies over the pages: what broke may be in there. */
function clear() {
  clearBoard();
  setAsked();
  forget();
  setTuning(false);
  setJoining();
  setTrail([]);
}

/** Keeps what breaks to its page, and shows a way out. */
const Safe = (properties: { page: Tab; children: JSX.Element }) => (
  <ErrorBoundary
    fallback={(problem, again) => (
      <section class="page" hidden={tab() !== properties.page}>
        <Missing icon="restart" title="This page stopped" text="The pedal plays on.">
          <button
            type="button"
            class="wide strong"
            onClick={() => {
              clear();
              again();
            }}
          >
            Open it again
          </button>
          <button type="button" class="wide" onClick={() => location.reload()}>
            Start the app again
          </button>
          <details>
            <summary>Details</summary>
            <small>{String(problem?.message ?? problem)}</small>
          </details>
        </Missing>
      </section>
    )}
  >
    {properties.children}
  </ErrorBoundary>
);

/** What lies over every page. When it breaks it goes, and the page under it stays. */
const Over = (properties: { children: JSX.Element }) => (
  <ErrorBoundary
    fallback={(_, again) => {
      queueMicrotask(() => {
        clear();
        again();
      });
      return null;
    }}
  >
    {properties.children}
  </ErrorBoundary>
);

const App = () => (
  <>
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
    <Show when={!live()}>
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
    </Show>
    <Over>
      <Show when={tuning()}>
        <Tuner />
      </Show>
      <Saving />
      <Network />
      <Asked />
      <Questions />
    </Over>
    <div role="status">
      <Show when={toast()} keyed>
        <Toast />
      </Show>
      {/* with a neighbor, a new message takes the place of the last one, and never of one that is leaving */}
      <i hidden />
    </div>
  </>
);

render(() => <App />, document.body);
