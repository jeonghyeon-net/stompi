import { createEffect, createRoot, createSignal, on } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import type { Block } from "./gen/rig_pb";
import { act, format, position, type Range, rig, rigState, throttle, valueAt } from "./state";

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

/** Turns a block on or off at once, and back if the pedal does not. */
export async function flip({ id, on }: Block) {
  const show = (to: boolean) => setChain((block) => block.id === id, "on", to);
  knock(12);
  show(!on);
  if (!(await act(() => rig.switch({ id, on: !on })))) show(on);
}

/** Something that a hand can turn. */
export type Hold = { range: Range; value: () => number; set: (to: number) => void };

/** What is open to be set precisely, or chosen from a list. */
export const [asked, setAsked] = createSignal<Hold>();

export const limit = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));

/** How far something is turned, from 0 to 1. */
export const portion = (hold: Hold) => limit(position(hold.range, hold.value()), 0, 1);

/** Turns something by a part of its travel. */
export const move = (hold: Hold, by: number) => hold.set(valueAt(hold.range, portion(hold) + by));

/** Turns something by the smallest step that people hear and read. */
export function nudge({ range, value, set }: Hold, by: 1 | -1) {
  const span = range.log ? value() * 2 : range.max - range.min;
  const step = 10 ** Math.floor(Math.log10(span / 50));
  set(limit((Math.round(value() / step) + by) * step, range.min, range.max));
}

const notes: Record<string, string> = { ".": " dotted", t: " triplet" };
export const noteName = (choice: string) => choice.replace(/(\/\d+)([.t])$/, (_, note, ending) => note + notes[ending]);

/** A value as people read it, and its unit. */
export function describe(range: Range, value: number): [string, string] {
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
export function said(range: Range, value: number) {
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

type Touch = PointerEvent & { currentTarget: HTMLElement };

const travel = 220; // points of a drag that turn a knob all the way

/**
 * Makes an element a slider, or a knob: drag it, slowly for fine steps, or tap it to set it precisely. A slider
 * turns sideways, and a drag up or down scrolls the page. A knob turns up and to the right. A touch alone changes
 * nothing.
 */
export function slide(hold: Hold, round = false) {
  const range = hold.range;
  let last = { x: 0, y: 0, time: 0 };
  let place = 0;
  let first = 0;
  let speed = 0;
  let state: "" | "touched" | "turning" = "";
  const go = (to: number) => {
    place = limit(to, 0, 1);
    const before = hold.value();
    const next = valueAt(range, place);
    if (next === before) return;
    if ((before - range.defaultValue) * (next - range.defaultValue) < 0) knock(10);
    hold.set(next);
  };
  const down = (event: Touch) => {
    last = { x: event.clientX, y: event.clientY, time: event.timeStamp };
    state = "touched";
  };
  const drag = (event: Touch) => {
    if (!state) return;
    const across = event.clientX - last.x - (round ? event.clientY - last.y : 0);
    if (state === "touched") {
      if (!round && Math.abs(event.clientY - last.y) > 10) state = "";
      if (!state || Math.abs(across) < 6) return;
      state = "turning";
      event.currentTarget.setPointerCapture(event.pointerId);
      event.currentTarget.classList.add("held");
      place = portion(hold);
      first = hold.value();
      speed = 0;
    } else {
      speed += (Math.abs(across) / Math.max(1, event.timeStamp - last.time) - speed) * 0.4;
      go(place + (across * Math.min(1, 0.2 + speed * 4)) / (round ? travel : event.currentTarget.clientWidth));
    }
    last = { x: event.clientX, y: event.clientY, time: event.timeStamp };
  };
  const leave = (event: Touch) => {
    event.currentTarget.classList.remove("held");
    state = "";
  };
  const up = (event: Touch) => {
    if (state === "touched") setAsked(hold);
    leave(event);
  };
  // the page took the touch, to scroll
  const cancel = (event: Touch) => {
    if (state === "turning") hold.set(first);
    leave(event);
  };
  const key = (event: KeyboardEvent) => {
    const by: Record<string, number> = {
      ArrowUp: 0.01,
      ArrowRight: 0.01,
      ArrowDown: -0.01,
      ArrowLeft: -0.01,
      PageUp: 0.1,
      PageDown: -0.1,
      Home: -1,
      End: 1,
    };
    if (event.key === "Enter") setAsked(hold);
    else if (by[event.key]) go(portion(hold) + by[event.key]);
    else return;
    event.preventDefault();
  };
  return {
    role: "slider" as const,
    tabindex: 0,
    onPointerDown: down,
    onPointerMove: drag,
    onPointerUp: up,
    onPointerCancel: cancel,
    onKeyDown: key,
  };
}
