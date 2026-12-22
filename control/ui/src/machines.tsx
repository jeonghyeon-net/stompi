import { createEffect, createMemo, createSignal, For, on, onCleanup, Show } from "solid-js";
import { at, box, type Face } from "./gear";
import type { Block } from "./gen/rig_pb";
import { isAbsent, Rendered, reels, Sprite } from "./hardware";
import { bands, parameters } from "./names";
import { Icon } from "./parts";
import { act, library, rig, rigState } from "./state";
import { bare, find } from "./store";
import { dial, grip, type Hold, knock, limit, move, portion, release, said, setTyping, spoken } from "./turn";
import "./machines.css";

type Holds = (name: string) => Hold;
type Touch = PointerEvent & { currentTarget: Element };

/** The screen of a unit that plays a file. */
export function Screen(properties: { block: Block; folder: string; box: number[] }) {
  const files = () => library()?.files.filter((file) => file.folder === properties.folder) ?? [];
  const place = () => files().findIndex((file) => file.name === properties.block.file);
  const source = () => files()[place()]?.source;
  const lost = () => !!library() && !!properties.block.file && place() < 0;
  const [broken, setBroken] = createSignal("");
  const step = (by: number) => {
    const all = files();
    const next = all[place() < 0 ? 0 : (place() + by + all.length) % all.length];
    if (next) act(() => rig.choose({ id: properties.block.id, file: next.name }));
  };
  const words = () => {
    if (lost()) return ["Not on the pedal", bare(properties.block.file), "Find another tone"];
    if (!properties.block.file)
      return properties.folder === "models"
        ? ["Choose a tone", "Find a captured amp or pedal"]
        : ["Choose a file", "Find an impulse response"];
    const from = source();
    return [from?.title || bare(properties.block.file), from?.name, from?.creator && `by ${from.creator}`];
  };
  return (
    <div class="screen" classList={{ lost: lost() }} style={box(properties.box)}>
      <button type="button" class="tone-name" onClick={() => find(properties.block.id, properties.folder)}>
        <span class="tone-photo">
          <Show
            when={source()?.image !== broken() && source()?.image}
            fallback={<Icon name={lost() ? "search" : !properties.block.file ? "plus" : "wave"} />}
          >
            {(image) => <img src={image()} alt="" draggable={false} onError={() => setBroken(image())} />}
          </Show>
        </span>
        <b>{words()[0]}</b>
        <For each={words().slice(1).filter(Boolean)}>{(line) => <small>{line}</small>}</For>
      </button>
      <Show when={files().length > (place() < 0 ? 0 : 1)}>
        <div class="step">
          <button type="button" aria-label="Previous tone" onClick={() => step(-1)}>
            <Icon name="back" />
          </button>
          <button type="button" aria-label="Next tone" onClick={() => step(1)}>
            <Icon name="next" />
          </button>
        </div>
      </Show>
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

/** The curve of the parametric equalizer, and its points to drag. */
export function Curve(properties: { box: number[]; hold: Holds }) {
  const [, , width, height] = properties.box;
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
      x: limit(across(point.frequency.value()), 7, width - 7),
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
  const [taken, setTaken] = createSignal(-1);
  let last = { x: 0, y: 0 };
  let tapped = 0;
  const take = (event: Touch) => {
    const area = event.currentTarget.getBoundingClientRect();
    const zoom = area.width / width;
    const x = (event.clientX - area.left) / zoom;
    const y = (event.clientY - area.top) / zoom;
    const far = spots().map((spot) => Math.hypot(spot.x - x, (spot.y - y) * 0.6));
    const nearest = far.indexOf(Math.min(...far));
    if (far[nearest] > 40) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    last = { x: event.clientX, y: event.clientY };
    if (nearest === taken() && event.timeStamp - tapped < 350) points[nearest].gain?.set(0);
    tapped = event.timeStamp;
    setTaken(nearest);
  };
  const drag = (event: Touch) => {
    const point = points[taken()];
    if (!point || !event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const zoom = event.currentTarget.getBoundingClientRect().width / width;
    const right = (event.clientX - last.x) / zoom;
    const up = (last.y - event.clientY) / zoom;
    if (!right && !up) return;
    last = { x: event.clientX, y: event.clientY };
    const { frequency, gain } = point;
    grip({ ...frequency, also: gain });
    frequency.set(limit(frequency.value() * 1000 ** (right / width), frequency.range.min, frequency.range.max));
    gain?.set(limit(gain.value() + (up * 36) / height, gain.range.min, gain.range.max));
  };
  return (
    <div
      class="curve"
      style={box(properties.box)}
      aria-hidden="true"
      onPointerDown={take}
      onPointerMove={drag}
      onPointerUp={release}
      onPointerCancel={release}
    >
      <svg viewBox={`0 0 ${width} ${height}`} aria-hidden="true">
        <For each={[100, 1000, 10000]}>
          {(frequency) => <path class="grid-line" d={`M${across(frequency)} 0V${height}`} />}
        </For>
        <path class="grid-line" d={`M0 ${height / 2}H${width}`} />
        <path class="area" d={`${line()}V${height / 2}H0Z`} />
        <path class="line" d={line()} />
        <For each={points}>
          {(point, index) => (
            <circle
              r={point.gain ? 7 : 5}
              classList={{ taken: taken() === index(), cut: !point.gain }}
              style={{ transform: `translate(${spots()[index()].x}px, ${spots()[index()].y}px)` }}
            />
          )}
        </For>
      </svg>
    </div>
  );
}

/** A pedal to rock with a finger. */
export const Treadle = (properties: { place: { x: number; y: number; width: number; height: number }; hold: Hold }) => (
  <span
    class="treadle anchor"
    style={{
      left: `${properties.place.x}px`,
      top: `${properties.place.y}px`,
      width: `${properties.place.width}px`,
      height: `${properties.place.height}px`,
    }}
    {...dial({ hold: properties.hold, travel: properties.place.height * 0.8, direct: true })}
    {...spoken(properties.hold)}
  >
    <Show
      when={isAbsent("parts/treadle")}
      fallback={
        <span class="middle">
          <Sprite of="treadle" frame={Math.round(portion(properties.hold) * 8)} />
        </span>
      }
    >
      <span
        class="plate"
        style={{ transform: `perspective(500px) rotateX(${(portion(properties.hold) - 0.5) * 22}deg)` }}
      >
        <i class="shade" style={{ opacity: portion(properties.hold) }} />
      </span>
    </Show>
  </span>
);

const calm = matchMedia("(prefers-reduced-motion: reduce)");

/** What turns behind a window: reels of tape, the horn of a rotary speaker, or a tube. */
export function Window(properties: { face: Face; box: number[]; on: boolean }) {
  const [x, y, width, height] = properties.box;
  const [frame, setFrame] = createSignal(0);
  const horn = properties.face.shape === "rotor";
  createEffect(() => {
    if (!horn || !properties.on || calm.matches) return;
    const turning = setInterval(() => setFrame((frame() + 1) % 12), 60);
    onCleanup(() => clearInterval(turning));
  });
  const middle = at(x + width / 2, y + height / 2);
  return (
    <Show
      when={horn}
      fallback={
        <Show
          when={reels[properties.face.kind]}
          fallback={
            <span class="anchor" style={middle}>
              <Sprite of={`${properties.face.kind}-window`} />
            </span>
          }
        >
          {(reel) => (
            <>
              <For each={reel().at}>
                {([left, top]) => (
                  <span class="anchor" style={at(left, top)}>
                    <Sprite of={reel().sprite} class={properties.on ? "turning" : ""} />
                  </span>
                )}
              </For>
              <span class="anchor" style={middle}>
                <Sprite of="window-glass" />
              </span>
            </>
          )}
        </Show>
      }
    >
      <span class="anchor" style={middle}>
        <Sprite of="horn" frame={frame()} />
      </span>
    </Show>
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

/** The microphone before the speakers: drag it along the cone and away from it, and its tail to turn it. */
export function Microphone(properties: { box: number[]; hold: Holds }) {
  const [, , width, height] = properties.box;
  const speakers = properties.hold(parameters.speakers);
  const kind = properties.hold(parameters.microphone);
  const position = properties.hold(parameters.position);
  const distance = properties.hold(parameters.distance);
  const angle = properties.hold(parameters.angle);
  const cabinet = () => Math.round(speakers.value() - speakers.range.min);
  const cones = createMemo(() => {
    const [across, rows, radius] = cabinets[cabinet()] ?? cabinets[1];
    const [wide, high] = [across === 1 ? 0 : across === 2 ? (rows === 1 ? 160 : 144) : 79, 120];
    return Array.from({ length: across * rows }, (_, index) => ({
      x: width / 2 + ((index % across) - (across - 1) / 2) * wide,
      y: height / 2 + (Math.floor(index / across) - (rows - 1) / 2) * high,
      radius,
    }));
  });
  const x = () => cones()[0].x + cones()[0].radius * portion(position);
  const y = () => cones()[0].y;
  const away = () => portion(distance);
  const model = () => `microphone-${Math.round(kind.value() - kind.range.min)}`;
  let last = { x: 0, y: 0 };
  let tail = false;
  const take = (event: Touch) => {
    tail = !!(event.target as Element).closest(".tail");
    event.currentTarget.setPointerCapture(event.pointerId);
    last = { x: event.clientX, y: event.clientY };
  };
  const drag = (event: Touch) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const [right, down] = [event.clientX - last.x, event.clientY - last.y];
    if (!right && !down) return;
    last = { x: event.clientX, y: event.clientY };
    if (tail) {
      grip(angle);
      move(angle, (right + down) / 130);
    } else {
      grip({ ...position, also: distance });
      move(position, right / cones()[0].radius);
      move(distance, down / 170);
    }
  };
  return (
    <div class="grille" style={box(properties.box)}>
      <Show when={`speaker-cabinet-${cabinet()}`} keyed>
        {(file) => (
          <Rendered
            file={`gear/${file}`}
            class="speakers"
            fallback={
              <For each={cones()}>
                {(cone) => (
                  <i
                    class="cone"
                    style={{
                      left: `${cone.x}px`,
                      top: `${cone.y}px`,
                      width: `${cone.radius * 2}px`,
                      height: `${cone.radius * 2}px`,
                    }}
                  />
                )}
              </For>
            }
          />
        )}
      </Show>
      <i
        class="aim"
        style={{
          transform: `translate(${x()}px, ${y()}px) scale(${1 + away() * 1.4})`,
          opacity: 1 - away() * 0.5,
        }}
      />
      <span
        class="microphone"
        style={{
          transform: `translate(${x() + away() * 10}px, ${y() + away() * 26}px) scale(${0.86 + away() * 0.5}) rotate(${angle.value() * -0.4}deg)`,
        }}
        onPointerDown={take}
        onPointerMove={drag}
        onPointerUp={release}
        onPointerCancel={release}
      >
        <span class="shadow" style={{ transform: `translate(${5 + away() * 14}px, ${10 + away() * 30}px)` }}>
          <Sprite of={`${model()}-shadow`} />
        </span>
        <Sprite
          of={model()}
          fallback={
            <svg class={`drawing ${model()}`} viewBox="-30 -30 150 150" aria-hidden="true">
              <defs>
                <linearGradient id="microphone-body" x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0" stop-color="var(--light)" />
                  <stop offset="0.35" stop-color="var(--middle)" />
                  <stop offset="1" stop-color="var(--dark)" />
                </linearGradient>
                <pattern
                  id="microphone-mesh"
                  width="3"
                  height="3"
                  patternUnits="userSpaceOnUse"
                  patternTransform="rotate(45)"
                >
                  <path d="M0 0H3M0 0V3" stroke="#0008" stroke-width="1" />
                </pattern>
              </defs>
              <g transform="rotate(48)">
                <path class="cord" d={`M${78} 0q22 0 40 -14`} />
                <rect x={70} y="-6" width="14" height="12" rx="2" fill="#17181a" />
                <rect x="6" y="-11" width={70} height="22" rx="7" fill="url(#microphone-body)" />
                <rect class="ring" x="13" y="-13" width="4" height="26" rx="2" />
                <rect x="-14" y="-15" width="29" height="30" rx="14" fill="url(#microphone-body)" />
                <rect x="-14" y="-15" width="29" height="30" rx="14" fill="url(#microphone-mesh)" />
              </g>
            </svg>
          }
        />
        <i class="head" />
        <i class="tail" />
      </span>
      <div class="places">
        <For each={[position, distance, angle]}>
          {(hold) => (
            <span {...dial({ hold, tap: () => setTyping(hold) })} {...spoken(hold)}>
              <small>{hold.range.title}</small>
              {said(hold.range, hold.value())}
            </span>
          )}
        </For>
      </div>
    </div>
  );
}

const [stop, record, play, overdub, clear] = [0, 1, 2, 3, 4];
type Tape = { since: number; length: number };
// The pedal does not tell what is on the tape: the app remembers the loops it has seen.
const tapes = new Map<number, Tape>();

/** The button of the looper: record, play, overdub. */
export function Loop(properties: {
  place: { x: number; y: number; radius: number };
  hold: Hold;
  block: number;
  slow: boolean;
}) {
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
  const [down, setDown] = createSignal(false);
  return (
    <>
      <button
        type="button"
        class={`loop state-${now()} ${isAbsent("parts/loop-button") ? "" : "metal"}`}
        style={{
          ...at(properties.place.x, properties.place.y),
          width: `${properties.place.radius * 2}px`,
          height: `${properties.place.radius * 2}px`,
        }}
        aria-label={`${verb()}. ${state()}`}
        onPointerDown={() => {
          setDown(true);
          press(next());
        }}
        onPointerUp={() => setDown(false)}
        onPointerLeave={() => setDown(false)}
        onKeyDown={(event) => (event.key === "Enter" || event.key === " ") && press(next())}
      >
        <span class="middle">
          <Sprite of="loop-button" frame={down() ? 1 : 0} />
        </span>
        <Show when={!resting()}>
          <i class="hand" style={{ "animation-duration": `${turnTime()}s` }} />
        </Show>
        <b>{verb()}</b>
        <small>{state()}</small>
      </button>
      <button
        type="button"
        class="loop-side"
        style={at(properties.place.x - properties.place.radius - 56, properties.place.y)}
        disabled={!tape()}
        onClick={() => press(resting() ? play : stop)}
      >
        {resting() ? "Play" : "Stop"}
      </button>
      <button
        type="button"
        class="loop-side"
        style={at(properties.place.x + properties.place.radius + 56, properties.place.y)}
        disabled={!tape()}
        onClick={() => press(clear)}
      >
        Clear
      </button>
    </>
  );
}
