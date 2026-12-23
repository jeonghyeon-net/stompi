import { createSignal } from "solid-js";

/** What takes something back, or does it again. It tells false when the pedal refuses. */
type Go = () => unknown;
type Ways = { back: Go; again: Go };
/** Something that was done to the board, the way back, and the way there once more. */
export type Step = Partial<Ways> & {
  block?: number;
  parts: Set<number>;
  time: number;
  done?: Promise<boolean>; // whether the pedal did it, when that takes a moment
};
const [steps, setSteps] = createSignal<Step[]>([]);
const [taken, setTaken] = createSignal<Step[]>([]); // back, the last one at the end
const most = 100;
let board = 0; // how many there were

export const undoable = () => steps().length > 0;
export const repeatable = () => taken().length > 0;
export const lastStep = () => steps().at(-1);
/** Whether it can still be taken back. */
export const waits = (step: Step) => steps().includes(step);
/** Another board is there: what was done to the last one is over. */
export function forgetSteps() {
  board++;
  setSteps([]);
  setTaken([]);
}

let quiet = false;
/** Turns knobs as a part of a step, or to take one back: that is no step of its own. What a hand does later is one. */
export function quietly<Result>(go: () => Result) {
  const before = quiet;
  quiet = true;
  try {
    return go();
  } finally {
    quiet = before;
  }
}

function begin(ways: Partial<Ways>) {
  const step: Step = { ...ways, parts: new Set(), time: performance.now() };
  setSteps([...steps(), step].slice(-most));
  setTaken([]);
  return step;
}
export function note(back: Go, again: Go) {
  if (!quiet) return begin({ back, again });
}

/**
 * Does something that the pedal needs a moment for, and tells the ways back and there once it is done. It is a step from
 * the moment that the hand did it: whoever takes it back before it is done means this one, and it is done first.
 */
export function doing(go: () => Promise<Ways | false | undefined>): Step & { done: Promise<boolean> } {
  const redo = taken();
  const step = begin({});
  const done = go().then((ways) => {
    if (ways) Object.assign(step, ways);
    else if (waits(step)) {
      // the pedal refused: nothing was done
      if (lastStep() === step && !taken().length) setTaken(redo);
      setSteps(steps().filter((other) => other !== step));
    }
    return !!ways;
  });
  return Object.assign(step, { done });
}

const both = (one: Go, other: Go) => async () => {
  await one();
  await other();
};
/** A knob that turns is one step for as long as the hand is on it, and so are two that a finger turns at once. */
export function noteTurn(block: number, part: number, back: Go, again: Go) {
  if (quiet) return;
  const last = steps().at(-1);
  const time = performance.now();
  if (last?.back && last.again && last.block === block && time - last.time < (last.parts.has(part) ? 1000 : 250)) {
    last.time = time;
    if (last.parts.has(part)) return;
    last.parts.add(part);
    last.back = both(last.back, back);
    last.again = both(last.again, again);
    return;
  }
  Object.assign(begin({ back, again }), { block, parts: new Set([part]) });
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

let last: Promise<unknown> = Promise.resolve();
/** Goes back or there after all that was wanted before, and tells whether the pedal did. */
function go(step: Step, way: keyof Ways, refused: () => void) {
  const mine = board;
  const run = async () => {
    const done = (await step.done) ?? true;
    if (mine !== board) return;
    if (!done) return setTaken(taken().filter((other) => other !== step));
    if ((await quietly(() => step[way]?.())) === false && mine === board) refused();
  };
  last = last.then(run, run);
  return last;
}

/** Waits until all is taken back that was wanted so far. */
export const settled = () => last;

/** Takes the last step back, or this one. It stays when the pedal refuses. */
export async function stepBack(step = steps().at(-1)) {
  if (!step || !waits(step)) return;
  const at = steps().indexOf(step);
  setSteps(steps().toSpliced(at, 1));
  setTaken([...taken(), step]);
  await go(step, "back", () => {
    setTaken(taken().filter((other) => other !== step));
    setSteps(steps().toSpliced(at, 0, step));
  });
}

/** Does once more what was taken back last. */
export async function stepAgain() {
  const step = taken().at(-1);
  if (!step) return;
  const at = taken().length - 1;
  setTaken(taken().slice(0, -1));
  setSteps([...steps(), step]);
  await go(step, "again", () => {
    setSteps(steps().filter((other) => other !== step));
    setTaken(taken().toSpliced(at, 0, step));
  });
}
