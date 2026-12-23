import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Bar } from "./controls";
import { there } from "./gear";
import type { Block } from "./gen/rig_pb";
import { lastStep } from "./history";
import { Icon } from "./icons";
import { wide as roomy } from "./layers";
import { plays } from "./look";
import { bands, ofSecond, parameters } from "./names";
import { type } from "./pack";
import { own } from "./packs";
import { position, rigState, told, valueAt } from "./state";
import { choose } from "./store";
import { describe, draw, type Finger, type Hold, keys, knock, limit, portion, said, setAsked, spoken } from "./turn";
import "./machines.css";

type Holds = (name: string) => Hold;

/** Which of the files of its tone a block plays: a step to the next, or all of them in a list. */
export function Tone(properties: { block: Block; list: () => void }) {
  const now = () => plays(properties.block);
  const files = () => now()?.pack.files ?? [];
  const place = () => files().findIndex((file) => file.name === properties.block.file);
  const step = (by: number) => {
    const next = files()[(place() + by + files().length) % files().length];
    choose(properties.block, next.name);
  };
  const about = (): string[] => {
    const known = now();
    if (!known) return [];
    const { file, pack } = known;
    // of one of many, the list tells the creator
    const more =
      files().length > 1 ? [`${place() + 1} of ${files().length}`, type(file)] : [type(file), file.source?.creator];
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

/** A band is called by its frequency, in short: "2.2k". */
const inHertz = (hold: Hold): Hold => ({
  ...hold,
  range: { ...hold.range, title: hold.range.title.replace(/k?$/, (kilo) => ` ${kilo}Hz`) },
});

/** The sliders of a graphic equalizer: draw the curve with a finger, or tap one to set it precisely. */
export function Faders(properties: { holds: Hold[] }) {
  let field!: HTMLDivElement;
  let rail!: HTMLElement;
  let drew = false;
  const go = ({ x, y, width }: Finger) => {
    const { holds } = properties;
    const hold = holds[limit(Math.floor((x / width) * holds.length), 0, holds.length - 1)];
    const { top, height } = rail.getBoundingClientRect();
    const over = top - field.getBoundingClientRect().top;
    const to = Math.round(valueAt(hold.range, 1 - (y - over) / height) * 2) / 2;
    drew = true;
    if (to === hold.value()) return;
    if (to === 0) knock(10);
    hold.set(to);
  };
  return (
    <div
      class="field faders"
      style={{ "--count": properties.holds.length }}
      ref={field}
      {...draw(() => properties.holds, go)}
    >
      <p>
        <small>Gain in {properties.holds[0].range.unit}</small>
        <small>Bands in Hz</small>
      </p>
      <For each={properties.holds}>
        {(hold) => (
          <div
            {...spoken(inHertz(hold))}
            role="slider"
            aria-valuenow={hold.value()}
            tabindex="0"
            onKeyDown={keys(inHertz(hold))}
            onPointerDown={() => {
              drew = false;
            }}
            onClick={() => drew || setAsked(inHertz(hold))}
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

/** The curve of the parametric equalizer, with a point to drag for each band. */
export function Curve(properties: { hold: Holds; band: number; choose: (band: number) => void }) {
  const [width, setWidth] = createSignal(358);
  const [room, setRoom] = createSignal(0);
  const height = () => (roomy() ? room() : Math.min(0.58 * width(), 280));
  let area!: HTMLDivElement;
  onMount(() => {
    const measure = () => {
      setWidth(area.clientWidth);
      if (roomy()) setRoom(area.clientHeight);
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(area);
    onCleanup(() => watch.disconnect());
  });
  const across = (frequency: number) => (Math.log(frequency / 20) / Math.log(1000)) * width();
  const down = (gain: number) => height() / 2 - (limit(gain, -20, 20) * height()) / 36;
  const points = bands.map((band) => ({
    ...band,
    frequency: properties.hold(band.frequency),
    gain: band.gain ? properties.hold(band.gain) : undefined,
    width: band.width ? properties.hold(band.width) : undefined,
  }));
  const spots = () =>
    points.map((point) => ({
      x: limit(across(point.frequency.value()), 12, width() - 12),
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
    for (let x = 0; x <= width(); x += 3) {
      const frequency = 20 * 1000 ** (x / width());
      const gain = now.reduce((sum, band) => {
        const ratio = band.above ? frequency / band.frequency : band.frequency / frequency;
        return sum + response(band.shape, ratio, band.gain, band.width);
      }, 0);
      path.push(`${x} ${down(gain).toFixed(1)}`);
    }
    return `M${path.join("L")}`;
  });
  let from: { x: number; y: number } | undefined; // the finger to the point that it took
  const take = (event: PointerEvent & { currentTarget: HTMLElement }) => {
    const { left, top } = event.currentTarget.getBoundingClientRect();
    const [x, y] = [event.clientX - left, event.clientY - top];
    const far = spots().map((spot) => Math.hypot(spot.x - x, (spot.y - y) * 0.6));
    const nearest = far.indexOf(Math.min(...far));
    from = far[nearest] < 60 ? { x: spots()[nearest].x - x, y: spots()[nearest].y - y } : undefined;
    if (from) properties.choose(nearest);
  };
  const go = (finger: Finger, first: boolean) => {
    if (first || !from) return;
    const { frequency, gain } = points[properties.band];
    const [right, up] = [(finger.x + from.x) / width(), height() / 2 - finger.y - from.y];
    frequency.set(limit(20 * 1000 ** right, frequency.range.min, frequency.range.max));
    gain?.set(limit((up * 36) / height(), gain.range.min, gain.range.max));
  };
  const hand = draw(() => {
    const { frequency, gain } = points[properties.band];
    return gain ? [frequency, gain] : [frequency];
  }, go);
  return (
    <div
      class="field curve"
      ref={area}
      aria-hidden="true"
      {...hand}
      onPointerDown={(event) => {
        take(event);
        hand.onPointerDown(event);
      }}
    >
      <svg style={{ height: `${height()}px` }} aria-hidden="true">
        <For each={[100, 1000, 10000]}>
          {(frequency) => (
            <>
              <path class="grid-line" d={`M${across(frequency)} 0V${height()}`} />
              <text x={across(frequency) - 5} y={height() - 6} text-anchor="end">
                {frequency < 1000 ? `${frequency} Hz` : `${frequency / 1000} kHz`}
              </text>
            </>
          )}
        </For>
        <path class="grid-line" d={`M0 ${height() / 2}H${width()}`} />
        <path class="area" d={`${line()}V${height() / 2}H0Z`} />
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

/**
 * The microphones before a speaker: a finger moves them from the cap to the edge of the cone, and away from it. With
 * two, what is said and chosen below belongs to one of them.
 */
export function Microphone(properties: {
  hold: Holds;
  dome: boolean;
  pair: boolean; // whether the pedal has a second one
  second: boolean; // which one is chosen
  choose: (second: boolean) => void;
}) {
  const [wide, setWide] = createSignal(358);
  const [free, setFree] = createSignal(0); // height on a wide screen, all of which it takes
  const [word, setWord] = createSignal(54); // the widest of the names, more with large text
  const [large, setLarge] = createSignal(false); // text, with no room for the readings beside the speaker
  let area!: HTMLDivElement;
  let names!: SVGGElement;
  let reading!: HTMLElement;
  onMount(() => {
    const measure = () => {
      setWide(area.clientWidth);
      setFree(roomy() ? area.clientHeight : 0);
      setWord(Math.max(...[...names.querySelectorAll("text")].map((name) => name.getComputedTextLength())));
      setLarge(reading.offsetHeight > 18);
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(area);
    watch.observe(reading);
    onCleanup(() => watch.disconnect());
  });
  const speaker = () => {
    // the distances take a quarter of a phone, and all that is left on a tablet
    const room = wide() - Math.max(88, wide() * 0.28) - 50 - word();
    const width = free() ? limit(free() / 1.72, 88, Math.max(88, Math.min(room, 300))) : limit(room, 88, 204);
    return { width, height: 1.75 * width, top: -0.03 * width };
  };
  const beside = () => speaker().width + 12; // where the names begin, clear of the speaker
  const [left, right] = [() => beside() + word() + 20, () => wide() - 18];
  const begin = () => left() - 24; // left of it the page scrolls
  const last = heights.length - 1;
  const at = createMemo(() =>
    spots[properties.dome ? "speaker-dome" : "speaker"].map((spot) => {
      const [x, y] = spot.split(" ").map(Number);
      return { x: x * speaker().width, y: speaker().top + y * speaker().height };
    }),
  );
  const scale = () => at()[0].y + 27; // of the distances
  const tight = () => right() - left() < 1.4 * word();
  const high = () => free() || Math.max(speaker().top + speaker().height, scale() + 60); // with room for the readings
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
  /** One of the microphones: where it is, and what that is called. */
  const stand = (called: (name: string) => string) => {
    const distance = properties.hold(called(parameters.distance));
    const place = { ...properties.hold(called(parameters.position)), ends: ["cap", "cone edge"] as [string, string] };
    const now = () => count(portion(place));
    const nearest = () => Math.round(now());
    const close = () => Math.abs(now() - nearest()) < 0.17;
    const named = () =>
      close() ? heights[nearest()] : `${heights[Math.floor(now())]} to ${heights[Math.ceil(now())].toLowerCase()}`;
    return { distance, place, now, nearest, close, named, x: () => across(portion(distance)) };
  };
  type Stand = ReturnType<typeof stand>;
  const stands = [stand((name) => name), ...(properties.pair ? [stand(ofSecond)] : [])];
  const models = [parameters.microphone, ...(properties.pair ? [parameters.second] : [])].map(properties.hold);
  const both = () => (models[1]?.value() ? stands : stands.slice(0, 1));
  const mine = () => stands[+properties.second];
  const color = (one: Stand) => (one === stands[0] ? "var(--accent)" : "var(--second)");
  const [held, setHeld] = createSignal(false);
  const y = (one: Stand) => up(one.close() && !(held() && one === mine()) ? one.nearest() : one.now());
  /** Where the finger lets go close to a height that has a name, it means that one. */
  const settle = () => {
    setHeld(false);
    const { close, place, nearest } = mine();
    if (close()) place.set(valueAt(place.range, levels[nearest()]));
  };
  let from = { x: 0, y: 0 }; // the finger to the middle of what it took
  const go = (at: Finger, first: boolean) => {
    const finger = { x: begin() + at.x, y: at.y };
    if (first) {
      const far = (one: Stand) => Math.hypot(one.x() - finger.x, y(one) - finger.y);
      const [taken] = both().toSorted((one, other) => far(one) - far(other));
      const near = far(taken) < 30;
      if (near) properties.choose(taken === stands[1]);
      from = near ? { x: taken.x() - finger.x, y: y(taken) - finger.y } : { x: 0, y: 0 };
    }
    setHeld(true);
    const { distance, place } = mine();
    distance.set(valueAt(distance.range, (finger.x + from.x - left()) / (right() - left())));
    place.set(valueAt(place.range, height(finger.y + from.y)));
  };
  const [dynamic, condenser] = [0, 1];
  // the pedal counts those of the second from one: zero is none
  const model = () => Math.round(models[+properties.second].value()) - +properties.second;
  /** Adds one that sounds unlike the first, where the first is not. */
  const add = () => {
    const [first, second] = stands;
    models[1].set((Math.round(models[0].value()) === condenser ? dynamic : condenser) + 1);
    second.place.set(valueAt(second.place.range, portion(first.place) > 0.6 ? 0 : 1));
    second.distance.set(first.distance.value());
    properties.choose(true);
  };
  const remove = () => {
    properties.choose(false);
    models[1].set(0);
    told("The second microphone is gone.", lastStep());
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
                const who = () => [mine(), ...both()].find((one) => one.nearest() === index());
                const near = () => !!who();
                const line = () => {
                  const one = who();
                  return one && color(one);
                };
                return (
                  <>
                    <path
                      style={{ stroke: line() }}
                      classList={{ near: near() }}
                      d={`M${spot().x} ${spot().y}H${beside() - 5}`}
                    />
                    <circle style={{ fill: line() }} cx={spot().x} cy={spot().y} r="3" />
                    <text x={beside()} y={spot().y + 4} classList={{ near: near() }}>
                      {name}
                    </text>
                    <For each={centimeters}>
                      {(away) => <circle cx={across(position(mine().distance.range, away))} cy={spot().y} r="1.5" />}
                    </For>
                  </>
                );
              }}
            </For>
          </g>
          <For each={centimeters.filter((_, index) => !tight() || index % 2 === 0)}>
            {(away) => (
              <text x={across(position(mine().distance.range, away))} y={scale()} text-anchor="middle">
                {away}
              </text>
            )}
          </For>
          <text x={left() - 14} y={scale()} text-anchor="end">
            cm
          </text>
          <For each={both().toSorted((one, other) => +(one === mine()) - +(other === mine()))}>
            {(one) => (
              <g style={{ color: color(one) }} classList={{ faint: one !== mine() }}>
                <path class="away" d={`M${left()} ${y(one)}H${one.x()}`} />
                <circle class="ground" cx={one.x()} cy={y(one)} r="13" />
                <circle class="here" cx={one.x()} cy={y(one)} r="13" />
                <Show when={both().length > 1}>
                  <text class="number" x={one.x()} y={y(one) + 5} text-anchor="middle">
                    {stands.indexOf(one) + 1}
                  </text>
                </Show>
              </g>
            )}
          </For>
        </svg>
        {/* Up and down the speaker, and to the sides away from it */}
        <div
          class="reach"
          style={{ left: `${begin()}px`, height: `${scale() + 10}px` }}
          {...draw(() => both().flatMap(({ distance, place }) => [distance, place]), go, settle)}
          {...spoken(mine().place)}
          role="slider"
          aria-valuenow={mine().place.value()}
          tabindex="0"
          aria-label="Place of the microphone"
          aria-valuetext={`${mine().named()}, ${said(mine().distance.range, mine().distance.value())} away`}
          onKeyDown={(event) => keys(mine().place, mine().distance)(event)}
        />
        <div
          class="readings"
          classList={{ below: large() }}
          style={large() ? {} : { left: `${beside() - 8}px`, height: `${high() - scale() - 14}px` }}
        >
          <button type="button" onClick={() => setAsked(mine().place)}>
            <small ref={reading}>Position</small>
            <b>{mine().named()}</b>
          </button>
          <button type="button" onClick={() => setAsked(mine().distance)}>
            <small>Distance</small>
            <b>{said(mine().distance.range, mine().distance.value())}</b>
          </button>
        </div>
      </div>
      <Show when={properties.pair}>
        <Show
          when={both().length > 1}
          fallback={
            <button type="button" class="pill another" onClick={add}>
              <Icon name="plus" /> Second microphone
            </button>
          }
        >
          <div class="couple">
            <For each={stands}>
              {(one, index) => (
                <button
                  type="button"
                  class="which"
                  style={{ color: color(one), order: 2 * index() }}
                  aria-label={`Microphone ${index() + 1}`}
                  aria-pressed={one === mine()}
                  onClick={() => properties.choose(index() === 1)}
                >
                  <span>{index() + 1}</span>
                </button>
              )}
            </For>
            <Bar hold={properties.hold(parameters.balance)} />
            <button type="button" class="tool" aria-label="Remove the second microphone" onClick={remove}>
              <Icon name="trash" />
            </button>
          </div>
        </Show>
      </Show>
      <div class="microphones" role="radiogroup" aria-label={models[+properties.second].range.title}>
        <For each={models[0].range.choices}>
          {(name, index) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              role="radio"
              class="outlined"
              aria-checked={index() === model()}
              onClick={() => models[+properties.second].set(index() + +properties.second)}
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
