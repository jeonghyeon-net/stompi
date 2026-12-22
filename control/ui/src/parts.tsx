import { createSignal, For, type JSX, Show } from "solid-js";
import { format, group, position, type Range, valueAt } from "./state";

const paths: Record<string, string> = {
  rig: "M4 6h16M4 12h16M4 18h16M8 4v4M16 10v4M10 16v4",
  presets: "M5 4h14v16H5zM9 9h6M9 13h6M9 17h3",
  tones: "M3 7h6l2 2h10v10H3zM3 7V5h6",
  pedal: "M6 3h12v18H6zM12 9a2 2 0 1 0 0-.1M9 16h6",
  tuner: "M12 20V9M8 4v5a4 4 0 0 0 8 0V4",
  save: "M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6",
  power: "M12 3v8M7 6.5a7 7 0 1 0 10 0",
  plus: "M12 5v14M5 12h14",
  back: "M15 5l-7 7 7 7",
  close: "M6 6l12 12M18 6L6 18",
  more: "M6 12h.01M12 12h.01M18 12h.01",
  download: "M12 4v12M7 11l5 5 5-5M5 20h14",
  search: "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13M15.5 15.5L20 20",
  person: "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8M4 21c0-4 3.5-6 8-6s8 2 8 6",
  heart: "M12 20C5 15 3 12 3 8.5A4.5 4.5 0 0 1 12 7a4.5 4.5 0 0 1 9 1.5C21 12 19 15 12 20z",
  verified:
    "M12 3l2.5 2 3.2-.2.8 3.1 2.5 2-1.2 3 .4 3.2-3.1.9-1.9 2.6-3.2-1.1-3.2 1.1L7 17l-3.1-.9.4-3.2-1.2-3 2.5-2 .8-3.1 3.2.2zM8.5 12l2.5 2.5 4.5-5",
  wave: "M3 12h2M8 7v10M12 4v16M16 8v8M19 12h2",
  swap: "M4 8h14l-4-4M20 16H6l4 4",
  levels: "M5 20v-6M5 10V4M12 20v-9M12 7V4M19 20v-4M19 12V4M3 12h4M10 9h4M17 14h4",
  next: "M9 5l7 7-7 7",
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

export const Icon = (props: { name: string }) => (
  <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
    <path d={paths[props.name] ?? paths.utility} />
  </svg>
);

export const color = (name: string) => ({ "--color": `var(--${group(name)})` });

/** A knob, a slider or a fader: drag to turn, tap twice for the default. */
export function Dial(props: {
  range: Range;
  value: number;
  set: (value: number) => void;
  look: "knob" | "slider" | "fader";
}) {
  const at = () => Math.min(1, Math.max(0, position(props.range, props.value)));
  let start = { x: 0, y: 0, at: 0 };
  let tapped = 0;
  const down = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    start = { x: e.clientX, y: e.clientY, at: at() };
    if (e.timeStamp - tapped < 300) {
      props.set(props.range.defaultValue);
      start.at = position(props.range, props.range.defaultValue);
    }
    tapped = e.timeStamp;
  };
  const move = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const box = e.currentTarget.getBoundingClientRect();
    const moved =
      props.look === "slider"
        ? (e.clientX - start.x) / box.width
        : (start.y - e.clientY) / (props.look === "knob" ? 200 : box.height);
    if (Math.abs(moved) > 0.005) tapped = 0;
    props.set(valueAt(props.range, start.at + moved));
  };
  const arc = (to: number) => {
    const angle = (a: number) => ((135 + 270 * a) * Math.PI) / 180;
    const x = (a: number) => 24 + 18 * Math.cos(angle(a));
    const y = (a: number) => 24 + 18 * Math.sin(angle(a));
    return `M${x(0)} ${y(0)}A18 18 0 ${to > 2 / 3 ? 1 : 0} 1 ${x(to)} ${y(to)}`;
  };
  return (
    <div
      class={props.look}
      role="slider"
      tabindex="0"
      aria-label={props.range.title}
      aria-valuenow={props.value}
      aria-valuetext={format(props.range, props.value)}
      onPointerDown={down}
      onPointerMove={move}
      style={{ "--at": at() }}
    >
      <Show when={props.look === "knob"}>
        <svg viewBox="0 0 48 48" aria-hidden="true">
          <path class="track" d={arc(1)} />
          <path class="fill" d={arc(Math.max(at(), 0.001))} />
          <line x1="24" y1="24" x2="24" y2="12" style={{ transform: `rotate(${270 * at() - 135}deg)` }} />
        </svg>
      </Show>
      <span class="title">{props.range.title}</span>
      <span class="value">{format(props.range, props.value)}</span>
    </div>
  );
}

