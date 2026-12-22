import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import type { Block } from "./gen/rig_pb";
import { plays } from "./grid";
import { bands, parameters } from "./names";
import { type } from "./pack";
import { bare, own } from "./packs";
import { Icon } from "./parts";
import { act, library, rig, rigState, valueAt } from "./state";
import { describe, type Hold, knock, limit, portion } from "./turn";
import "./machines.css";

type Holds = (name: string) => Hold;
type Touch = PointerEvent & { currentTarget: HTMLElement };

/** Which of the files of its tone a block plays: a step to the next, or all of them in a list. */
export function Tone(properties: { block: Block; list: () => void; swap: () => void }) {
  const now = () => plays(properties.block);
  const files = () => now()?.pack.files ?? [];
  const place = () => files().findIndex((file) => file.name === properties.block.file);
  const step = (by: number) => {
    const next = files()[(place() + by + files().length) % files().length];
    act(() => rig.choose({ id: properties.block.id, file: next.name }));
  };
  const title = () => {
    const file = now()?.file;
    return file ? own(file) : bare(properties.block.file) || "No tone yet";
  };
  const about = () => {
    const file = now()?.file;
    if (!file) return properties.block.file ? "Not on the pedal any more: choose another" : "Choose a tone";
    return [files().length > 1 && `${place() + 1} of ${files().length}`, type(file), file.source?.creator]
      .filter(Boolean)
      .join(" · ");
  };
  return (
    <div class="tone" classList={{ lost: !now() && !!library() }}>
      <Show when={files().length > 1}>
        <button type="button" class="tool" aria-label="Previous model" onClick={() => step(-1)}>
          <Icon name="back" />
        </button>
      </Show>
      <button type="button" class="open" onClick={() => (files().length > 1 ? properties.list() : properties.swap())}>
        <b>{title()}</b>
        <small>{about()}</small>
      </button>
      <Show when={files().length > 1}>
        <button type="button" class="tool" aria-label="Next model" onClick={() => step(1)}>
          <Icon name="next" />
        </button>
      </Show>
    </div>
  );
}

/** The sliders of a graphic equalizer: draw the curve with a finger. */
export function Faders(properties: { holds: Hold[] }) {
  let area!: HTMLDivElement;
  const draw = (event: PointerEvent) => {
    const box = area.getBoundingClientRect();
    const index = limit(Math.floor(((event.clientX - box.left) / box.width) * properties.holds.length), 0, 99);
    const hold = properties.holds[Math.min(index, properties.holds.length - 1)];
    const to = Math.round(valueAt(hold.range, 1 - (event.clientY - box.top - 16) / (box.height - 32)) * 2) / 2;
    if (to === hold.value()) return;
    if (to === 0) knock(10);
    hold.set(to);
  };
  return (
    <div class="faders">
      <div
        class="field"
        ref={area}
        onPointerDown={(event) => {
          event.currentTarget.setPointerCapture(event.pointerId);
          draw(event);
        }}
        onPointerMove={(event) => event.currentTarget.hasPointerCapture(event.pointerId) && draw(event)}
      >
        <For each={properties.holds}>
          {(hold) => (
            <i>
              <i
                style={{
                  top: `${50 - Math.max(0, portion(hold) - 0.5) * 100}%`,
                  bottom: `${Math.min(50, portion(hold) * 100)}%`,
                }}
              />
              <i class="cap" style={{ bottom: `${portion(hold) * 100}%` }} />
            </i>
          )}
        </For>
      </div>
      <For each={properties.holds}>
        {(hold) => (
          <span>
            <b>{describe(hold.range, hold.value())[0]}</b>
            <small>{hold.range.title}</small>
          </span>
        )}
      </For>
    </div>
  );
}

/** How much a band changes a frequency, in decibels. The ratio is that of the frequency to the band's. */
function response(shape: string, ratio: number, gain: number, width: number) {
  const square = 1 - ratio * ratio;
  const power = (real: number, imaginary: number) => real * real + imaginary * imaginary;
  const decibels = (above: number, below: number) => 10 * Math.log10(above / below + 1e-6);
  const root = 10 ** (gain / 40);
  if (shape === "cut") return decibels(1, power(square, ratio * Math.SQRT2));
  if (shape === "bell") return decibels(power(square, (ratio * root) / width), power(square, ratio / (root * width)));
  const slope = Math.sqrt(2 * root) * ratio;
  const top = root * root * power(root - ratio * ratio, slope);
  return decibels(top, power(1 - root * ratio * ratio, slope));
}

const [width, height] = [360, 210]; // of the curve and of the cabinet, in their own points

