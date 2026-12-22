import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { there } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { plays } from "./look";
import { bands, parameters } from "./names";
import { type } from "./pack";
import { own } from "./packs";
import { act, position, rig, rigState, valueAt } from "./state";
import { describe, draw, type Hold, keys, knock, limit, portion, said, setAsked, spoken } from "./turn";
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
    if (!known) return [];
    const { file, pack } = known;
    const more = [files().length > 1 && `${place() + 1} of ${files().length}`, type(file), file.source?.creator];
    const all = [own(file) !== pack.title && own(file), ...more].filter(Boolean) as string[];
    return [all[0], all.slice(1).join(" · ")];
  };
  const Step = (properties: { by: 1 | -1 }) => (
    <button
      type="button"
      class="tool"
      aria-label={properties.by < 0 ? "Previous model" : "Next model"}
      onClick={() => step(properties.by)}
    >
      <Icon name={properties.by < 0 ? "back" : "next"} />
    </button>
  );
  const About = () => (
    <>
      <b class="short">{about()[0]}</b>
      <Show when={about()[1]}>
        <small class="short">{about()[1]}</small>
      </Show>
    </>
  );
  return (
    <Show when={now()}>
      <Show
        when={files().length > 1}
        fallback={
          <p class="tone alone">
            <About />
          </p>
        }
      >
        <div class="tone">
          <Step by={-1} />
          <button type="button" class="open" onClick={() => properties.list()}>
            <About />
            <Icon name="list" />
          </button>
          <Step by={1} />
        </div>
      </Show>
    </Show>
  );
}

