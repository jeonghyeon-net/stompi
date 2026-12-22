import { createEffect, createRoot, createSignal, on } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import type { Block, Param } from "./gen/rig_pb";
import { format, position, rig, rigState, throttle, valueAt } from "./state";

/** The blocks now. A block stays the same object while it is in the chain, so only what changed is drawn again. */
export const [chain, setChain] = createStore<Block[]>([]);

const [turned, setTurned] = createStore<Record<string, number | undefined>>({});
const latest = new Map<string, number>(); // when each was turned
const senders = new Map<string, (value: number) => void>();

createRoot(() =>
  createEffect(
    on(rigState, (state) => {
      if (!state) return;
      setChain(reconcile(state.chain, { key: "id" }));
      // a value on its way to the pedal is newer than the state
      for (const [key, at] of latest)
        if (performance.now() - at > 500) {
          latest.delete(key);
          setTurned(key, undefined);
        }
    }),
  ),
);

/** The pedal does not send the chain again when a knob turns, so the app keeps the value until it does. */
export const value = (block: Block, param: number) => turned[`${block.id}:${param}`] ?? block.values[param] ?? 0;

export function turn(block: Block, param: number, to: number) {
  const id = block.id;
  const key = `${id}:${param}`;
  latest.set(key, performance.now());
  setTurned(key, to);
  if (!senders.has(key))
    senders.set(
      key,
      throttle((value) => rig.set({ id, param, value })),
    );
  senders.get(key)?.(to);
}

export type Hold = { range: Param; value: () => number; set: (to: number) => void; also?: Hold };

/** What the hand is on, for the large read-out. */
export const [held, setHeld] = createSignal<Hold>();
export const [typing, setTyping] = createSignal<Hold>();
export const [choosing, setChoosing] = createSignal<Hold>();

let letGo = 0;
export function hold(what: Hold) {
  clearTimeout(letGo);
  if (held()?.range !== what.range) setHeld(what);
}
export function release() {
  clearTimeout(letGo);
  letGo = setTimeout(() => setHeld(), 700);
}

const notes: Record<string, string> = { ".": " dotted", t: " triplet" };
export const noteName = (choice: string) => choice.replace(/(\/\d+)([.t])$/, (_, note, end) => note + notes[end]);

/** A value as people read it, and its unit. */
export function show(p: Param, value: number): [string, string] {
  if (p.choices.length) return [noteName(format(p, value)), ""];
  const size = Math.abs(value);
  const text = (digits: number, by = 1) => {
    const number = (size / by).toFixed(digits);
    const sign = +number === 0 ? "" : value < 0 ? "−" : p.min < 0 && p.max > 0 ? "+" : "";
    return sign + number;
  };
  switch (p.unit) {
    case "Hz":
      return size >= 1000
        ? [text(size >= 10000 ? 1 : 2, 1000), "kHz"]
        : [text(size >= 100 ? 0 : size >= 10 ? 1 : 2), "Hz"];
    case "ms":
      return size >= 1000 ? [text(2, 1000), "s"] : [text(size >= 10 ? 0 : 1), "ms"];
    case "s":
    case "x":
    case "oct":
      return [text(size >= 10 ? 1 : 2), p.unit];
    case "dB":
    case "dBu":
      return [text(1), p.unit];
    case "":
      return [text(p.log || p.max - p.min <= 10 ? 1 : 0), ""];
  }
  return [text(0), p.unit];
}

/** The same in one piece. */
export const said = (h: Hold) => {
  const [text, unit] = show(h.range, h.value());
  return unit && !"%°".includes(unit) ? `${text} ${unit}` : text + unit;
};

const buzz = (ms: number) => navigator.vibrate?.(ms);

/**
 * Makes an element a knob: drag up, or right, to turn it, slowly for fine steps. Nothing moves
 * until the finger has gone a little way, nor after it has rested, so a touch or a release does not turn it.
 */
export function dial(o: { hold: Hold; travel?: number; still?: boolean; tap?: () => void }) {
  const range = () => o.hold.range;
  const steps = () => range().choices.length - 1;
  const at = () => Math.min(1, Math.max(0, position(range(), o.hold.value())));
  let last = { x: 0, y: 0, t: 0 };
  let raw = 0;
  let speed = 0;
  let free = false; // of the first few points
  let turning = false;
  let tapped = 0;

  const go = (to: number) => {
    raw = Math.min(1, Math.max(0, to));
    const before = o.hold.value();
    const next = steps() > 0 ? range().min + Math.round(raw * steps()) : valueAt(range(), raw);
    if (next === before) return;
    const home = range().defaultValue;
    if (steps() > 0) buzz(6);
    else if ((before - home) * (next - home) < 0 || next === home) buzz(10);
    o.hold.set(next);
  };
  const reset = () => {
    hold(o.hold);
    go(position(range(), range().defaultValue));
    release();
  };
  const down = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    if (!e.isPrimary && turning) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    last = { x: e.clientX, y: e.clientY, t: e.timeStamp };
    raw = at();
    speed = 0;
    free = turning = false;
  };
  const move = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const [dx, dy, dt] = [e.clientX - last.x, last.y - e.clientY, Math.max(1, e.timeStamp - last.t)];
    if (dt > 160) free = false;
    if (!free) {
      if (Math.hypot(dx, dy) < (turning ? 2 : 4)) return;
      free = turning = true;
      hold(o.hold);
    } else {
      speed += (Math.hypot(dx, dy) / dt - speed) * 0.4;
      const pace = o.still ? 1 : Math.min(1.3, 0.2 + speed * 2.6);
      go(raw + ((dy + (o.still ? 0 : dx)) * pace) / (o.travel ?? 210));
    }
    last = { x: e.clientX, y: e.clientY, t: e.timeStamp };
  };
  const up = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
    if (turning) {
      tapped = 0;
      return release();
    }
    if (o.tap) return o.tap();
    if (e.timeStamp - tapped < 350) reset();
    tapped = e.timeStamp;
  };
  const key = (e: KeyboardEvent) => {
    const step = steps() > 0 ? 1 / steps() : 0.01;
    const by: Record<string, number> = {
      ArrowUp: step,
      ArrowRight: step,
      ArrowDown: -step,
      ArrowLeft: -step,
      PageUp: Math.max(step, 0.1),
      PageDown: -Math.max(step, 0.1),
      Home: -1,
      End: 1,
    };
    if (e.key === "Enter" && o.tap) o.tap();
    else if (e.key === "Enter") setTyping(o.hold);
    else if (e.key === "Backspace") reset();
    else if (by[e.key]) {
      hold(o.hold);
      go(at() + by[e.key]);
      release();
    } else return;
    e.preventDefault();
  };
  return {
    role: "slider" as const,
    tabindex: 0,
    onPointerDown: down,
    onPointerMove: move,
    onPointerUp: up,
    onPointerCancel: () => turning && release(),
    onKeyDown: key,
  };
}

export const at = (h: Hold) => Math.min(1, Math.max(0, position(h.range, h.value())));

export const spoken = (h: Hold) => ({
  "aria-label": h.range.title,
  "aria-valuemin": h.range.min,
  "aria-valuemax": h.range.max,
  "aria-valuenow": h.value(),
  "aria-valuetext": said(h),
});
