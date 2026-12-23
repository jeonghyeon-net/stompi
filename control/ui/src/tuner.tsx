import { createMemo, For, Show } from "solid-js";
import { Stepper } from "./controls";
import { Icon } from "./icons";
import { farewell, layer, setTuning, stayAwake } from "./layers";
import { away } from "./parts";
import { ahead, hush, tuner, tunerState } from "./state";
import "./tuner.css";

const notes = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"];
const flats: Record<string, string> = { "C♯": "D♭", "D♯": "E♭", "F♯": "G♭", "G♯": "A♭", "A♯": "B♭" };
const close = 2; // cents that count as in tune
const reference = {
  title: "The pitch of A",
  unit: "Hz for A",
  min: 415,
  max: 466,
  defaultValue: 440,
  log: false,
  choices: [],
};

export function Tuner() {
  tunerState.hold(); // the tuner runs while this stream is open, and stops when it closes
  const settings = ahead(
    () => {
      const known = tunerState()?.settings;
      return { reference: known?.reference || 440, mute: known?.mute ?? true };
    },
    (next) => tuner.set(next),
  );
  let whole!: HTMLElement;
  layer(
    () => setTuning(false),
    () => whole,
  );
  farewell(() => whole);
  stayAwake();
  hush(); // it would lie on what the tuner says
  const heard = () => (tunerState()?.note ?? -1) >= 0;
  const cents = () => (heard() ? Math.max(-50, Math.min(50, tunerState()?.cents ?? 0)) : 0);
  // a little further out than in, so that it does not flicker at the edge
  const tune = createMemo<"away" | "quiet" | "ok" | "low" | "high">((before) => {
    if (!tunerState()) return "away";
    if (!heard()) return "quiet";
    if (Math.abs(cents()) <= (before === "ok" ? 2 * close : close)) return "ok";
    return cents() < 0 ? "low" : "high";
  });
  const name = () => notes[(tunerState()?.note ?? 0) % 12];

  return (
    <section ref={whole} class={`page over tuner ${tune()}`} role="dialog" aria-label="Tuner" tabindex="-1">
      <header>
        <h1>Tuner</h1>
        <Show when={tunerState() && settings.now().reference !== reference.defaultValue}>
          <button type="button" class="pill" onClick={() => settings.set({ reference: reference.defaultValue })}>
            Back to 440 Hz
          </button>
        </Show>
        <button type="button" class="tool" aria-label="Close" onClick={() => setTuning(false)}>
          <Icon name="close" />
        </button>
      </header>
      <Meter cents={cents()} />
      <div class="says" role="status">
        <b>
          {
            {
              away: away().title,
              quiet: "Play a string",
              ok: "In tune",
              low: "Tune up",
              high: "Tune down",
            }[tune()]
          }
        </b>
        <p>
          {heard()
            ? `${flats[name()] ? `${name()} = ${flats[name()]} · ` : ""}${cents() > 0 ? "+" : cents() < 0 ? "−" : ""}${Math.abs(cents()).toFixed(1)} cents · ${tunerState()?.frequency.toFixed(1)} Hz`
            : tunerState()
              ? "One at a time, and let it ring"
              : away().text}
        </p>
      </div>
      <div class="note">
        <Arrow />
        <b>
          {heard() ? name()[0] : "–"}
          <sup>{heard() ? name().slice(1) : ""}</sup>
          <sub>{heard() ? Math.floor((tunerState()?.note ?? 0) / 12) - 1 : ""}</sub>
        </b>
        <Arrow />
      </div>
      <div class="settings" inert={!tunerState()}>
        <Stepper
          hold={{
            range: reference,
            step: 0.5,
            value: () => settings.now().reference,
            set: (to) => settings.set({ reference: to }),
          }}
        />
        <button
          type="button"
          class="pill silence"
          aria-pressed={settings.now().mute}
          onClick={() => settings.set({ mute: !settings.now().mute })}
        >
          <Icon name={settings.now().mute ? "mute" : "sound"} />
          {settings.now().mute ? "Muted" : "Sound on"}
        </button>
      </div>
    </section>
  );
}

const Arrow = () => (
  <svg class="arrow" viewBox="0 0 24 40" aria-hidden="true">
    <path d="M3 3l18 17L3 37z" />
  </svg>
);

const reach = 0.84; // degrees a cent

function Meter(properties: { cents: number }) {
  const marks = Array.from({ length: 21 }, (_, index) => index * 5 - 50);
  const at = (cents: number, radius: number) => {
    const angle = (cents * reach * Math.PI) / 180;
    return `${(180 + radius * Math.sin(angle)).toFixed(1)} ${(236 - radius * Math.cos(angle)).toFixed(1)}`;
  };
  return (
    <svg class="meter" viewBox="0 0 360 200" aria-hidden="true">
      <defs>
        <linearGradient id="bezel" x2="0" y2="1">
          <stop offset="0" stop-color="#3a3e43" />
          <stop offset="0.1" stop-color="#1c1e21" />
          <stop offset="1" stop-color="#0e0f11" />
        </linearGradient>
        <radialGradient id="paper" cx="0.5" cy="1" r="1.05">
          <stop offset="0" stop-color="#fff3cf" />
          <stop offset="1" stop-color="#d9bf86" />
        </radialGradient>
        <linearGradient id="glass" x2="0.3" y2="1">
          <stop offset="0" stop-color="#fff" stop-opacity="0.28" />
          <stop offset="0.45" stop-color="#fff" stop-opacity="0" />
        </linearGradient>
        <clipPath id="window">
          <rect x="14" y="14" width="332" height="172" rx="10" />
        </clipPath>
      </defs>
      <rect width="360" height="200" rx="20" fill="url(#bezel)" />
      <g clip-path="url(#window)">
        <g class="dial">
          <rect x="14" y="14" width="332" height="172" fill="url(#paper)" />
          <path
            class="good"
            d={`M${at(-close, 172)}A172 172 0 0 1 ${at(close, 172)}L${at(close, 156)}L${at(-close, 156)}z`}
          />
          <path class="scale" d={`M${at(-50, 156)}A156 156 0 0 1 ${at(50, 156)}`} />
          <For each={marks}>
            {(cents) => (
              <path
                class="scale"
                d={`M${at(cents, 156)}L${at(cents, cents % 10 ? 164 : 172)}`}
                stroke-width={cents % 10 ? 1.5 : 3}
              />
            )}
          </For>
          <For each={[-50, -20, 0, 20, 50]}>
            {(cents) => {
              const [x, y] = at(cents, 184).split(" ");
              return (
                <text x={x} y={y}>
                  {Math.abs(cents)}
                </text>
              );
            }}
          </For>
          <text x="70" y="150" class="sign">
            ♭
          </text>
          <text x="290" y="150" class="sign">
            ♯
          </text>
        </g>
        <g class="needle" style={{ transform: `rotate(${properties.cents * reach}deg)` }}>
          <path d="M183 236V68" class="shadow" />
          <path d="M180 236V64" />
        </g>
        <path d="M14 200v-26h332v26z" fill="#141618" />
        <circle cx="180" cy="190" r="26" fill="#1d2023" />
        <circle class="lamp" cx="180" cy="180" r="7" />
        <rect x="14" y="14" width="332" height="172" fill="url(#glass)" />
      </g>
    </svg>
  );
}
