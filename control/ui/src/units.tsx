import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import { box } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./parts";
import { act, library, rig, rigState } from "./state";
import { find } from "./store";
import { at, dial, hold as grip, type Hold, release, said, setTyping, spoken } from "./turn";

type Holds = (name: string) => Hold;
const clamp = (v: number, low: number, high: number) => Math.min(high, Math.max(low, v));
const plainName = (file: string) => file.replace(/\.(nam|wav)$/i, "");

/** The screen of a unit that plays a file. */
export function Screen(props: { block: Block; folder: string; box: number[] }) {
  const files = () => library()?.files.filter((f) => f.folder === props.folder) ?? [];
  const place = () => files().findIndex((f) => f.name === props.block.file);
  const source = () => files()[place()]?.source;
  const lost = () => !!library() && !!props.block.file && place() < 0;
  const [broken, setBroken] = createSignal("");
  const step = (by: number) => {
    const all = files();
    const next = all[place() < 0 ? 0 : (place() + by + all.length) % all.length];
    if (next) act(() => rig.choose({ id: props.block.id, file: next.name }));
  };
  const words = () => {
    if (lost()) return ["Not on the pedal", plainName(props.block.file), "Find another tone"];
    if (!props.block.file)
      return props.folder === "models"
        ? ["Choose a tone", "Find a captured amp or pedal"]
        : ["Choose a file", "Find an impulse response"];
    const s = source();
    return [s?.title || plainName(props.block.file), s?.name, s?.creator && `by ${s.creator}`];
  };
  return (
    <div class="screen" classList={{ lost: lost() }} style={box(props.box)}>
      <button type="button" class="tone-name" onClick={() => find(props.block.id, props.folder)}>
        <span class="photo">
          <Show
            when={source()?.image !== broken() && source()?.image}
            fallback={<Icon name={lost() ? "search" : !props.block.file ? "plus" : "wave"} />}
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

const bands = [
  { shape: "cut", frequency: "cut1", side: -1 },
  { shape: "shelf", frequency: "frequency1", gain: "gain1", side: 1 },
  { shape: "bell", frequency: "frequency2", gain: "gain2", q: "q2", side: 0 },
  { shape: "bell", frequency: "frequency3", gain: "gain3", q: "q3", side: 0 },
  { shape: "shelf", frequency: "frequency4", gain: "gain4", side: -1 },
  { shape: "cut", frequency: "cut2", side: 1 },
];

/** How much a band changes a frequency, in dB; r is the frequency over the band's. */
function response(shape: string, r: number, gain: number, q: number) {
  const s2 = -r * r;
  const size = (re: number, im: number) => re * re + im * im;
  const a = 10 ** (gain / 40);
  if (shape === "cut") return 10 * Math.log10(1 / size(1 + s2, r * Math.SQRT2) + 1e-6);
  if (shape === "bell") return 10 * Math.log10(size(1 + s2, (r * a) / q) / size(1 + s2, r / (a * q)));
  const slope = Math.sqrt(2 * a) * r;
  return 10 * Math.log10((a * a * size(s2 + a, slope)) / size(a * s2 + 1, slope));
}

/** The curve of the parametric equalizer, and its points to drag. */
export function Curve(props: { box: number[]; hold: Holds }) {
  const [, , w, h] = props.box;
  const x = (hz: number) => (Math.log(hz / 20) / Math.log(1000)) * w;
  const y = (dB: number) => h / 2 - (clamp(dB, -20, 20) * h) / 36;
  const points = bands.map((b) => ({
    ...b,
    f: props.hold(b.frequency),
    g: b.gain ? props.hold(b.gain) : undefined,
    q: b.q ? props.hold(b.q) : undefined,
  }));
  const spot = (p: (typeof points)[number]) => ({ x: clamp(x(p.f.value()), 7, w - 7), y: y(p.g?.value() ?? 0) });
  const line = createMemo(() => {
    const now = points.map((p) => ({ ...p, hz: p.f.value(), dB: p.g?.value() ?? 0, width: p.q?.value() ?? 1 }));
    let d = "";
    for (let i = 0; i <= w; i += 3) {
      const hz = 20 * 1000 ** (i / w);
      const sum = now.reduce((dB, b) => {
        const r = b.side < 0 ? b.hz / hz : hz / b.hz;
        return dB + response(b.shape, r, b.dB, b.width);
      }, 0);
      d += `${d ? "L" : "M"}${i} ${y(sum).toFixed(1)}`;
    }
    return d;
  });
  const [taken, setTaken] = createSignal(-1);
  let last = { x: 0, y: 0 };
  let tapped = 0;
  const down = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    const r = e.currentTarget.getBoundingClientRect();
    const [px, py] = [((e.clientX - r.left) * w) / r.width, ((e.clientY - r.top) * h) / r.height];
    const far = points.map((p) => Math.hypot(spot(p).x - px, (spot(p).y - py) * 0.6));
    const nearest = far.indexOf(Math.min(...far));
    if (far[nearest] > 40) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    last = { x: e.clientX, y: e.clientY };
    if (nearest === taken() && e.timeStamp - tapped < 350) points[nearest].g?.set(0);
    tapped = e.timeStamp;
    setTaken(nearest);
  };
  const move = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    const p = points[taken()];
    if (!p || !e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const zoom = e.currentTarget.getBoundingClientRect().width / w;
    const [dx, dy] = [(e.clientX - last.x) / zoom, (e.clientY - last.y) / zoom];
    if (!dx && !dy) return;
    last = { x: e.clientX, y: e.clientY };
    grip({ ...p.f, also: p.g });
    p.f.set(clamp(p.f.value() * 1000 ** (dx / w), p.f.range.min, p.f.range.max));
    p.g?.set(clamp(p.g.value() - (dy * 36) / h, p.g.range.min, p.g.range.max));
  };
  return (
    <div
      class="curve"
      style={box(props.box)}
      aria-hidden="true"
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={release}
      onPointerCancel={release}
    >
      <svg viewBox={`0 0 ${w} ${h}`}>
        <For each={[100, 1000, 10000]}>{(hz) => <path class="grid-line" d={`M${x(hz)} 0V${h}`} />}</For>
        <path class="grid-line" d={`M0 ${h / 2}H${w}`} />
        <path class="area" d={`${line()}V${h / 2}H0Z`} />
        <path class="line" d={line()} />
        <For each={points}>
          {(p, i) => (
            <circle
              r={p.g ? 7 : 5}
              classList={{ taken: taken() === i(), cut: !p.g }}
              style={{ transform: `translate(${spot(p).x}px, ${spot(p).y}px)` }}
            />
          )}
        </For>
      </svg>
    </div>
  );
}

/** A pedal to rock with a finger. */
export const Treadle = (props: { of: { x: number; y: number; w: number; h: number }; hold: Hold }) => (
  <span
    class="treadle at"
    style={{
      left: `${props.of.x}px`,
      top: `${props.of.y}px`,
      width: `${props.of.w}px`,
      height: `${props.of.h}px`,
    }}
    {...dial({ hold: props.hold, travel: props.of.h * 0.8, still: true })}
    {...spoken(props.hold)}
  >
    <span class="plate" style={{ transform: `perspective(500px) rotateX(${(at(props.hold) - 0.5) * 22}deg)` }}>
      <i class="shade" style={{ opacity: at(props.hold) }} />
    </span>
  </span>
);

// The cones of each cabinet: across, down, and how large
const cones = [
  [1, 1, 62],
  [1, 1, 96],
  [2, 1, 76],
  [2, 2, 60],
  [1, 1, 114],
  [4, 2, 38],
];

/** The microphone before the speakers: drag it along the cone and away from it, and its tail to turn it. */
export function Microphone(props: { box: number[]; hold: Holds; speakers: number }) {
  const [, , w, h] = props.box;
  const [position, distance, angle, kind] = ["position", "distance", "angle", "microphone"].map((n) => props.hold(n));
  const cab = () => cones[Math.round(props.speakers)] ?? cones[1];
  const all = () => {
    const [across, down, r] = cab();
    return Array.from({ length: across * down }, (_, i) => ({
      x: (w * ((i % across) + 0.5)) / across,
      y: ((h - 14) * (Math.floor(i / across) + 0.5)) / down + 2,
      r,
    }));
  };
  const cone = () => all()[0];
  const x = () => cone().x + (cone().r * position.value()) / 100;
  const away = () => at(distance);
  let last = { x: 0, y: 0 };
  let grabbed = "";
  const down = (e: PointerEvent & { currentTarget: HTMLElement | SVGElement }) => {
    grabbed = (e.target as Element).closest(".tail") ? "tail" : "body";
    e.currentTarget.setPointerCapture(e.pointerId);
    last = { x: e.clientX, y: e.clientY };
  };
  const slide = (h: Hold, by: number) => {
    const span = h.range.max - h.range.min;
    if (h.range.log) h.set(clamp(h.value() * (h.range.max / h.range.min) ** by, h.range.min, h.range.max));
    else h.set(clamp(h.value() + span * by, h.range.min, h.range.max));
  };
  const move = (e: PointerEvent & { currentTarget: HTMLElement | SVGElement }) => {
    if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const [dx, dy] = [e.clientX - last.x, e.clientY - last.y];
    if (!dx && !dy) return;
    last = { x: e.clientX, y: e.clientY };
    if (grabbed === "tail") {
      grip(angle);
      slide(angle, (dx + dy) / 130);
    } else {
      grip({ ...position, also: distance });
      slide(position, dx / cone().r);
      slide(distance, dy / 170);
    }
  };
  const length = () => 46 + angle.value() * 0.95;
  return (
    <div class="grille" style={box(props.box)}>
      <For each={all()}>
        {(c) => (
          <i
            class="cone"
            style={{ left: `${c.x}px`, top: `${c.y}px`, width: `${c.r * 2}px`, height: `${c.r * 2}px` }}
          />
        )}
      </For>
      <i
        class="aim"
        style={{
          transform: `translate(${x()}px, ${cone().y}px) scale(${1 + away() * 1.4})`,
          opacity: 1 - away() * 0.5,
        }}
      />
      <svg
        class={`mic mic-${Math.round(kind.value())}`}
        viewBox="-30 -30 150 150"
        aria-hidden="true"
        style={{
          transform: `translate(${x() + away() * 10}px, ${cone().y + away() * 26}px) scale(${0.86 + away() * 0.5})`,
        }}
        onPointerDown={down}
        onPointerMove={move}
        onPointerUp={release}
        onPointerCancel={release}
      >
        <defs>
          <linearGradient id="mic-body" x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stop-color="var(--light)" />
            <stop offset="0.35" stop-color="var(--mid)" />
            <stop offset="1" stop-color="var(--dark)" />
          </linearGradient>
          <pattern id="mic-mesh" width="3" height="3" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <path d="M0 0H3M0 0V3" stroke="#0008" stroke-width="1" />
          </pattern>
        </defs>
        <g transform="rotate(48)">
          <rect class="tail" x={length() - 26} y="-24" width="50" height="48" fill="transparent" />
          <path class="cord" d={`M${length() - 4} 0q22 0 40 -14`} />
          <rect class="tail" x={length() - 12} y="-6" width="14" height="12" rx="2" fill="#17181a" />
          <rect x="6" y="-11" width={length() - 12} height="22" rx="7" fill="url(#mic-body)" />
          <rect class="ring" x="13" y="-13" width="4" height="26" rx="2" />
          <rect class="head" x="-14" y="-15" width="29" height="30" rx="14" fill="url(#mic-body)" />
          <rect class="head" x="-14" y="-15" width="29" height="30" rx="14" fill="url(#mic-mesh)" />
        </g>
      </svg>
      <div class="places">
        <For each={[position, distance, angle]}>
          {(h) => (
            <span {...dial({ hold: h, tap: () => setTyping(h) })} {...spoken(h)}>
              <small>{h.range.title}</small>
              {said(h)}
            </span>
          )}
        </For>
      </div>
    </div>
  );
}

const [stop, record, play, overdub, clear] = [0, 1, 2, 3, 4];
// What is on the tape is not told by the pedal: the app remembers the loops it has seen.
const loops = new Map<number, { since: number; length: number }>();

/** The button of the looper: record, play, overdub. */
export function Loop(props: { of: { x: number; y: number; r: number }; hold: Hold; id: number; half: boolean }) {
  const now = () => Math.round(props.hold.value());
  const [loop, setLoop] = createSignal(loops.get(props.id));
  const keep = (next?: { since: number; length: number }) => {
    next ? loops.set(props.id, next) : loops.delete(props.id);
    setLoop(next);
  };
  createEffect(
    on(now, (next, before) => {
      if (next === record) keep({ since: performance.now(), length: 0 });
      else if (next === clear) keep();
      else if (before === record) keep({ since: 0, length: (performance.now() - (loop()?.since ?? 0)) / 1000 });
      else if (next !== stop && !loop()) keep({ since: 0, length: 0 });
    }),
  );
  const next = () => (now() === record || now() === overdub ? play : now() === play ? overdub : loop() ? play : record);
  const state = () =>
    now() === record
      ? "Recording"
      : now() === play
        ? "Playing"
        : now() === overdub
          ? "Overdubbing"
          : loop()
            ? "Stopped"
            : "Empty";
  const verbs = ["Stop", "Record", "Play", "Overdub"];
  const round = () =>
    now() === record ? 60 : (loop()?.length || 60 / (rigState()?.tempo || 120)) * (props.half ? 2 : 1);
  const press = (to: number) => {
    navigator.vibrate?.(15);
    props.hold.set(to);
  };
  const side = (x: number) => ({ left: `${x}px`, top: `${props.of.y}px` });
  return (
    <>
      <button
        type="button"
        class={`loop at on-${now()}`}
        style={{ ...side(props.of.x), width: `${props.of.r * 2}px`, height: `${props.of.r * 2}px` }}
        aria-label={`${verbs[next()]}. ${state()}`}
        onPointerDown={() => press(next())}
        onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && press(next())}
      >
        <Show when={now() > stop && now() < clear}>
          <i class="hand" style={{ "animation-duration": `${round()}s` }} />
        </Show>
        <b>{verbs[next()]}</b>
        <small>{state()}</small>
      </button>
      <button
        type="button"
        class="loop-side at"
        style={side(props.of.x - props.of.r - 48)}
        onClick={() => press(now() === stop || now() === clear ? play : stop)}
      >
        {now() === stop || now() === clear ? "Play" : "Stop"}
      </button>
      <button
        type="button"
        class="loop-side at"
        style={side(props.of.x + props.of.r + 48)}
        onClick={() => press(clear)}
      >
        Clear
      </button>
    </>
  );
}