/** The curve of the parametric equalizer, with a point to drag for each band. */
export function Curve(properties: { hold: Holds; band: number; choose: (band: number) => void }) {
  const across = (frequency: number) => (Math.log(frequency / 20) / Math.log(1000)) * width;
  const down = (gain: number) => height / 2 - (limit(gain, -20, 20) * height) / 36;
  const points = bands.map((band) => ({
    ...band,
    frequency: properties.hold(band.frequency),
    gain: band.gain ? properties.hold(band.gain) : undefined,
    width: band.width ? properties.hold(band.width) : undefined,
  }));
  const spots = () =>
    points.map((point) => ({
      x: limit(across(point.frequency.value()), 12, width - 12),
      y: down(point.gain?.value() ?? 0),
    }));
  const line = createMemo(() => {
    const now = points.map((point) => ({
      shape: point.shape,
      above: point.above,
      frequency: point.frequency.value(),
      gain: point.gain?.value() ?? 0,
      width: point.width?.value() ?? 1,
    }));
    const path: string[] = [];
    for (let x = 0; x <= width; x += 3) {
      const frequency = 20 * 1000 ** (x / width);
      const gain = now.reduce((sum, band) => {
        const ratio = band.above ? frequency / band.frequency : band.frequency / frequency;
        return sum + response(band.shape, ratio, band.gain, band.width);
      }, 0);
      path.push(`${x} ${down(gain).toFixed(1)}`);
    }
    return `M${path.join("L")}`;
  });
  let last = { x: 0, y: 0 };
  const take = (event: Touch) => {
    const area = event.currentTarget.getBoundingClientRect();
    const zoom = area.width / width;
    const [x, y] = [(event.clientX - area.left) / zoom, (event.clientY - area.top) / zoom];
    const far = spots().map((spot) => Math.hypot(spot.x - x, (spot.y - y) * 0.6));
    const nearest = far.indexOf(Math.min(...far));
    if (far[nearest] > 60) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    last = { x: event.clientX, y: event.clientY };
    properties.choose(nearest);
  };
  const drag = (event: Touch) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const { frequency, gain } = points[properties.band];
    const zoom = event.currentTarget.getBoundingClientRect().width / width;
    const [right, up] = [(event.clientX - last.x) / zoom, (last.y - event.clientY) / zoom];
    last = { x: event.clientX, y: event.clientY };
    if (right)
      frequency.set(limit(frequency.value() * 1000 ** (right / width), frequency.range.min, frequency.range.max));
    if (up) gain?.set(limit(gain.value() + (up * 36) / height, gain.range.min, gain.range.max));
  };
  return (
    <div class="field curve" aria-hidden="true" onPointerDown={take} onPointerMove={drag}>
      <svg viewBox={`0 0 ${width} ${height}`} aria-hidden="true">
        <For each={[100, 1000, 10000]}>
          {(frequency) => (
            <>
              <path class="grid-line" d={`M${across(frequency)} 0V${height}`} />
              <text x={across(frequency) + 4} y={height - 6}>
                {frequency < 1000 ? frequency : `${frequency / 1000}k`}
              </text>
            </>
          )}
        </For>
        <path class="grid-line" d={`M0 ${height / 2}H${width}`} />
        <path class="area" d={`${line()}V${height / 2}H0Z`} />
        <path class="line" d={line()} />
        <For each={points}>
          {(_, index) => (
            <circle
              r="10"
              classList={{ taken: properties.band === index() }}
              style={{ transform: `translate(${spots()[index()].x}px, ${spots()[index()].y}px)` }}
            />
          )}
        </For>
      </svg>
    </div>
  );
}

const cones = [62, 82, 82, 82, 96, 70]; // half as wide as each speaker is

/**
 * The microphone before a speaker, seen from the side: it follows the finger, along the cone and away from it.
 */
