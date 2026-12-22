import { createEffect, createRoot, createSignal, on, onCleanup } from "solid-js";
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
      for (const [key, time] of latest)
        if (performance.now() - time > 500) {
          latest.delete(key);
          senders.delete(key);
          setTurned(key, undefined);
        }
    }),
  ),
);

/** The pedal does not send the chain again when a knob turns, so the app keeps the value until it does. */
export const value = (block: Block, parameter: number) =>
  turned[`${block.id}:${parameter}`] ?? block.values[parameter] ?? 0;

export function turn(block: Block, parameter: number, to: number) {
  const id = block.id;
  const key = `${id}:${parameter}`;
  latest.set(key, performance.now());
  setTurned(key, to);
  if (!senders.has(key))
    senders.set(
      key,
      throttle((value) => rig.set({ id, param: parameter, value })),
    );
  senders.get(key)?.(to);
}

/** Something that a hand can turn, and what may turn with it. */
export type Hold = { range: Param; value: () => number; set: (to: number) => void; also?: Hold };

/** What the hand is on, for the large read-out. */
export const [held, setHeld] = createSignal<Hold>();
export const [typing, setTyping] = createSignal<Hold>();
export const [choosing, setChoosing] = createSignal<Hold>();

let letGo = 0;
export function grip(what: Hold) {
  clearTimeout(letGo);
  if (held()?.range !== what.range) setHeld(what);
}
export function release() {
  clearTimeout(letGo);
  letGo = setTimeout(() => setHeld(), 700);
}

export const limit = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));

/** How far something is turned, from 0 to 1. */
export const portion = (hold: Hold) => limit(position(hold.range, hold.value()), 0, 1);

/** Turns something by a part of its travel. */
export const move = (hold: Hold, by: number) => hold.set(valueAt(hold.range, position(hold.range, hold.value()) + by));

const notes: Record<string, string> = { ".": " dotted", t: " triplet" };
export const noteName = (choice: string) => choice.replace(/(\/\d+)([.t])$/, (_, note, ending) => note + notes[ending]);

/** A value as people read it, and its unit. */
export function describe(range: Param, value: number): [string, string] {
  if (range.choices.length) return [noteName(format(range, value)), ""];
  const size = Math.abs(value);
  const text = (digits: number, unit = range.unit, over = 1): [string, string] => {
    const number = (size / over).toFixed(digits);
    const sign = +number === 0 ? "" : value < 0 ? "−" : range.min < 0 && range.max > 0 ? "+" : "";
    return [sign + number, unit];
  };
  switch (range.unit) {
    case "Hz":
      return size >= 1000 ? text(size >= 10000 ? 1 : 2, "kHz", 1000) : text(size >= 100 ? 0 : size >= 10 ? 1 : 2);
    case "ms":
      return size >= 1000 ? text(2, "s", 1000) : text(size >= 10 ? 0 : 1);
    case "s":
    case "x":
    case "oct":
      return text(size >= 10 ? 1 : 2);
    case "dB":
    case "dBu":
      return text(1);
    case "":
      return text(range.log || range.max - range.min <= 10 ? 1 : 0);
  }
  return text(0);
}

/** The same in one piece. */
export function said(range: Param, value: number) {
  const [text, unit] = describe(range, value);
  return unit && !"%°".includes(unit) ? `${text} ${unit}` : text + unit;
}

export const spoken = (hold: Hold) => ({
  "aria-label": hold.range.title,
  "aria-valuemin": hold.range.min,
  "aria-valuemax": hold.range.max,
  "aria-valuenow": hold.value(),
  "aria-valuetext": said(hold.range, hold.value()),
});

/** A short knock in the hand, on the phones that can. */
export const knock = (length: number) => navigator.vibrate?.(length);

type Touch = PointerEvent & { currentTarget: Element };

/**
 * Makes an element a knob: drag up, or right, to turn it, slowly for fine steps. Nothing moves
 * until the finger has gone a little way, nor after it has rested, so a touch or a release does not turn it.
 */
export function dial(options: { hold: Hold; travel?: number; direct?: boolean; tap?: () => void }) {
  const { hold, travel = 210, direct } = options;
  const range = hold.range;
  const steps = range.choices.length - 1;
  let last = { x: 0, y: 0, time: 0 };
  let place = 0;
  let speed = 0;
  let free = false; // of the first few points
  let turning = false;
  let tapped = 0;

  const go = (to: number) => {
    place = limit(to, 0, 1);
    const before = hold.value();
    const next = steps > 0 ? range.min + Math.round(place * steps) : valueAt(range, place);
    if (next === before) return;
    if (steps > 0) knock(6);
    else if ((before - range.defaultValue) * (next - range.defaultValue) < 0) knock(10);
    hold.set(next);
  };
  const once = (to: number) => {
    grip(hold);
    go(to);
    release();
  };
  const reset = () => once(position(range, range.defaultValue));
  const down = (event: Touch) => {
    if (turning) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    last = { x: event.clientX, y: event.clientY, time: event.timeStamp };
    place = portion(hold);
    speed = 0;
    free = false;
  };
  const drag = (event: Touch) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const across = event.clientX - last.x;
    const up = last.y - event.clientY;
    const time = Math.max(1, event.timeStamp - last.time);
    const length = Math.hypot(across, up);
    if (time > 160) free = false;
    if (!free) {
      if (length < (turning ? 2 : 4)) return;
      free = turning = true;
      grip(hold);
    } else {
      speed += (length / time - speed) * 0.4;
      const pace = direct ? 1 : Math.min(1.3, 0.2 + speed * 2.6);
      go(place + ((up + (direct ? 0 : across)) * pace) / travel);
    }
    last = { x: event.clientX, y: event.clientY, time: event.timeStamp };
  };
  const end = (event: Touch) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    if (turning) {
      turning = false;
      tapped = 0;
      return release();
    }
    if (options.tap) return options.tap();
    if (event.timeStamp - tapped < 350) reset();
    tapped = event.timeStamp;
  };
  const cancel = () => {
    if (turning) release();
    turning = false;
  };
  onCleanup(cancel); // the block may go while a finger is on it
  const key = (event: KeyboardEvent) => {
    const step = steps > 0 ? 1 / steps : 0.01;
    const large = Math.max(step, 0.1);
    const by: Record<string, number> = {
      ArrowUp: step,
      ArrowRight: step,
      ArrowDown: -step,
      ArrowLeft: -step,
      PageUp: large,
      PageDown: -large,
      Home: -1,
      End: 1,
    };
    if (event.key === "Enter") options.tap ? options.tap() : setTyping(hold);
    else if (event.key === "Backspace") reset();
    else if (by[event.key]) once(portion(hold) + by[event.key]);
    else return;
    event.preventDefault();
  };
  return {
    role: "slider" as const,
    tabindex: 0,
    onPointerDown: down,
    onPointerMove: drag,
    onPointerUp: end,
    onPointerCancel: cancel,
    onKeyDown: key,
  };
}
