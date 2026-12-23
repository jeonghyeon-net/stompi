import { createSignal } from "solid-js";

export const over = Symbol("over");
/**
 * A way back: it goes there, and returns the way to where it was. It returns nothing when the pedal refuses, and over
 * when there is no such way any more.
 */
export type Step = () => Promise<Step | typeof over | undefined>;
const [steps, setSteps] = createSignal<Step[]>([]);
const [taken, setTaken] = createSignal<Step[]>([]); // back, the last one at the end
const [waiting, setWaiting] = createSignal(0); // how much the pedal has still to do
const most = 100;
let board = 0; // how many there were

export const busy = () => waiting() > 0;
let touched = 0; // when a hand did something last, or the pedal did what it wanted
export const touch = () => {
  touched = performance.now();
};
/** Whether nothing was done here for a moment: what the pedal tells soon after that may still be about it. */
export const untouched = () => !busy() && performance.now() - touched > 1000;
export const undoable = () => steps().length > 0 || busy();
export const repeatable = () => taken().length > 0 && !busy();
export const lastStep = () => steps().at(-1);
/** Another board is there: what was done to the last one is over, and what still waits is not done to this one. */
export function forgetSteps() {
  board++;
  turning = undefined;
  setSteps([]);
  setTaken([]);
  heirs.clear();
}

let here!: () => Step;
export const way = () => here();
/** Tells what leads back to the board as it is now, whatever is done to it. */
export const remember = (way: () => Step) => {
  here = way;
};

/** A step whose ways are both known. They tell false when the pedal refuses. */
export const eitherWay =
  (back: () => unknown, again: () => unknown): Step =>
  async () => {
    const went = await back();
    if (went === over) return over;
    return went === false ? undefined : eitherWay(again, back);
  };

let quiet = false;
/** Turns knobs without a step: what is only tried out. */
export function quietly<Result>(go: () => Result) {
  const before = quiet;
  quiet = true;
  try {
    return go();
  } finally {
    quiet = before;
  }
}

/** Something is about to be done, or was: this is the way back. */
export function note(step = here()) {
  setSteps([...steps(), step].slice(-most));
  setTaken([]);
  return step;
}

let last: Promise<unknown> = Promise.resolve();
/** One thing after the other: each begins with the board that the one before it left. */
function inTurn<Result>(go: () => Promise<Result>) {
  const mine = board;
  setWaiting(waiting() + 1);
  const gone = last
    .then(() => (mine === board ? go() : undefined))
    .finally(() => {
      touch();
      setWaiting(waiting() - 1);
    });
  last = gone.catch(() => {});
  return gone;
}

/**
 * Has the pedal do something, and returns the step that it was if it did. What a hand turns meanwhile belongs to it.
 * Whoever takes it back before it is done means this one.
 */
export const doing = (go: () => Promise<unknown>, way?: Step) =>
  inTurn(async () => {
    const mine = board;
    const step = way ?? here();
    turning = undefined;
    const done = await go();
    if (mine !== board || !(done || turning)) return;
    if (turning) Object.assign(turning, { step });
    note(step);
    return done ? step : undefined;
  });

type Turning = { step?: Step; block: number; parts: Set<number>; time: number };
let turning: Turning | undefined;
/** A knob that turns is one step for as long as the hand is on it, and so are two that a finger turns at once. */
export function noteTurn(block: number, part: number) {
  touch();
  if (quiet) return;
  const time = performance.now();
  const goes =
    turning?.block === block &&
    turning.step === (busy() ? undefined : lastStep()) &&
    time - turning.time < (turning.parts.has(part) ? 1000 : 250);
  if (!goes) turning = { step: busy() ? undefined : note(), block, parts: new Set(), time };
  if (!turning) return;
  turning.time = time;
  turning.parts.add(part);
}

const heirs = new Map<number, number>();
/** A block that comes back may have another number: what was done to it before is meant for the new one. */
export function inherits(block: number, next: number) {
  const now = heir(block);
  heirs.delete(next); // it may be one that was there before
  if (now !== next) heirs.set(now, next);
}
export function heir(block: number) {
  let now = block;
  for (let next = heirs.get(now); next !== undefined; next = heirs.get(now)) now = next;
  return now;
}

/** Goes the last way, and keeps the one that leads here again. It stays when the pedal refuses. */
const travel = (from: typeof steps, setFrom: typeof setSteps, setTo: typeof setSteps) =>
  inTurn(async () => {
    const mine = board;
    for (let step = from().at(-1); step; step = from().at(-1)) {
      const now = step;
      const other = await now();
      if (mine !== board || !other) return;
      setFrom((all) => all.filter((one) => one !== now));
      if (other === over) continue;
      setTo((all) => [...all, other]);
      break;
    }
    turning = undefined;
  });
/** Takes back what was done last. */
export const stepBack = () => travel(steps, setSteps, setTaken);
/** Does once more what was taken back last. */
export const stepAgain = () => travel(taken, setTaken, setSteps);