export function Microphone(properties: { hold: Holds }) {
  const [across, down, middle, front] = [324, 236, 108, 74];
  const distance = properties.hold(parameters.distance);
  const position = properties.hold(parameters.position);
  const angle = properties.hold(parameters.angle);
  const model = () => Math.round(properties.hold(parameters.microphone).value());
  const radius = () => cones[Math.round(properties.hold(parameters.speakers).value())] ?? 82;
  const [near, far] = [front + 12, across - 84];
  const at = () => ({ x: near + (far - near) * portion(distance), y: middle + radius() * portion(position) });
  const go = (event: Touch) => {
    const box = event.currentTarget.getBoundingClientRect();
    const zoom = box.width / across;
    distance.set(valueAt(distance.range, ((event.clientX - box.left) / zoom - near) / (far - near)));
    position.set(valueAt(position.range, ((event.clientY - box.top) / zoom - middle) / radius()));
  };
  const place = (centimeters: number) => near + (far - near) * portion({ ...distance, value: () => centimeters });
  return (
    <div
      class="field cabinet"
      aria-hidden="true"
      onPointerDown={(event) => {
        event.currentTarget.setPointerCapture(event.pointerId);
        go(event);
      }}
      onPointerMove={(event) => event.currentTarget.hasPointerCapture(event.pointerId) && go(event)}
    >
      <svg viewBox={`0 0 ${across} ${down}`} role="presentation">
        <path class="rule" d={`M${front} ${middle}H${across - 12}M${front} ${middle + radius()}H${across - 12}`} />
        <text x={across - 12} y={middle - 6} text-anchor="end">
          Center: bright
        </text>
        <text x={across - 12} y={middle + radius() - 6} text-anchor="end">
          Edge: dark
        </text>
        <path class="box" d={`M0 8H${front - 8}V${down - 28}H0`} />
        <path
          class="cone"
          d={`M${front - 6} ${middle - radius()}L22 ${middle - 22}V${middle + 22}L${front - 6} ${middle + radius()}Z`}
        />
        <path class="cap" d={`M34 ${middle - 22}Q62 ${middle} 34 ${middle + 22}Z`} />
        <path class="rim" d={`M${front - 6} ${middle - radius()}v-8M${front - 6} ${middle + radius()}v8`} />
        <For each={[1, 10, 100]}>
          {(centimeters) => (
            <text x={place(centimeters)} y={down - 8} text-anchor={centimeters === 1 ? "start" : "middle"}>
              {centimeters === 100 ? "1 m" : `${centimeters} cm`}
            </text>
          )}
        </For>
        <g style={{ transform: `translate(${at().x}px, ${at().y}px) rotate(${angle.value()}deg)` }}>
          <Show when={model() === 0}>
            <path class="body" d="M16 -8L64 -6V6L16 8Z" />
            <rect class="head" y="-9" width="17" height="18" rx="4" />
          </Show>
          <Show when={model() === 1}>
            <rect class="body" x="2" y="14" width="18" height="34" rx="4" />
            <rect class="head" y="-16" width="22" height="31" rx="8" />
          </Show>
          <Show when={model() === 2}>
            <rect class="body" x="4" y="16" width="12" height="26" rx="3" />
            <rect class="head" y="-22" width="20" height="38" rx="3" />
          </Show>
        </g>
      </svg>
    </div>
  );
}

const [stop, record, play, overdub, clear] = [0, 1, 2, 3, 4];
type Tape = { since: number; length: number };
// The pedal does not tell what is on the tape: the app remembers the loops it has seen.
const tapes = new Map<number, Tape>();

/** The button of the looper: record, play, overdub. */
export function Loop(properties: { hold: Hold; block: number; slow: boolean }) {
  const now = () => Math.round(properties.hold.value());
  const [tape, setTape] = createSignal(tapes.get(properties.block));
  const keep = (next?: Tape) => {
    next ? tapes.set(properties.block, next) : tapes.delete(properties.block);
    setTape(next);
  };
  createEffect(
    on(now, (next, before) => {
      if (next === record) keep({ since: performance.now(), length: 0 });
      else if (next === clear) keep();
      else if (before === record) keep({ since: 0, length: (performance.now() - (tape()?.since ?? 0)) / 1000 });
      else if (next !== stop && !tape()) keep({ since: 0, length: 0 });
    }),
  );
  const resting = () => now() === stop || now() === clear;
  const next = () => (resting() ? (tape() ? play : record) : now() === play ? overdub : play);
  const state = () => ["", "Recording", "Playing", "Overdubbing"][now()] || (tape() ? "Stopped" : "Empty");
  const verb = () => ["Stop", "Record", "Play", "Overdub"][next()];
  const turnTime = () =>
    now() === record ? 60 : (tape()?.length || 60 / (rigState()?.tempo || 120)) * (properties.slow ? 2 : 1);
  const press = (to: number) => {
    knock(15);
    properties.hold.set(to);
  };
  return (
    <div class="looper">
      <button type="button" class="side" disabled={!tape()} onClick={() => press(resting() ? play : stop)}>
        {resting() ? "Play" : "Stop"}
      </button>
      <button
        type="button"
        class={`loop state-${now()}`}
        aria-label={`${verb()}. ${state()}`}
        onPointerDown={() => press(next())}
        onKeyDown={(event) => (event.key === "Enter" || event.key === " ") && press(next())}
      >
        <Show when={!resting()}>
          <i class="hand" style={{ "animation-duration": `${turnTime()}s` }} />
        </Show>
        <b>{verb()}</b>
        <small>{state()}</small>
      </button>
      <button type="button" class="side" disabled={!tape()} onClick={() => press(clear)}>
        Clear
      </button>
    </div>
  );
}
