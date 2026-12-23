import { createEffect, createMemo, createSignal, For, on, onCleanup, Show } from "solid-js";
import { Bar, Choice } from "./controls";
import { tread } from "./feet";
import { Target_Action } from "./gen/controllers_pb";
import {
  LooperSettings_Click as Click,
  type LooperSettings,
  LooperState_Mode as Mode,
  LooperSettings_Start as Start,
  LooperSettings_Stop as Stop,
} from "./gen/looper_pb";
import { Icon } from "./icons";
import { farewell, layer, Sheet, setLooping, stayAwake } from "./layers";
import { away, Switch } from "./parts";
import { act, ahead, hush, looper, looperState, type Range, rig, rigState } from "./state";
import { type Hold, knock } from "./turn";
import "./looper.css";

const delivered = { start: Start.COUNTED, count: 1, beats: 4, bars: 4 } as LooperSettings;
const lengths = [0, 1, 2, 4, 8, 12, 16];

/** A few words, one of which holds. */
function Words<Value extends number>(properties: {
  title: string;
  of: [value: Value, title: string][];
  now: Value | undefined;
  set: (value: Value) => void;
}) {
  return (
    <div
      class="control words"
      style={{ "--across": properties.of.length }}
      role="radiogroup"
      aria-label={properties.title}
    >
      <span>{properties.title}</span>
      <div>
        <For each={properties.of}>
          {([value, title]) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              class="option"
              role="radio"
              aria-checked={properties.now === value}
              onClick={() => {
                knock(8);
                properties.set(value);
              }}
            >
              {title}
            </button>
          )}
        </For>
      </div>
    </div>
  );
}

/** Where the loop is, between what the pedal tells of it. */
function clock() {
  const [now, setNow] = createSignal(0);
  let came = 0;
  createEffect(
    on(looperState, () => {
      came = performance.now();
      setNow(0);
    }),
  );
  const mode = () => looperState()?.mode ?? Mode.EMPTY;
  const moves = createMemo(() => ![Mode.EMPTY, Mode.ARMED, Mode.STOPPED].includes(mode()));
  createEffect(() => {
    if (!moves()) return;
    let next = requestAnimationFrame(function draw() {
      setNow((performance.now() - came) / 1000);
      next = requestAnimationFrame(draw);
    });
    onCleanup(() => cancelAnimationFrame(next));
  });
  return () => {
    const { position = 0, length = 0, speed = 1 } = looperState() ?? {};
    if (!moves()) return position;
    if (mode() === Mode.COUNTING) return Math.min(position + now(), -0.001);
    if (mode() === Mode.RECORDING) return Math.min(position + now(), length || Number.POSITIVE_INFINITY);
    const at = position + now() * speed;
    return length ? ((at % length) + length) % length : 0;
  };
}

