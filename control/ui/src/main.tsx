import "./base.css";
import { createMemo, createRoot, ErrorBoundary, For, type JSX, Match, Show, Switch, untrack } from "solid-js";
import { render } from "solid-js/web";
import { Bindings } from "./binding";
import { Board, clearBoard } from "./board";
import { Asked } from "./controls";
import { afoot, clearFeet } from "./feet";
import { Icon } from "./icons";
import {
  broad,
  farewell,
  live,
  looping,
  setJoining,
  setLooping,
  setTab,
  setTuning,
  type Tab,
  tab,
  tuning,
  wide,
} from "./layers";
import { Floor } from "./live";
import { Looping } from "./looper";
import { forget, Missing, Questions } from "./parts";
import { Network, Pedal } from "./pedal";
import { Presets, Saving } from "./presets";
import { Others } from "./several";
import { rigState, setToast, toast, unknown } from "./state";
import { setPicking, setTrail } from "./store";
import { Tones } from "./tones";
import { Tuner } from "./tuner";
import { setAsked } from "./turn";
import { Silence } from "./volume";
import { Wiring } from "./wiring";
import "./message.css";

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
  /** Whether it is about something that happened while a panel lay over the page. */
  const fresh = !!document.querySelector(".scrim:not(.leaving, .menu)");
  return (
    <div class="toast" classList={{ fresh }} ref={whole}>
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
  setLooping(false);
  setJoining();
  setTrail([]);
  clearFeet();
}

/** Keeps what breaks to its page, and shows a way out. */
const Safe = (properties: { page: Tab; children: JSX.Element }) => (
  <ErrorBoundary
    fallback={(_, again) => (
      <section
        class="page"
        classList={{ listing: properties.page === "presets" }}
        hidden={properties.page === "tones" && tab() !== "tones"}
      >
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

const shows = (name: Tab) => tab() === name || (broad() && name === "board" && playing());
/** Where there is room, the presets stand beside the board, and always so where there is more. */
const playing = () => tab() === "board" || (wide() && tab() === "presets");
const listed = () =>
  wide() ? playing() && (broad() || tab() === "presets") && !live() && !!rigState() : tab() === "presets";

/** The stage page stays while the pedal is away. */
const stands = createRoot(() => createMemo<boolean>((last) => live() && (rigState() ? afoot() : last), false));

const App = () => (
  <>
    <Show when={listed()}>
      <Safe page="presets">
        <Presets />
      </Safe>
      <Show when={wide() && !broad()}>
        <button type="button" class="aside" tabindex="-1" aria-label="Close" onClick={() => setTab("board")} />
      </Show>
    </Show>
    <Switch>
      <Match when={playing()}>
        <Safe page="board">
          <Show when={stands()} fallback={<Board />}>
            <Floor />
          </Show>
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
      <nav class="tabs">
        <For each={tabs.filter(([name]) => name !== "presets" || !broad())}>
          {([name, title]) => (
            <button
              type="button"
              aria-current={shows(name) ? "page" : undefined}
              onClick={() => {
                setPicking(); // nobody goes on choosing
                setTab(name === "presets" && wide() && tab() === name ? "board" : name);
              }}
            >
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
      <Show when={looping()}>
        <Looping />
      </Show>
      <Show when={tuning()}>
        <Tuner />
      </Show>
      <Saving />
      <Network />
      <Wiring />
      <Bindings />
      <Others />
      <Asked />
      <Questions />
    </Over>
    <div role="status">
      <Show when={toast()} keyed>
        <Toast />
      </Show>
      {/* with a neighbor, a new message takes the place of the last one, and never of one that is leaving */}
      <i hidden />
      <Silence />
    </div>
  </>
);

/** Only where there is text to copy or to paste the browser has a menu of its own. */
addEventListener("contextmenu", (event) => {
  if (!(event.target as Element).closest("input, .log")) event.preventDefault();
});

render(() => <App />, document.body);
