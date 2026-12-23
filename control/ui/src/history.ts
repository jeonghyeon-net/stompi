import { createSignal } from "solid-js";

/** What takes something back, or does it again. It tells false when the pedal refuses. */
type Go = () => unknown;
/** Something that was done to the board, the way back, and the way there once more. */
export type Step = { back: Go; again: Go; block?: number; parts: Set<number>; time: number };
const [steps, setSteps] = createSignal<Step[]>([]);
const [taken, setTaken] = createSignal<Step[]>([]); // back, the last one at the end
const most = 100;

export const undoable = () => steps().length > 0;
export const repeatable = () => taken().length > 0;
export const lastStep = () => steps().at(-1);
/** Whether it can still be taken back. */
export const waits = (step: Step) => steps().includes(step);
/** Another board is there: what was done to the last one is over. */
export function forgetSteps() {
  setSteps([]);
  setTaken([]);
}

let quiet = 0;
/** Does something that is a part of a step, or that takes one back: it is no step of its own. */
export async function quietly<Result>(go: () => Result | Promise<Result>) {
  quiet++;
  try {
    return await go();
  } finally {
    quiet--;
  }
}

export function note(back: Go, again: Go) {
  if (quiet) return;
  const step: Step = { back, again, parts: new Set(), time: performance.now() };
  setSteps([...steps(), step].slice(-most));
  setTaken([]);
  return step;
}

const both = (one: Go, other: Go) => () => {
  one();
  other();
};
/** A knob that turns is one step for as long as the hand is on it, and so are two that a finger turns at once. */
export function noteTurn(block: number, part: number, back: Go, again: Go) {
  if (quiet) return;
  const last = steps().at(-1);
  const time = performance.now();
  if (last?.block === block && time - last.time < (last.parts.has(part) ? 1000 : 250)) {
    last.time = time;
    if (last.parts.has(part)) return;
    last.parts.add(part);
    last.back = both(last.back, back);
    last.again = both(last.again, again);
    return;
  }
  const step = note(back, again);
  if (step) Object.assign(step, { block, parts: new Set([part]) });
}

const heirs = new Map<number, number>();
/** A block that comes back has another number: what was done to it before is meant for the new one. */
export const inherits = (block: number, heir: number) => void heirs.set(block, heir);
export function heir(block: number) {
  let now = block;
  for (let next = heirs.get(now); next !== undefined; next = heirs.get(now)) now = next;
  return now;
}

let busy = false;
/** Takes the last step back, or this one. It stays when the pedal refuses. */
export async function stepBack(step = steps().at(-1)) {
  if (busy || !step || !steps().includes(step)) return;
  busy = true;
  const at = steps().indexOf(step);
  setSteps(steps().filter((other) => other !== step));
  if ((await quietly(step.back)) === false) setSteps(steps().toSpliced(at, 0, step));
  else setTaken([...taken(), step]);
  busy = false;
}

/** Does once more what was taken back last. */
export async function stepAgain() {
  const step = taken().at(-1);
  if (busy || !step) return;
  busy = true;
  setTaken(taken().slice(0, -1));
  if ((await quietly(step.again)) === false) setTaken([...taken(), step]);
  else setSteps([...steps(), step]);
  busy = false;
}
