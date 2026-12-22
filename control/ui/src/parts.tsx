import { createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { format, group, position, type Range, valueAt } from "./state";

const circle = (x: number, y: number, radius: number) =>
  `M${x - radius} ${y}a${radius} ${radius} 0 1 0 ${2 * radius} 0a${radius} ${radius} 0 1 0 ${-2 * radius} 0`;
const paths: Record<string, string> = {
  board: `M7 3h10a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2${circle(9, 8, 1.6)}${circle(15, 8, 1.6)}${circle(12, 16, 2)}`,
  presets: "M4 9.5h16v10H4zM6 6.5h12M8 3.5h8M8 13h.01M11 13h5M8 16h.01M11 16h5",
  tones: "M3 8h18v11H3zM8 8V5.5h8V8M3 13h18M7 16h.01M10.5 16h.01M14 16h.01M17.5 16h.01",
  pedal: `M3 7h18v11H3z${circle(8, 12.5, 2)}${circle(16, 12.5, 2)}M8 12.5v-2M16 12.5l1.4-1.4M7 4.5V7M17 4.5V7`,
  tuner: "M12 21v-8M8 3v6a4 4 0 0 0 8 0V3",
  stage: "M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5",
  adjust: `M4 7h9M17 7h3M4 17h3M11 17h9${circle(15, 7, 2)}${circle(9, 17, 2)}`,
  save: "M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6",
  power: "M12 3v8M7 6.5a7 7 0 1 0 10 0",
  plus: "M12 5v14M5 12h14",
  minus: "M5 12h14",
  back: "M15 5l-7 7 7 7",
  next: "M9 5l7 7-7 7",
  up: "M12 19V5M6 11l6-6 6 6",
  down: "M12 5v14M6 13l6 6 6-6",
  close: "M6 6l12 12M18 6L6 18",
  check: "M5 12.5l4.5 4.5L19 7.5",
  more: `${circle(6, 12, 0.5)}${circle(12, 12, 0.5)}${circle(18, 12, 0.5)}`,
  play: "M8 5.5v13l10.5-6.5z",
  outside: "M9 6h9v9M18 6L6 18",
  edit: "M5 19l1-4L16 5l3 3L9 18z",
  trash: "M5 7h14M9 7V4.5h6V7M7 7l1 13h8l1-13",
  download: "M12 4v11M7.5 10.5L12 15l4.5-4.5M6 19.5h12",
  search: `${circle(10.5, 10.5, 6)}M15 15l5 5`,
  person: `${circle(12, 8, 4)}M4.5 20.5c0-4 3.5-6 7.5-6s7.5 2 7.5 6`,
  heart: "M12 20C5 15 3 12 3 8.5A4.5 4.5 0 0 1 12 7a4.5 4.5 0 0 1 9 1.5C21 12 19 15 12 20z",
  verified:
    "M12 3l2.5 2 3.2-.2.8 3.1 2.5 2-1.2 3 .4 3.2-3.1.9-1.9 2.6-3.2-1.1-3.2 1.1L7 17l-3.1-.9.4-3.2-1.2-3 2.5-2 .8-3.1 3.2.2zM8.5 12l2.5 2.5 4.5-5",
  wave: "M3 12h2M8 7v10M12 4v16M16 8v8M19 12h2",
  swap: "M4 8h14l-4-4M20 16H6l4 4",
  levels: "M5 20v-6M5 10V4M12 20v-9M12 7V4M19 20v-4M19 12V4M3 12h4M10 9h4M17 14h4",
  wifi: "M3 9.5a13 13 0 0 1 18 0M6 13a8.5 8.5 0 0 1 12 0M9 16.3a4.3 4.3 0 0 1 6 0M12 19.5h.01",
  lock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3",
  update: "M20 12a8 8 0 1 1-2.5-5.8M20 4v4.5h-4.5",
  chart: "M4 20h16M7 16v-4M12 16V6M17 16v-7",
  mono: `${circle(9, 12, 5)}${circle(15, 12, 5)}`,
  sound: "M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM15.5 9a4 4 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11",
  mute: "M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM16 9.5l5 5M21 9.5l-5 5",
  dynamics: "M4 18h4l4-12 4 12h4",
  drive: "M4 12h4l2-6 4 12 2-6h4",
  amp: "M3 6h18v12H3zM7 10h.01M11 10h.01M15 10h.01M6 14h12",
  cabinet: "M4 4h16v16H4zM12 12m-4 0a4 4 0 1 0 8 0a4 4 0 1 0-8 0",
  eq: "M6 4v16M12 4v16M18 4v16M4 14h4M10 8h4M16 12h4",
  filter: "M3 8h8c4 0 5 10 10 10",
  modulation: "M3 12c3-6 6-6 9 0s6 6 9 0",
  pitch: "M9 18V6l10-2v12M9 18a2 2 0 1 1-4 0 2 2 0 0 1 4 0M19 16a2 2 0 1 1-4 0 2 2 0 0 1 4 0",
  delay: "M4 12h2M9 12h2M14 12h2M19 12h1M4 8v8",
  reverb:
    "M12 12m-2 0a2 2 0 1 0 4 0a2 2 0 1 0-4 0M7 7a7 7 0 0 0 0 10M17 7a7 7 0 0 1 0 10M4 4a11 11 0 0 0 0 16M20 4a11 11 0 0 1 0 16",
  utility: "M4 8h10M18 8h2M4 16h2M10 16h10M16 6v4M8 14v4",
};

export const Icon = (properties: { name: string }) => (
  <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
    <path d={paths[properties.name] ?? paths.utility} />
  </svg>
);

export type Tab = "board" | "presets" | "tones" | "pedal";
export const [tab, setTab] = createSignal<Tab>("board");
export const [tuning, setTuning] = createSignal(false);

const layers: (() => void)[] = [];
/** Lets the back button of the phone close what is on top. */
export function layer(close: () => void) {
  layers.push(close);
  onCleanup(() => layers.splice(layers.lastIndexOf(close), 1));
}
// main.dart calls it, and leaves the app if there was nothing to close
Object.assign(window, {
  back: () => {
    const close = layers.at(-1) ?? (tab() === "board" ? undefined : () => setTab("board"));
    close?.();
    return !!close;
  },
});

/** Keeps the screen on, where the phone lets a page do that. */
export function stayAwake() {
  const lock = navigator.wakeLock?.request("screen").catch(() => undefined);
  onCleanup(() => lock?.then((granted) => granted?.release()));
}

/** A panel from below: pull it down to close it. */
export function Sheet(properties: { title: string; close: () => void; children: JSX.Element; full?: boolean }) {
  const [leaving, setLeaving] = createSignal(false);
  const [pulled, setPulled] = createSignal(0);
  let start: number | undefined;
  let timer = 0;
  const leave = () => {
    setLeaving(true);
    clearTimeout(timer);
    timer = setTimeout(properties.close, 180);
  };
  const end = () => {
    if (pulled() > 90) leave();
    else setPulled(0);
    start = undefined;
  };
  layer(leave);
  onCleanup(() => clearTimeout(timer));
  return (
    <div class="scrim">
      <button type="button" class="back" tabindex="-1" aria-label="Close" onClick={leave} />
      <div
        class="sheet"
        classList={{ full: properties.full, leaving: leaving() }}
        style={{ transform: pulled() ? `translateY(${pulled()}px)` : undefined }}
        role="dialog"
        aria-modal="true"
        aria-label={properties.title}
      >
        <div
          class="top"
          onPointerDown={(event) => {
            start = event.clientY;
          }}
          onPointerMove={(event) => start !== undefined && setPulled(Math.max(0, event.clientY - start))}
          onPointerUp={end}
          onPointerCancel={end}
        >
          <h2>{properties.title}</h2>
          <button type="button" class="tool" aria-label="Close" onClick={leave}>
            <Icon name="close" />
          </button>
        </div>
        {properties.children}
      </div>
    </div>
  );
}

export type Action = { label: string; run: (name: string) => unknown; danger?: boolean; icon?: string };
type Question = { title: string; text?: string; actions: Action[]; name?: string };
const [question, setQuestion] = createSignal<Question>();

/** Asks what to do, in a sheet. */
export const ask = (title: string, actions: Action[], text?: string) => setQuestion({ title, text, actions });

/** Asks for a name, in a sheet. */
export const name = (title: string, value: string, label: string, run: (name: string) => unknown) =>
  setQuestion({ title, name: value, actions: [{ label, run }] });

export function Questions() {
  const [text, setText] = createSignal("");
  const choose = (action: Action) => {
    setQuestion();
    action.run(text().trim());
  };
  return (
    <Show when={question()} keyed>
      {(asked) => {
        setText(asked.name ?? "");
        const typed = asked.name !== undefined;
        return (
          <Sheet title={asked.title} close={() => setQuestion()}>
            <Show when={asked.text}>
              <p class="dim">{asked.text}</p>
            </Show>
            <Show
              when={typed || asked.actions.length === 1}
              fallback={
                <div class="box">
                  <For each={asked.actions}>
                    {(action) => (
                      <button
                        type="button"
                        class="item"
                        classList={{ danger: action.danger }}
                        onClick={() => choose(action)}
                      >
                        <Show when={action.icon}>{(icon) => <Icon name={icon()} />}</Show>
                        <span>{action.label}</span>
                        <i />
                      </button>
                    )}
                  </For>
                </div>
              }
            >
              <form
                class="ask"
                onSubmit={(event) => {
                  event.preventDefault();
                  choose(asked.actions[0]);
                }}
              >
                <Show when={typed}>
                  <input
                    value={text()}
                    maxLength={60}
                    aria-label="Name"
                    enterkeyhint="done"
                    ref={(input) => setTimeout(() => input.select())}
                    onInput={(event) => setText(event.currentTarget.value)}
                  />
                </Show>
                <button
                  type="submit"
                  class="wide strong"
                  classList={{ danger: asked.actions[0].danger }}
                  disabled={typed && !text().trim()}
                >
                  {asked.actions[0].label}
                </button>
              </form>
            </Show>
          </Sheet>
        );
      }}
    </Show>
  );
}

export const Switch = (properties: { on: boolean; title: string; set: (on: boolean) => void }) => (
  <button
    type="button"
    class="switch"
    role="switch"
    aria-label={properties.title}
    aria-checked={properties.on}
    onClick={() => properties.set(!properties.on)}
  />
);

export const Search = (properties: {
  title: string;
  value?: string;
  input: (words: string) => void;
  children?: JSX.Element;
}) => (
  <div class="search">
    <Icon name="search" />
    <input
      type="search"
      enterkeyhint="search"
      autocomplete="off"
      placeholder={properties.title}
      aria-label={properties.title}
      value={properties.value ?? ""}
      onInput={(event) => properties.input(event.currentTarget.value)}
      onKeyDown={(event) => event.key === "Enter" && event.currentTarget.blur()}
    />
    {properties.children}
  </div>
);

export const Missing = (properties: { icon: string; title: string; text?: string }) => (
  <div class="missing">
    <Icon name={properties.icon} />
    <h2>{properties.title}</h2>
    <Show when={properties.text}>
      <p class="dim">{properties.text}</p>
    </Show>
  </div>
);

export const Away = () => (
  <Missing icon="pedal" title="Looking for the pedal…" text="This page fills when the pedal is on and near." />
);

/** A picture from the internet, or an icon without one. */
export function Picture(properties: { of?: string | null; icon: string; class: string }) {
  const [state, setState] = createSignal<"" | "shown" | "broken">("");
  return (
    <span class={properties.class}>
      <Show when={properties.of && state() !== "broken"} fallback={<Icon name={properties.icon} />}>
        <img
          src={properties.of ?? ""}
          alt=""
          loading="lazy"
          decoding="async"
          class={state()}
          onLoad={() => setState("shown")}
          onError={() => setState("broken")}
        />
      </Show>
    </span>
  );
}

/** A page for the phone's browser. */
export const Link = (properties: { to: string; class?: string; children?: JSX.Element }) => (
  <Show when={/^https?:/.test(properties.to)}>
    <a class={properties.class ?? "link"} href={properties.to} target="_blank" rel="noreferrer">
      {properties.children ?? properties.to.replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "")}
    </a>
  </Show>
);