export const Chips = (props: { choices: string[]; chosen: number; choose: (index: number) => void }) => (
  <div class="chips">
    <For each={props.choices}>
      {(choice, i) => (
        <button type="button" classList={{ chosen: i() === props.chosen }} onClick={() => props.choose(i())}>
          {choice}
        </button>
      )}
    </For>
  </div>
);

export type Action = { label: string; run: (name: string) => unknown; danger?: boolean };
type Question = { title: string; text?: string; actions: Action[]; name?: string };

export const [tab, setTab] = createSignal("rig");
export const [tuning, setTuning] = createSignal(false);

const [question, setQuestion] = createSignal<Question>();

/** A sheet from the bottom with a choice of actions. */
export const ask = (title: string, actions: Action[], text?: string) => setQuestion({ title, text, actions });

/** A sheet that asks for a name. */
export const name = (title: string, value: string, label: string, run: (name: string) => unknown) =>
  setQuestion({ title, name: value, actions: [{ label, run }] });

export function Sheet(props: { title: string; close: () => void; children: JSX.Element; full?: boolean }) {
  return (
    <div class="scrim">
      <button type="button" class="backdrop" aria-label="Close" onClick={props.close} />
      <div class="sheet" classList={{ full: props.full }}>
        <div class="top">
          <h2>{props.title}</h2>
          <button type="button" class="tool" aria-label="Close" onClick={props.close}>
            <Icon name="close" />
          </button>
        </div>
        {props.children}
      </div>
    </div>
  );
}

export const Questions = () => (
  <Show when={question()}>
    {(q) => (
      <Sheet title={q().title} close={() => setQuestion()}>
        <Show when={q().text}>
          <p class="dim">{q().text}</p>
        </Show>
        <Show when={q().name !== undefined}>
          <input
            value={q().name}
            maxLength={60}
            autofocus
            ref={(input) => setTimeout(() => input.focus())}
            onInput={(e) => setQuestion({ ...q(), name: e.currentTarget.value })}
          />
        </Show>
        <For each={q().actions}>
          {(action) => (
            <button
              type="button"
              class="wide"
              classList={{ danger: action.danger }}
              disabled={q().name !== undefined && !q().name?.trim()}
              onClick={() => {
                const text = q().name?.trim() ?? "";
                setQuestion();
                action.run(text);
              }}
            >
              {action.label}
            </button>
          )}
        </For>
        <button type="button" class="wide quiet" onClick={() => setQuestion()}>
          Cancel
        </button>
      </Sheet>
    )}
  </Show>
);

export const Switch = (props: { on: boolean; title: string; set: (on: boolean) => void }) => (
  <button
    type="button"
    class="switch"
    aria-label={props.title}
    aria-pressed={props.on}
    onClick={() => props.set(!props.on)}
  />
);

/** A picture from the internet, or an icon without one. */
export function Picture(props: { of?: string | null; icon: string; class: string }) {
  const [broken, setBroken] = createSignal("");
  return (
    <span class={props.class}>
      <Show when={props.of && props.of !== broken()} fallback={<Icon name={props.icon} />}>
        <img src={props.of ?? ""} alt="" loading="lazy" onError={() => setBroken(props.of ?? "")} />
      </Show>
    </span>
  );
}

/** A page for the phone's browser. */
export const Link = (props: { to: string; children?: JSX.Element }) => (
  <Show when={/^https?:/.test(props.to)}>
    <a href={props.to} target="_blank" rel="noreferrer">
      {props.children ?? props.to.replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "")}
    </a>
  </Show>
);