const clockTime = (seconds: number) =>
  `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;

/** The looper of the pedal: to read from a stand, and to press without looking. */
export function Looping() {
  looperState.hold();
  const [adjusting, setAdjusting] = createSignal(false);
  const settings = ahead(
    () => looperState()?.settings ?? delivered,
    (next) => looper.configure(next),
  );
  let whole!: HTMLElement;
  layer(
    () => setLooping(false),
    () => whole,
  );
  farewell(() => whole);
  stayAwake();
  hush(); // it would lie on what can be pressed
  const position = clock();
  const state = () => looperState();
  const mode = () => state()?.mode ?? Mode.EMPTY;
  const full = () => mode() >= Mode.PLAYING;
  /** The loop was cleared, and can come back. */
  const lost = () => mode() === Mode.EMPTY && !!state()?.cleared;
  const bar = () => (state()?.beat ?? 0) * settings.now().beats;
  const bars = () => (bar() ? Math.round((state()?.length ?? 0) / bar()) : 0);
  const does = (action: Target_Action, number = 0) => {
    knock(15);
    return tread({ action, number });
  };
  const press = () => does(mode() === Mode.STOPPED ? Target_Action.LOOP_PLAY : Target_Action.LOOP_RECORD);

  /** It goes on as soon as the guitar plays. */
  const listens = () => mode() === Mode.ARMED || (!!state()?.waits && settings.now().overdub === Start.PLAYED);
  /** The beat of the count-in, and the bar. */
  const counted = () => {
    const { beats, count } = settings.now();
    // a count-in with a MIDI clock may begin before its first bar
    const beat = Math.floor(position() / (state()?.beat || 1) + 0.001);
    return { beat: (((beat % beats) + beats) % beats) + 1, bar: Math.max(1, Math.floor(beat / beats) + count + 1) };
  };
  const word = () => {
    if (!state()) return away().title;
    if (mode() === Mode.PLAYING && state()?.waits) return listens() ? "Play now" : "Overdub next";
    if (mode() === Mode.PLAYING && state()?.stopping) return "Stopping";
    if (mode() === Mode.PLAYING && state()?.once) return "Playing once";
    return ["Ready", counted().beat, "Play now", "Recording", "Playing", "Overdub", "Stopped"][mode()];
  };
  /** What a press does. */
  const hint = () => {
    if (!state()) return away().text;
    const { start, count, overdubs } = settings.now();
    switch (mode()) {
      case Mode.EMPTY:
        if (start === Start.PLAYED) return "Press, then play when you like";
        return start === Start.COUNTED
          ? `Press, then play after ${count > 1 ? `${count} bars` : "1 bar"}`
          : "Press to record";
      case Mode.COUNTING:
        return "Press to cancel";
      case Mode.ARMED:
        return "It records from your first note";
      case Mode.RECORDING:
        return overdubs ? "Press to end it and overdub" : "Press to end it and play";
      case Mode.PLAYING:
        if (state()?.waits)
          return settings.now().overdub === Start.PLAYED
            ? "It overdubs from your first note"
            : "As soon as the loop starts again";
        return state()?.stopping ? "Press to play on" : "Press to overdub";
      case Mode.OVERDUBBING:
        return "Press to only play";
      default:
        return "Press to play";
    }
  };
  /** How far it is, in bars or in seconds. */
  const far = () => {
    const { length = 0 } = state() ?? {};
    if (mode() === Mode.COUNTING) {
      const { count } = settings.now();
      return count > 1 ? `Count-in, bar ${counted().bar} of ${count}` : "Count-in";
    }
    if (mode() < Mode.RECORDING) return "";
    if (!bar()) return clockTime(mode() === Mode.RECORDING ? position() : length);
    const at = Math.floor(position() / bar() + 0.001) + 1;
    if (mode() === Mode.RECORDING) return length ? `Bar ${at} of ${bars()}` : `Bar ${at}`;
    const beats = Math.round(length / (state()?.beat || 1));
    if (beats % settings.now().beats) return `${beats} beats`;
    return mode() === Mode.STOPPED
      ? `${bars()} ${bars() > 1 ? "bars" : "bar"}`
      : `Bar ${Math.min(at, bars())} of ${bars()}`;
  };
  /** What of the ring is filled: the loop, or the bar while nobody knows how long it gets. */
  const part = () => {
    const { length = 0 } = state() ?? {};
    if (mode() === Mode.COUNTING) return Math.max(0, 1 + position() / (settings.now().count * bar() || 1));
    if (mode() === Mode.RECORDING && !length) return (position() / (bar() || 2)) % 1 || 0;
    return length ? position() / length : 0;
  };
  /** The beats around the ring, with the bars longer. */
  const marks = createMemo(
    () => {
      const beat = state()?.beat ?? 0;
      const { beats, count } = settings.now();
      if (!beat || mode() === Mode.EMPTY) return { all: 0, beats };
      const all = mode() === Mode.COUNTING ? count * beats : Math.round((state()?.length || bar()) / beat);
      return { all: all > 64 ? Math.round(all / beats) : all, beats: all > 64 ? 4 : beats };
    },
    undefined,
    { equals: (one, other) => one.all === other.all && one.beats === other.beats },
  );
  const start = () => {
    const { start, count } = settings.now();
    return start === Start.COUNTED ? count : start === Start.PLAYED ? 10 : 0;
  };
  const tap = () => act(() => rig.tap({}));

  return (
    <section
      ref={whole}
      class="page over looping"
      data-does={
        state()?.waits ? "overdub" : ["ready", "record", "record", "record", "play", "overdub", "stop"][mode()]
      }
      role="dialog"
      aria-label="Looper"
      tabindex="-1"
    >
      <header>
        <h1>Looper</h1>
        <button
          type="button"
          class="pill"
          aria-label="Tap the tempo"
          disabled={!state()}
          onPointerDown={tap}
          onKeyDown={(event) => event.key === "Enter" && tap()}
        >
          {(rigState()?.tempo ?? 120).toFixed(0)}
          <small class="dim">Tap</small>
        </button>
        <button type="button" class="tool" aria-label="Set up" disabled={!state()} onClick={() => setAdjusting(true)}>
          <Icon name="adjust" />
        </button>
        <button type="button" class="tool" aria-label="Close" onClick={() => setLooping(false)}>
          <Icon name="close" />
        </button>
      </header>
      <button
        type="button"
        class="surface"
        disabled={!state()}
        onPointerDown={(event) => !event.button && press()}
        onKeyDown={(event) => {
          if (event.repeat || !["Enter", " "].includes(event.key)) return;
          event.preventDefault();
          press();
        }}
      >
        <svg viewBox="0 0 200 200" aria-hidden="true">
          <circle cx="100" cy="100" r="90" />
          <circle class="far" cx="100" cy="100" r="90" pathLength="1" stroke-dasharray={`${part()} 2`} />
          <For each={Array.from({ length: marks().all })}>
            {(_, index) => (
              <path
                classList={{ first: index() % marks().beats === 0 }}
                d={`M100 ${index() % marks().beats ? 4 : 1}V19`}
                transform={`rotate(${(index() * 360) / marks().all} 100 100)`}
              />
            )}
          </For>
        </svg>
        <span class="reads" classList={{ counted: mode() === Mode.COUNTING }} role="status">
          <b classList={{ long: `${word()}`.length > 9 }}>{word()}</b>
          <Show when={listens()} fallback={<strong>{far()}</strong>}>
            <Heard loud={state()?.guitar ?? -90} threshold={settings.now().threshold} />
          </Show>
          <small>{hint()}</small>
        </span>
      </button>
      <div class="plan" inert={!state()}>
        <Show
          when={full()}
          fallback={
            <>
              <Words
                title="Start"
                of={[
                  [0, "At once"],
                  [1, "Count 1 bar"],
                  [2, "Count 2 bars"],
                  [10, "When I play"],
                ]}
                now={start()}
                set={(to) =>
                  settings.set(
                    to === 10
                      ? { start: Start.PLAYED }
                      : to
                        ? { start: Start.COUNTED, count: to }
                        : { start: Start.AT_ONCE },
                  )
                }
              />
              <Words
                title="Length in bars"
                of={lengths.map((bars) => [bars, bars ? `${bars}` : "Free"])}
                now={settings.now().bars}
                set={(bars) => settings.set({ bars })}
              />
            </>
          }
        >
          <Words
            title="Overdub"
            of={[
              [Start.AT_ONCE, "At once"],
              [Start.COUNTED, "At the start"],
              [Start.PLAYED, "When I play"],
            ]}
            now={settings.now().overdub}
            set={(overdub) => settings.set({ overdub })}
          />
          <div class="control words" style={{ "--across": 3 }}>
            <span>The loop</span>
            <div>
              <button
                type="button"
                class="option"
                aria-pressed={settings.now().half}
                onClick={() => settings.set({ half: !settings.now().half })}
              >
                Half speed
              </button>
              <button
                type="button"
                class="option"
                aria-pressed={settings.now().reverse}
                onClick={() => settings.set({ reverse: !settings.now().reverse })}
              >
                Backwards
              </button>
              <button
                type="button"
                class="option"
                aria-pressed={state()?.once}
                onClick={() => does(Target_Action.LOOP_ONCE)}
              >
                Play once
              </button>
            </div>
          </div>
        </Show>
      </div>
      <div class="deeds">
        <button
          type="button"
          disabled={mode() === Mode.EMPTY}
          onPointerDown={() => (mode() === Mode.STOPPED ? press() : does(Target_Action.LOOP_PLAY, 1))}
        >
          <Icon name={mode() === Mode.STOPPED ? "play" : "stop"} />
          {mode() === Mode.STOPPED ? "Play" : "Stop"}
        </button>
        <button type="button" disabled={!state()?.layers && !lost()} onClick={() => does(Target_Action.LOOP_UNDO, 1)}>
          <Icon name="undo" />
          {lost() ? "Undo clear" : state()?.layers ? `Undo ${state()?.layers}` : "Undo"}
        </button>
        <button type="button" disabled={!state()?.undone} onClick={() => does(Target_Action.LOOP_UNDO, 2)}>
          <Icon name="redo" />
          Redo
        </button>
        <button type="button" disabled={!full()} onClick={() => does(Target_Action.LOOP_CLEAR)}>
          <Icon name="trash" />
          Clear
        </button>
      </div>
      <Show when={adjusting() && state()}>
        <Adjusting now={settings.now()} set={settings.set} close={() => setAdjusting(false)} />
      </Show>
    </section>
  );
}

/** How loud the guitar is, and where the recording starts. */
const Heard = (properties: { loud: number; threshold: number }) => {
  const part = (loud: number) => `${Math.max(0, Math.min(100, ((loud + 80) / 80) * 100))}%`;
  return (
    <span class="loud" aria-hidden="true">
      <i style={{ width: part(properties.loud) }} />
      <i class="mark" style={{ left: part(properties.threshold) }} />
    </span>
  );
};

/** What nobody changes while playing. */
function Adjusting(properties: {
  now: LooperSettings;
  set: (next: Partial<LooperSettings>) => void;
  close: () => void;
}) {
  const range = (title: string, unit: string, min: number, max: number, defaultValue: number): Range => ({
    ...{ title, unit, min, max, defaultValue },
    log: false,
    choices: [],
  });
  const hold = (name: "clickLevel" | "level" | "feedback" | "threshold" | "fade", range: Range): Hold => ({
    range,
    value: () => properties.now[name],
    set: (to) => properties.set({ [name]: to }),
  });
  const choice = (
    name: "beats" | "click" | "stop" | "quantize",
    title: string,
    choices: string[],
    first = 0,
  ): Hold => ({
    range: { ...range(title, "", first, first + choices.length - 1, first), choices },
    value: () => properties.now[name],
    set: (to) => properties.set({ [name]: to }),
  });
  return (
    <Sheet title="Set up the looper" close={properties.close} side full>
      <div class="controls">
        <Words
          title="After the recording"
          of={[
            [0, "Play"],
            [1, "Overdub"],
          ]}
          now={+properties.now.overdubs}
          set={(to) => properties.set({ overdubs: !!to })}
        />
        <Choice hold={choice("beats", "Beats in a bar", ["2", "3", "4", "5", "6", "7"], 2)} />
        <Choice hold={choice("click", "Click", ["off", "count-in", "recording", "always"])} />
        <Show when={properties.now.click !== Click.SILENT}>
          <Bar hold={hold("clickLevel", range("Click level", "dB", -40, 0, -12))} />
        </Show>
        <Bar hold={hold("level", range("Loop level", "dB", -40, 6, 0))} />
        <Bar hold={hold("feedback", range("What an overdub leaves", "%", 0, 100, 100))} />
        <Choice hold={choice("stop", "Stop", ["at once", "at the end", "fade out"])} />
        <Show when={properties.now.stop === Stop.FADE}>
          <Bar hold={hold("fade", range("Fade", "s", 0.5, 10, 3))} />
        </Show>
        <Choice hold={choice("quantize", "End a free loop", ["at the press", "on the beat", "on the bar"])} />
        <Bar hold={hold("threshold", range("Starts when I play louder than", "dB", -50, -20, -40))} />
        <div class="control">
          <span>The button of the pedal works the looper. To pair, hold it for five seconds.</span>
          <Switch
            title="The button of the pedal works the looper"
            on={properties.now.button}
            set={(button) => properties.set({ button })}
          />
        </div>
      </div>
    </Sheet>
  );
}