// Only for the old rig, until the board takes its place.
export const color = (name: string) => ({ "--color": `var(--${group(name)})` });

/** A knob, a slider or a fader: drag to turn, tap twice for the default. */
export function Dial(properties: {
  range: Range;
  value: number;
  set: (value: number) => void;
  look: "knob" | "slider" | "fader";
}) {
  const at = () => Math.min(1, Math.max(0, position(properties.range, properties.value)));
  let start = { x: 0, y: 0, at: 0 };
  let tapped = 0;
  const down = (event: PointerEvent & { currentTarget: HTMLElement }) => {
    event.currentTarget.setPointerCapture(event.pointerId);
    start = { x: event.clientX, y: event.clientY, at: at() };
    if (event.timeStamp - tapped < 300) {
      properties.set(properties.range.defaultValue);
      start.at = position(properties.range, properties.range.defaultValue);
    }
    tapped = event.timeStamp;
  };
  const move = (event: PointerEvent & { currentTarget: HTMLElement }) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const box = event.currentTarget.getBoundingClientRect();
    const moved =
      properties.look === "slider"
        ? (event.clientX - start.x) / box.width
        : (start.y - event.clientY) / (properties.look === "knob" ? 200 : box.height);
    if (Math.abs(moved) > 0.005) tapped = 0;
    properties.set(valueAt(properties.range, start.at + moved));
  };
  const arc = (to: number) => {
    const angle = (a: number) => ((135 + 270 * a) * Math.PI) / 180;
    const x = (a: number) => 24 + 18 * Math.cos(angle(a));
    const y = (a: number) => 24 + 18 * Math.sin(angle(a));
    return `M${x(0)} ${y(0)}A18 18 0 ${to > 2 / 3 ? 1 : 0} 1 ${x(to)} ${y(to)}`;
  };
  return (
    <div
      class={properties.look}
      role="slider"
      tabindex="0"
      aria-label={properties.range.title}
      aria-valuenow={properties.value}
      aria-valuetext={format(properties.range, properties.value)}
      onPointerDown={down}
      onPointerMove={move}
      style={{ "--at": at() }}
    >
      <Show when={properties.look === "knob"}>
        <svg viewBox="0 0 48 48" aria-hidden="true">
          <path class="track" d={arc(1)} />
          <path class="fill" d={arc(Math.max(at(), 0.001))} />
          <line x1="24" y1="24" x2="24" y2="12" style={{ transform: `rotate(${270 * at() - 135}deg)` }} />
        </svg>
      </Show>
      <span class="title">{properties.range.title}</span>
      <span class="value">{format(properties.range, properties.value)}</span>
    </div>
  );
}

export const Chips = (properties: { choices: string[]; chosen: number; choose: (index: number) => void }) => (
  <div class="chips">
    <For each={properties.choices}>
      {(choice, i) => (
        <button type="button" classList={{ chosen: i() === properties.chosen }} onClick={() => properties.choose(i())}>
          {choice}
        </button>
      )}
    </For>
  </div>
);
