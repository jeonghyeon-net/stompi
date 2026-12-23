import { createEffect, createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { hasLooper } from "./feet";
import type { Block, Loop as Tape } from "./gen/rig_pb";
import { Icon } from "./icons";
import { wide as roomy, setLooping } from "./layers";
import { plays } from "./look";
import { bands } from "./names";
import { type } from "./pack";
import { own } from "./packs";
import { rigState, valueAt } from "./state";
import { choose } from "./store";
import {
  describe,
  draw,
  type Finger,
  type Hold,
  keys,
  knock,
  limit,
  portion,
  setAsked,
  spoken,
  wheeling,
} from "./turn";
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

const half = (decibels: number) => Math.round(2 * decibels) / 2;

/** The sliders of a graphic equalizer: draw the curve with a finger, or tap one to set it precisely. */
export function Faders(properties: { holds: Hold[] }) {
  let field!: HTMLDivElement;
  let rail!: HTMLElement;
  let drew = false;
  let clicked = false; // a click of a mouse only chooses, and two ask for the number, as with a knob
  const go = ({ x, y, width }: Finger) => {
    const { holds } = properties;
    const hold = holds[limit(Math.floor((x / width) * holds.length), 0, holds.length - 1)];
    const { top, height } = rail.getBoundingClientRect();
    const over = top - field.getBoundingClientRect().top;
    const to = half(valueAt(hold.range, 1 - (y - over) / height));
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
            onPointerDown={(event) => {
              drew = false;
              clicked = event.pointerType === "mouse";
            }}
            onClick={() => drew || clicked || setAsked(inHertz(hold))}
            onDblClick={() => setAsked(inHertz(hold))}
            on:wheel={wheeling({
              ...hold,
              next: (by) => hold.set(limit(half(hold.value() + Math.sign(by) / 2), hold.range.min, hold.range.max)),
            })}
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

const [stop, record, play, overdub, clear, undo, redo] = [0, 1, 2, 3, 4, 5, 6];

/** Leads from the block to the page of the looper, of which the pedal has one. */
const ToLooper = () => (
  <button type="button" class="wide strong to-looper" onClick={() => setLooping(true)}>
    <Icon name="looper" />
    Open the looper
  </button>
);

/** What works a looper: its page, or for one of its own the button to record, play and overdub. */
export const Loop = (properties: { hold: Hold; tape?: Tape; slow: boolean }) => (
  <Show when={hasLooper() && !properties.tape?.own} fallback={<OwnLoop {...properties} />}>
    <ToLooper />
  </Show>
);

function OwnLoop(properties: { hold: Hold; tape?: Tape; slow: boolean }) {
  const now = () => Math.round(properties.hold.value());
  const length = () => properties.tape?.seconds ?? 0;
  const resting = () => now() === stop || now() === clear;
  const next = () => (resting() ? (length() ? play : record) : [play, undo, redo].includes(now()) ? overdub : play);
  const state = () =>
    ["", "Recording", "Playing", "Overdubbing", "", "Playing", "Playing"][now()] || (length() ? "Stopped" : "Empty");
  const verb = () => ["Stop", "Record", "Play", "Overdub"][next()];
  const turnTime = () =>
    now() === record ? 60 : (length() || 60 / (rigState()?.tempo || 120)) * (properties.slow ? 2 : 1);
  const press = (to: number) => {
    knock(15);
    properties.hold.set(to);
  };
  return (
    <div class="looper">
      <div>
        <button
          type="button"
          class="side"
          disabled={!properties.tape?.layered || resting()}
          onClick={() => press(properties.tape?.undone ? redo : undo)}
        >
          {properties.tape?.undone ? "Redo" : "Undo"}
        </button>
        <button
          type="button"
          class="side"
          disabled={!length() && resting()}
          onClick={() => press(resting() ? play : stop)}
        >
          {resting() ? "Play" : "Stop"}
        </button>
      </div>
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
      <button type="button" class="side" disabled={!length()} onClick={() => press(clear)}>
        Clear
      </button>
    </div>
  );
}
