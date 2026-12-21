import { createSignal, onCleanup } from "solid-js";
import type { TunerState } from "./gen/tuner_pb";
import { Dial, Icon, setTuning } from "./parts";
import { act, throttle, tuner } from "./state";

const notes = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"];

export function Tuner() {
  const [state, setState] = createSignal<TunerState>();
  const [reference, setReference] = createSignal(440);
  const [mute, setMute] = createSignal(true);
  // The tuner runs while this stream is open, and stops when it closes.
  const stop = new AbortController();
  const set = () => act(() => tuner.set({ reference: reference(), mute: mute() }));
  const sendReference = throttle(set);
  (async () => {
    for await (const next of tuner.watch({}, { signal: stop.signal })) {
      if (next.settings && !state()) setReference(next.settings.reference || 440);
      if (next.settings) setMute(next.settings.mute);
      setState(next);
    }
  })().catch(() => {});
  onCleanup(() => stop.abort());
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
      <div class="controls">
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
            set();
          }}
        >
          {mute() ? "Muted" : "Mute"}
        </button>
      </div>
    </div>
  );
}
