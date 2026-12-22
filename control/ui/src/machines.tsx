import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import type { Block } from "./gen/rig_pb";
import { bands, parameters } from "./names";
import { Icon, Picture } from "./parts";
import { act, library, rig, rigState, valueAt } from "./state";
import { bare, find } from "./store";
import { describe, type Hold, knock, limit, move, portion } from "./turn";
import "./machines.css";

type Holds = (name: string) => Hold;
type Touch = PointerEvent & { currentTarget: HTMLElement };

/** The tone that a block plays, and the ones beside it on the pedal. */
export function Tone(properties: { block: Block; folder: string }) {
  const files = () => library()?.files.filter((file) => file.folder === properties.folder) ?? [];
  const place = () => files().findIndex((file) => file.name === properties.block.file);
  const source = () => files()[place()]?.source;
  const lost = () => !!library() && !!properties.block.file && place() < 0;
  const step = (by: number) => {
    const all = files();
    const next = all[place() < 0 ? 0 : (place() + by + all.length) % all.length];
    if (next) act(() => rig.choose({ id: properties.block.id, file: next.name }));
  };
  const words = () => {
    if (lost()) return ["Not on the pedal", bare(properties.block.file)];
    if (!properties.block.file)
      return properties.folder === "models"
        ? ["Choose a tone", "A captured amp or pedal"]
        : ["Choose a file", "An impulse response"];
    const from = source();
    return [from?.title || bare(properties.block.file), [from?.name, from?.creator].filter(Boolean).join(" · ")];
  };
  return (
    <div class="tone" classList={{ lost: lost() }}>
      <button type="button" class="open" onClick={() => find(properties.block.id, properties.folder)}>
        <Picture class="photo" of={source()?.image} icon={properties.block.file ? "wave" : "plus"} />
        <span>
          <b>{words()[0]}</b>
          <small>{words()[1]}</small>
        </span>
      </button>
      <Show when={files().length > (place() < 0 ? 0 : 1)}>
        <button type="button" class="tool" aria-label="Previous tone" onClick={() => step(-1)}>
          <Icon name="back" />
        </button>
        <button type="button" class="tool" aria-label="Next tone" onClick={() => step(1)}>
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

/** The speakers of each cabinet: in a row, rows, and half their width. */
const cabinets = [
  [1, 1, 78],
  [1, 1, 106],
  [2, 1, 75],
  [2, 2, 58],
  [1, 1, 119],
  [4, 2, 37.5],
];

/** The microphone before the speakers: drag it along the cone, and away from it. */
export function Microphone(properties: { hold: Holds }) {
  const [across, down] = [324, 252]; // the size of the picture
  const speakers = properties.hold(parameters.speakers);
  const kind = properties.hold(parameters.microphone);
  const position = properties.hold(parameters.position);
  const distance = properties.hold(parameters.distance);
  const angle = properties.hold(parameters.angle);
  const cabinet = () => Math.round(speakers.value() - speakers.range.min);
  const cone = () => {
    const [inRow, rows, radius] = cabinets[cabinet()] ?? cabinets[1];
    const wide = inRow === 1 ? 0 : inRow === 4 ? 79 : rows === 1 ? 160 : 144;
    return { x: across / 2 - ((inRow - 1) / 2) * wide, y: down / 2 - ((rows - 1) / 2) * 120, radius };
  };
  const away = () => portion(distance);
  const percent = (part: number, of: number) => `${(100 * part) / of}%`;
  let last = { x: 0, y: 0 };
  return (
    <div
      class="field cabinet"
      aria-hidden="true"
      onPointerDown={(event) => {
        event.currentTarget.setPointerCapture(event.pointerId);
        last = { x: event.clientX, y: event.clientY };
      }}
      onPointerMove={(event) => {
        if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
        const zoom = event.currentTarget.clientWidth / across;
        const [right, low] = [(event.clientX - last.x) / zoom, (event.clientY - last.y) / zoom];
        last = { x: event.clientX, y: event.clientY };
        if (right) move(position, right / cone().radius);
        if (low) move(distance, low / 170);
      }}
    >
      <img src={`gear/speaker-cabinet-${cabinet()}.webp`} alt="" draggable={false} />
      <img
        class="microphone"
        src={`parts/microphone-${Math.round(kind.value() - kind.range.min)}.webp`}
        alt=""
        draggable={false}
        style={{
          left: percent(cone().x + cone().radius * portion(position) + away() * 10 - 42, across),
          top: percent(cone().y + away() * 26 - 30, down),
          transform: `scale(${0.86 + away() * 0.5}) rotate(${angle.value() * -0.4}deg)`,
        }}
      />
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
