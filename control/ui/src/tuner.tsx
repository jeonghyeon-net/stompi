import { createSignal, For, onCleanup } from "solid-js";
import type { TunerState } from "./gen/tuner_pb";
import { Chips, Dial, Icon, setTuning } from "./parts";
import { act, throttle, tuner } from "./state";

const notes = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"];
const strings = { Guitar: [40, 45, 50, 55, 59, 64], Bass: [28, 33, 38, 43] };
const [instrument, setInstrument] = createSignal<keyof typeof strings>("Guitar");

export function Tuner() {
  const [state, setState] = createSignal<TunerState>();
  const [reference, setReference] = createSignal(440);
  const [mute, setMute] = createSignal(true);
  const stop = new AbortController();
  const set = (on: boolean) => act(() => tuner.set({ on, reference: reference(), mute: mute() }));
  const sendReference = throttle(() => set(true));
  const wait = setTimeout(() => set(true), 1000);
  (async () => {
    for await (const next of tuner.watch({}, { signal: stop.signal })) {
      if (next.settings) {
        if (!state()) {
          clearTimeout(wait);
          setReference(next.settings.reference || 440);
        }
        setMute(next.settings.mute);
        if (!next.settings.on && !stop.signal.aborted) set(true);
      }
      setState(next);
    }
  })().catch(() => {});
  onCleanup(() => {
    clearTimeout(wait);
    stop.abort();
    set(false);
  });
  const note = () => state()?.note ?? -1;
  const cents = () => state()?.cents ?? 0;
  const tune = () => (note() < 0 ? "" : Math.abs(cents()) <= 1 ? "ok" : Math.abs(cents()) <= 10 ? "near" : "far");
  const name = (midi: number) => notes[((midi % 12) + 12) % 12];

  return (
    <div class="tuner">
      <header>
        <div class="name">Tuner</div>
        <button type="button" class="tool" aria-label="Close" onClick={() => setTuning(false)}>
          <Icon name="close" />
        </button>
      </header>
      <div class="scale">
        <span>-50</span>
        <span>0</span>
        <span>+50</span>
      </div>
      <div class={`note ${tune()}`}>
        <span class="side">{note() < 0 ? "" : name(note() - 1)}</span>
        <span class="chevron">›</span>
        <b>
          {note() < 0 ? "—" : name(note())}
          <sub>{note() < 0 ? "" : Math.floor(note() / 12) - 1}</sub>
        </b>
        <span class="chevron">‹</span>
        <span class="side">{note() < 0 ? "" : name(note() + 1)}</span>
      </div>
      <div class={`meter ${tune()}`}>
        <i style={{ left: `${50 + Math.max(-50, Math.min(50, cents()))}%` }} />
      </div>
      <p class="dim center">
        {note() < 0
          ? "Play a string"
          : `${state()?.frequency.toFixed(1)} Hz · ${cents() > 0 ? "+" : ""}${cents().toFixed(0)} cents`}
      </p>
      <div class="strings">
        <For each={strings[instrument()]}>
          {(midi) => <span classList={{ lit: midi === note() }}>{name(midi)}</span>}
        </For>
      </div>
      <div class="controls">
        <Chips
          choices={Object.keys(strings)}
          chosen={instrument() === "Guitar" ? 0 : 1}
          choose={(i) => setInstrument(i ? "Bass" : "Guitar")}
        />
        <Dial
          look="slider"
          range={{ title: "Reference A4", unit: "Hz", min: 435, max: 445, defaultValue: 440, log: false, choices: [] }}
          value={reference()}
          set={(to) => {
            setReference(Math.round(to * 2) / 2);
            sendReference(to);
          }}
        />
        <button
          type="button"
          class="wide mute"
          aria-pressed={mute()}
          onClick={() => {
            setMute(!mute());
            set(true);
          }}
        >
          {mute() ? "Muted" : "Mute"}
        </button>
      </div>
    </div>
  );
}
