import { createEffect, createMemo, createSignal, For } from "solid-js";
import { away, farewell, Icon, layer, setTuning, stayAwake } from "./parts";
import { act, throttle, tuner, tunerState } from "./state";
import "./tuner.css";

const notes = ["C", "C♯", "D", "D♯", "E", "F", "F♯", "G", "G♯", "A", "A♯", "B"];
const close = 2; // cents that count as in tune

export function Tuner() {
  const [reference, setReference] = createSignal(440);
  const [mute, setMute] = createSignal(true);
  const set = () => act(() => tuner.set({ reference: reference(), mute: mute() }));
  const sendReference = throttle(set);
  tunerState.hold(); // the tuner runs while this stream is open, and stops when it closes
  createEffect<boolean>((known) => {
    const settings = tunerState()?.settings;
    if (!settings) return known && !!tunerState();
    if (!known) setReference(settings.reference || 440); // later ones may be older than a turn
    setMute(settings.mute);
    return true;
  }, false);
  let whole!: HTMLElement;
  layer(() => setTuning(false));
  farewell(() => whole);
  stayAwake();
  const turn = (to: number) => {
    setReference(Math.min(445, Math.max(435, to)));
    sendReference(0);
  };
  const heard = () => (tunerState()?.note ?? -1) >= 0;
  const cents = () => (heard() ? Math.max(-50, Math.min(50, tunerState()?.cents ?? 0)) : 0);
  // a little further out than in, so that it does not flicker at the edge
  const tune = createMemo<"away" | "quiet" | "ok" | "low" | "high">((before) => {
    if (!tunerState()) return "away";
    if (!heard()) return "quiet";
    if (Math.abs(cents()) <= (before === "ok" ? close + 1 : close)) return "ok";
    return cents() < 0 ? "low" : "high";
  });
  const name = () => notes[(tunerState()?.note ?? 0) % 12];

  return (
    <section ref={whole} class={`page over tuner ${tune()}`} role="dialog" aria-label="Tuner">
      <header>
        <h1>Tuner</h1>
        <button type="button" class="tool" aria-label="Close" onClick={() => setTuning(false)}>
          <Icon name="close" />
        </button>
      </header>
      <Meter cents={cents()} />
      <div class="note">
        <Arrow />
        <b>
          {heard() ? name()[0] : "–"}
          <sup>{heard() ? name().slice(1) : ""}</sup>
          <sub>{heard() ? Math.floor((tunerState()?.note ?? 0) / 12) - 1 : ""}</sub>
        </b>
        <Arrow />
      </div>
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
            ? `${cents() > 0 ? "+" : cents() < 0 ? "−" : ""}${Math.abs(cents()).toFixed(1)} cents · ${tunerState()?.frequency.toFixed(1)} Hz`
            : tunerState()
              ? "One at a time, and let it ring"
              : away().text}
        </p>
      </div>
      <div class="settings">
        <div class="stepper">
          <button
            type="button"
            aria-label="Lower"
            disabled={reference() <= 435}
            onClick={() => turn(reference() - 0.5)}
          >
            <Icon name="minus" />
          </button>
          <button type="button" aria-label="Back to 440 Hz" onClick={() => turn(440)}>
            <b>{reference().toFixed(1)}</b>
            <small>Hz for A</small>
          </button>
          <button
            type="button"
            aria-label="Higher"
            disabled={reference() >= 445}
            onClick={() => turn(reference() + 0.5)}
          >
            <Icon name="plus" />
          </button>
        </div>
        <button
          type="button"
          class="silence"
          aria-pressed={mute()}
          onClick={() => {
            setMute(!mute());
            set();
          }}
        >
          <Icon name={mute() ? "mute" : "sound"} />
          {mute() ? "Muted" : "Sound on"}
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
        <rect x="14" y="14" width="332" height="172" fill="url(#glass)" />
      </g>
    </svg>
  );
}
