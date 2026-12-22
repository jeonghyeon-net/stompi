import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import { there } from "./gear";
import type { Block } from "./gen/rig_pb";
import { plays } from "./grid";
import { bands, parameters } from "./names";
import { type } from "./pack";
import { bare, own } from "./packs";
import { Icon } from "./parts";
import { act, library, position, rig, rigState, valueAt } from "./state";
import { describe, type Hold, knock, limit, portion, said, setAsked } from "./turn";
import "./machines.css";

type Holds = (name: string) => Hold;
type Touch = PointerEvent & { currentTarget: HTMLElement };

/** Which of the files of its tone a block plays: a step to the next, or all of them in a list. */
export function Tone(properties: { block: Block; list: () => void }) {
  const now = () => plays(properties.block);
  const files = () => now()?.pack.files ?? [];
  const place = () => files().findIndex((file) => file.name === properties.block.file);
  const step = (by: number) => {
    const next = files()[(place() + by + files().length) % files().length];
    act(() => rig.choose({ id: properties.block.id, file: next.name }));
  };
  const about = (): string[] => {
    const known = now();
    if (!properties.block.file) return ["No tone yet", "Replace it to choose one"];
    if (!known) return [bare(properties.block.file), "Not on the pedal. Replace it with another"];
    const { file, pack } = known;
    const more = [files().length > 1 && `${place() + 1} of ${files().length}`, type(file), file.source?.creator];
    const all = [own(file) !== pack.title && own(file), ...more].filter(Boolean) as string[];
    return [all[0], all.slice(1).join(" · ")];
  };
  const Name = () => (
    <>
      <b>{about()[0]}</b>
      <Show when={about()[1]}>
        <small>{about()[1]}</small>
      </Show>
    </>
  );
  return (
    <div class="tone" classList={{ lost: !!properties.block.file && !now() && !!library() }}>
      <Show when={files().length > 1}>
        <button type="button" class="tool" aria-label="Previous model" onClick={() => step(-1)}>
          <Icon name="back" />
        </button>
      </Show>
      <Show
        when={files().length > 1}
        fallback={
          <div class="open">
            <Name />
          </div>
        }
      >
        <button type="button" class="open" onClick={() => properties.list()}>
          <Name />
        </button>
      </Show>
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

const heights = ["Cap", "Cap edge", "Cone", "Cone edge"];
/** Where they are on the picture of the speaker, in the points of the drawing. */
const spots = ["62 112", "52 85", "63 59", "78 32"];
const centimeters = [1, 3, 10, 30, 100]; // as far apart for the ear

/** The microphone before a speaker: a finger moves it from the cap to the edge of the cone, and away from it. */
export function Microphone(properties: { hold: Holds; dome: boolean }) {
  const [wide, high, left, right, top, bottom] = [358, 230, 210, 340, 26, 190];
  const free = 192; // left of it the page scrolls
  const distance = properties.hold(parameters.distance);
  const place = properties.hold(parameters.position);
  const model = properties.hold(parameters.microphone);
  const across = (part: number) => left + (right - left) * part;
  const up = (part: number) => bottom - (bottom - top) * part;
  const last = heights.length - 1;
  const nearest = () => Math.round(portion(place) * last);
  const go = (event: Touch) => {
    const area = event.currentTarget.getBoundingClientRect();
    const zoom = area.width / (wide - free);
    const [x, y] = [free + (event.clientX - area.left) / zoom, (event.clientY - area.top) / zoom];
    distance.set(valueAt(distance.range, (x - left) / (right - left)));
    place.set(valueAt(place.range, (bottom - y) / (bottom - top)));
  };
  return (
    <>
      <div class="field cabinet">
        <svg viewBox={`0 0 ${wide} ${high}`} aria-hidden="true">
          <image href={`parts/speaker${properties.dome ? "-dome" : ""}.webp`} x="4" y="2" height="220" width="126" />
          <For each={heights}>
            {(name, index) => {
              const y = up(index() / last);
              return (
                <>
                  <path classList={{ near: index() === nearest() }} d={`M${spots[index()]}L132 ${y}H138`} />
                  <text x="142" y={y + 4} classList={{ near: index() === nearest() }}>
                    {name}
                  </text>
                  <For each={centimeters}>
                    {(away) => <circle cx={across(position(distance.range, away))} cy={y} r="1.5" />}
                  </For>
                </>
              );
            }}
          </For>
          <For each={centimeters}>
            {(away) => (
              <text x={across(position(distance.range, away))} y={bottom + 30} text-anchor="middle">
                {away}
              </text>
            )}
          </For>
          <text x="142" y={bottom + 30}>
            cm away
          </text>
          <path class="away" d={`M${left} ${up(portion(place))}H${across(portion(distance))}`} />
          <circle class="here" cx={across(portion(distance))} cy={up(portion(place))} r="13" />
        </svg>
        <div
          class="reach"
          style={{ left: `${(free / wide) * 100}%`, "aspect-ratio": `${wide - free} / ${high}` }}
          onPointerDown={(event) => {
            event.currentTarget.setPointerCapture(event.pointerId);
            go(event);
          }}
          onPointerMove={(event) => event.currentTarget.hasPointerCapture(event.pointerId) && go(event)}
        />
        <button type="button" class="reading" onClick={() => setAsked(place)}>
          <small>{heights[nearest()]}</small>
          <b>{said(place.range, place.value())}</b>
        </button>
        <button type="button" class="reading" onClick={() => setAsked(distance)}>
          <small>{distance.range.title}</small>
          <b>{said(distance.range, distance.value())}</b>
        </button>
      </div>
      <div class="microphones" role="radiogroup" aria-label={model.range.title}>
        <For each={model.range.choices}>
          {(name, index) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              role="radio"
              aria-checked={index() === Math.round(model.value())}
              onClick={() => model.set(index())}
            >
              <Show when={there(`parts/microphone-${index()}.webp`)} fallback={<Icon name="microphone" />}>
                <img src={`parts/microphone-${index()}.webp`} alt="" draggable={false} />
              </Show>
              {name}
            </button>
          )}
        </For>
      </div>
    </>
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