/** The sliders of a graphic equalizer: draw the curve with a finger, or tap one to set it precisely. */
export function Faders(properties: { holds: Hold[] }) {
  let rail!: HTMLElement;
  let drew = false;
  const go = (event: Touch) => {
    const box = event.currentTarget.getBoundingClientRect();
    const { holds } = properties;
    const hold = holds[limit(Math.floor(((event.clientX - box.left) / box.width) * holds.length), 0, holds.length - 1)];
    const { top, height } = rail.getBoundingClientRect();
    const to = Math.round(valueAt(hold.range, 1 - (event.clientY - top) / height) * 2) / 2;
    drew = true;
    if (to === hold.value()) return;
    if (to === 0) knock(10);
    hold.set(to);
  };
  return (
    <div class="field faders" {...draw(() => properties.holds, go)}>
      <p>
        <small>Gain in {properties.holds[0].range.unit}</small>
        <small>Bands in Hz</small>
      </p>
      <For each={properties.holds}>
        {(hold) => (
          <div
            {...spoken(hold)}
            role="slider"
            aria-valuenow={hold.value()}
            tabindex="0"
            onKeyDown={keys(hold)}
            onPointerDown={() => {
              drew = false;
            }}
            onClick={() => drew || setAsked(hold)}
          >
            <b>{describe(hold.range, hold.value())[0]}</b>
            <i ref={rail}>
              <i
                style={{
                  top: `${50 - Math.max(0, portion(hold) - 0.5) * 100}%`,
                  bottom: `${Math.min(50, portion(hold) * 100)}%`,
                }}
              />
              <i class="cap" style={{ bottom: `${portion(hold) * 100}%` }} />
            </i>
            <small>{hold.range.title}</small>
          </div>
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

const [width, height] = [360, 210]; // of the curve, in its own points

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
  let taken = false;
  const take = (event: Touch) => {
    const area = event.currentTarget.getBoundingClientRect();
    const zoom = area.width / width;
    const [x, y] = [(event.clientX - area.left) / zoom, (event.clientY - area.top) / zoom];
    const far = spots().map((spot) => Math.hypot(spot.x - x, (spot.y - y) * 0.6));
    const nearest = far.indexOf(Math.min(...far));
    taken = far[nearest] < 60;
    if (taken) properties.choose(nearest);
  };
  const go = (event: Touch, first: boolean) => {
    const { frequency, gain } = points[properties.band];
    const zoom = event.currentTarget.getBoundingClientRect().width / width;
    const [right, up] = [(event.clientX - last.x) / zoom, (last.y - event.clientY) / zoom];
    last = { x: event.clientX, y: event.clientY };
    if (first || !taken) return;
    if (right)
      frequency.set(limit(frequency.value() * 1000 ** (right / width), frequency.range.min, frequency.range.max));
    if (up) gain?.set(limit(gain.value() + (up * 36) / height, gain.range.min, gain.range.max));
  };
  const hand = draw(() => {
    const { frequency, gain } = points[properties.band];
    return gain ? [frequency, gain] : [frequency];
  }, go);
  const touch = (event: Touch) => {
    take(event);
    hand.onPointerDown(event);
  };
  return (
    <div class="field curve" aria-hidden="true" {...hand} onPointerDown={touch}>
      <svg viewBox={`0 0 ${width} ${height}`} aria-hidden="true">
        <For each={[100, 1000, 10000]}>
          {(frequency) => (
            <>
              <path class="grid-line" d={`M${across(frequency)} 0V${height}`} />
              <text x={across(frequency) - 5} y={height - 6} text-anchor="end">
                {frequency < 1000 ? `${frequency} Hz` : `${frequency / 1000} kHz`}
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
/** Where they are on the pictures of the speakers, in parts of the width and the height. */
const spots = {
  speaker: ["0.462 0.500", "0.379 0.379", "0.466 0.258", "0.585 0.136"],
  "speaker-dome": ["0.495 0.500", "0.385 0.352", "0.478 0.252", "0.589 0.152"],
};
const levels = [0, 0.35, 0.675, 1]; // the part of the way to each: a new cabinet has the cap edge
const centimeters = [1, 3, 10, 30, 100]; // as far apart for the ear

/** The microphone before a speaker: a finger moves it from the cap to the edge of the cone, and away from it. */
export function Microphone(properties: { hold: Holds; dome: boolean }) {
  const [wide, setWide] = createSignal(358);
  const [word, setWord] = createSignal(54); // the widest of the names, more with large text
  let area!: HTMLDivElement;
  let names!: SVGGElement;
  onMount(() => {
    const measure = () => {
      setWide(area.clientWidth);
      setWord(Math.max(...[...names.querySelectorAll("text")].map((name) => name.getComputedTextLength())));
    };
    const watch = new ResizeObserver(() => requestAnimationFrame(measure));
    watch.observe(area);
    onCleanup(() => watch.disconnect());
  });
  // all lengths are of a phone that shows it 358 wide
  const zoom = () => limit(wide() / 358, 0.8, 1.4);
  const [left, right] = [() => wide() - 118 * zoom(), () => wide() - 18];
  const beside = () => left() - 14 - word(); // where the names begin, clear of the speaker
  const speaker = () => {
    const width = beside() - 12;
    return { width, height: 1.75 * width, top: -0.03 * width };
  };
  const free = () => left() - 22; // left of it the page scrolls
  const last = heights.length - 1;
  const at = createMemo(() =>
    spots[properties.dome ? "speaker-dome" : "speaker"].map((spot) => {
      const [x, y] = spot.split(" ").map(Number);
      return { x: x * speaker().width, y: speaker().top + y * speaker().height };
    }),
  );
  const scale = () => at()[0].y + 30; // of the distances
  const tight = () => right() - left() < 90;
  const high = () => speaker().top + speaker().height;
  const distance = properties.hold(parameters.distance);
  const place = { ...properties.hold(parameters.position), ends: ["cap", "cone edge"] as [string, string] };
  const model = properties.hold(parameters.microphone);
  const across = (part: number) => left() + (right() - left()) * part;
  // the heights are not all as far from each other: how many of them something is up, and back
  const count = (part: number) => {
    const below = Math.max(0, levels.findIndex((level) => level >= part) - 1);
    return below + (part - levels[below]) / (levels[below + 1] - levels[below]);
  };
  const up = (count: number) => {
    const below = Math.min(last - 1, Math.floor(count));
    return at()[below].y + (at()[below + 1].y - at()[below].y) * (count - below);
  };
  const height = (y: number) => {
    const over = at().findIndex((spot) => spot.y <= y);
    const below = over < 0 ? last - 1 : Math.max(0, over - 1);
    const above = limit((at()[below].y - y) / (at()[below].y - at()[below + 1].y), 0, 1);
    return levels[below] + (levels[below + 1] - levels[below]) * above;
  };
  const now = () => count(portion(place));
  const nearest = () => Math.round(now());
  const close = () => Math.abs(now() - nearest()) < 0.17;
  const named = () =>
    close() ? heights[nearest()] : `${heights[Math.floor(now())]} to ${heights[Math.ceil(now())].toLowerCase()}`;
  const [held, setHeld] = createSignal(false);
  /** Where the finger lets go close to a height that has a name, it means that one. */
  const settle = () => {
    setHeld(false);
    if (close()) place.set(valueAt(place.range, levels[nearest()]));
  };
  const line = () => up(close() && !held() ? nearest() : now());
  const go = (event: Touch) => {
    setHeld(true);
    const box = event.currentTarget.getBoundingClientRect();
    distance.set(valueAt(distance.range, (free() + event.clientX - box.left - left()) / (right() - left())));
    place.set(valueAt(place.range, height(event.clientY - box.top)));
  };
  return (
    <>
      <div class="field cabinet" ref={area}>
        <svg style={{ height: `${high()}px` }} aria-hidden="true">
          <image
            href={`parts/speaker${properties.dome ? "-dome" : ""}.webp`}
            y={speaker().top}
            height={speaker().height}
            width={speaker().width}
          />
          <g ref={names}>
            <For each={heights}>
              {(name, index) => {
                const spot = () => at()[index()];
                const near = () => index() === nearest();
                return (
                  <>
                    <path classList={{ near: near() }} d={`M${spot().x} ${spot().y}H${beside() - 5}`} />
                    <circle classList={{ near: near() }} cx={spot().x} cy={spot().y} r="3" />
                    <text x={beside()} y={spot().y + 4} classList={{ near: near() }}>
                      {name}
                    </text>
                    <For each={centimeters}>
                      {(away) => <circle cx={across(position(distance.range, away))} cy={spot().y} r="1.5" />}
                    </For>
                  </>
                );
              }}
            </For>
          </g>
          <For each={centimeters.filter((_, index) => !tight() || index % 2 === 0)}>
            {(away) => (
              <text x={across(position(distance.range, away))} y={scale()} text-anchor="middle">
                {away}
              </text>
            )}
          </For>
          <text x={left() - 14} y={scale()} text-anchor="end">
            cm
          </text>
          <path class="away" d={`M${left()} ${line()}H${across(portion(distance))}`} />
          <circle class="here" cx={across(portion(distance))} cy={line()} r="13" />
        </svg>
        {/* Up and down the speaker, and to the sides away from it */}
        <div
          class="reach"
          style={{ left: `${free()}px`, height: `${scale() + 10}px` }}
          {...draw(() => [distance, place], go, settle)}
          {...spoken(place)}
          role="slider"
          aria-valuenow={place.value()}
          tabindex="0"
          aria-label="Place of the microphone"
          aria-valuetext={`${named()}, ${said(distance.range, distance.value())} away`}
          onKeyDown={keys(place, distance)}
        />
        <div class="readings" style={{ left: `${beside() - 8}px`, height: `${high() - scale() - 14}px` }}>
          <For each={[place, distance]}>
            {(hold) => (
              <button type="button" onClick={() => setAsked(hold)}>
                <small>{hold.range.title}</small>
                <b>{hold === place ? named() : said(hold.range, hold.value())}</b>
              </button>
            )}
          </For>
        </div>
      </div>
      <div class="microphones" role="radiogroup" aria-label={model.range.title}>
        <For each={model.range.choices}>
          {(name, index) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              role="radio"
              class="outlined"
              aria-checked={index() === Math.round(model.value())}
              onClick={() => model.set(index())}
            >
              <Show when={there(`parts/microphone-${index()}.webp`)} fallback={<Icon name="microphone" />}>
                <img src={`parts/microphone-${index()}.webp`} alt="" draggable={false} />
              </Show>
              {name.replace(" drum", "")}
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
          <i class="turn" style={{ "animation-duration": `${turnTime()}s` }} />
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
