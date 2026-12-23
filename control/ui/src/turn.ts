import { createEffect, createRoot, createSignal, on, untrack } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import { Target_Action } from "./gen/controllers_pb";
import { type Block, type Param, Reach, type RigState } from "./gen/rig_pb";
import { busy, doing, eitherWay, forgetSteps, heir, note, noteTurn, touch, untouched, way } from "./history";
import {
  act,
  controllers,
  format,
  kind,
  position,
  type Range,
  renewed,
  rig,
  rigState,
  throttle,
  until,
  valueAt,
} from "./state";

/** The blocks now. A block stays the same object while it is in the chain, so only what changed is drawn again. */
export const [chain, setChain] = createStore<Block[]>([]);

const [turned, setTurned] = createStore<Record<string, number | undefined>>({});
const latest = new Map<string, number>(); // when the pedal got each that was turned
const senders = new Map<string, (value: number) => void>();

/** The pedal does not send the chain again when a knob turns, so the app keeps the value until it does. */
export const value = (block: Block, parameter: number) =>
  turned[`${block.id}:${parameter}`] ?? block.values[parameter] ?? 0;

/** What a foot plays, such as the switch of a looper, is no change of the board. */
const played = ({ kind: name }: Pick<Block, "kind">, parameter: number) => !!kind(name)?.params[parameter]?.live;

export function turn({ id }: { id: number }, parameter: number, to: number) {
  const key = `${id}:${parameter}`;
  const block = find(id);
  if (block && value(block, parameter) !== to && !played(block, parameter)) noteTurn(id, parameter);
  latest.set(key, Number.POSITIVE_INFINITY);
  setTurned(key, to);
  if (!senders.has(key))
    senders.set(
      key,
      throttle(send(id, parameter), () => setTurned(key, undefined)),
    );
  senders.get(key)?.(to);
}

/** Once the pedal has a value, it is the one to come back to when it refuses the next. */
const send = (id: number, param: number) => async (value: number) => {
  try {
    await rig.set({ id, param, value });
    setChain((block) => block.id === id, "values", param, value);
  } catch (problem) {
    if (find(id)) throw problem; // or the block just went
  } finally {
    touch();
    latest.set(`${id}:${param}`, performance.now());
  }
};

const find = (id: number) => chain.find((block) => block.id === id);

/** Goes to a scene, unless it plays. */
export async function visit(number: number) {
  const now = () => rigState()?.stage;
  if (!now() || now()?.scene === number) return true;
  if (!(await act(() => controllers.do({ action: Target_Action.CHOOSE_SCENE, number })))) return false;
  await until(rigState, () => now()?.scene === number);
  return true;
}

/** Turns a block on or off at once, and back if the pedal does not. */
export async function light(id: number, on: boolean) {
  const show = (to: boolean) => setChain((block) => block.id === id, "on", to);
  dark.delete(id);
  show(on);
  const done = await act(() => rig.switch({ id, on }));
  if (!done) show(!on);
  return done;
}
/** The same, by a hand. */
export function flip({ id, on }: Block) {
  knock(12);
  const go = () => light(id, !on);
  if (!busy()) return void doing(go);
  noteTurn(id, -1);
  go();
}

/** What a block is, whatever happens to it. */
export type Settled = Pick<Block, "id" | "kind" | "file" | "second" | "values" | "on">;
export const kept = (block: Block): Settled => {
  const { id, kind, file, second, on } = block;
  return { id, kind, file, second, on, values: block.values.map((_, index) => value(block, index)) };
};
/** Whether a knob is not at what it should be. The pedal keeps numbers with fewer digits. */
export const strays = (block: Block, index: number, to: number) =>
  !played(block, index) && Math.fround(value(block, index)) !== Math.fround(to);

/** Something that a hand can turn: of a block, or of the pedal. */
export type Hold = {
  range: Range;
  value: () => number;
  set: (to: number) => void;
  block?: number;
  parameter?: number; // its place among those of the block
  ends?: [string, string]; // what its smallest and its largest value mean
  step?: number;
  next?: (by: number) => void; // instead of a small part of its travel
  exact?: Hold; // what a tap opens, if that is another
  here?: boolean; // and not in the pedal
};

/** What a hand turned last on the board, and what it was at before. */
export const [handled, setHandled] = createSignal<{ hold: Hold; was: number }>();
/** A knob of a block, by the number of the block: it may be in a sheet when the block goes. */
export function knob(id: number, parameter: number, range: Range): Hold {
  const now = () => {
    const block = find(id);
    return block ? value(block, parameter) : range.defaultValue;
  };
  const hold: Hold = {
    range,
    block: id,
    parameter,
    value: now,
    set: (to) => {
      if (!find(id)) return;
      const was = now();
      turn({ id }, parameter, to);
      if (was !== to) setHandled({ hold, was });
    },
  };
  return hold;
}

/** Has only the scene that plays keep what a hand turned in all of them: the others are as they were. */
export function part({ block = 0, parameter = 0, value }: Hold, was: number) {
  const [now, place] = [value(), rigState()?.stage?.scene ?? 0];
  const set = async (...ways: [value: number, reach: Reach][]) => {
    if (!(await visit(place))) return false;
    const id = heir(block);
    const key = `${id}:${parameter}`;
    latest.set(key, performance.now());
    setTurned(key, now);
    for (const [value, reach] of ways)
      if (!(await act(() => rig.set({ id, param: parameter, value, reach })))) return false;
    return true;
  };
  const go = () => set([was, Reach.ALL], [now, Reach.ACTIVE]);
  doing(
    go,
    eitherWay(() => set([now, Reach.ALL]), go),
  );
}

/** Blocks that come back off: they are so from the start, although the pedal turns them off only a moment later. */
const dark = new Set<number>();
let coming: Set<number> | undefined;
/** Has the next new block show as one that is off, until the pedal says so. */
export async function darkly<Result>(go: () => Promise<Result>) {
  coming = new Set(chain.map(({ id }) => id));
  try {
    return await go();
  } finally {
    coming = undefined;
  }
}
function shown(block: Block) {
  if (coming && !coming.has(block.id)) dark.add(block.id);
  if (!block.on) dark.delete(block.id);
  return dark.has(block.id) ? { ...block, on: false } : block;
}

/** What is open to be set precisely, or chosen from a list. */
export const [asked, setAsked] = createSignal<Hold>();

/** Whether the board is not what it was. What an expression pedal moves is never the same for long. */
const changed = (was: Settled[]) =>
  was.length !== chain.length ||
  chain.some((block, place) => {
    const { id, on, file, second, values } = was[place];
    const moves = (index: number) =>
      kind(block.kind)?.params[index]?.treadle || trodden({ block: id, parameter: index });
    return (
      block.id !== id ||
      block.on !== on ||
      block.file !== file ||
      block.second !== second ||
      values.some((to, index) => strays(block, index, to) && !moves(index))
    );
  });

let last: RigState | undefined;
createRoot(() =>
  createEffect(
    on(rigState, (state) => {
      if (!state) return;
      const block = untrack(asked)?.block;
      const other = !!last && renewed(state, last);
      const [before, now] = [last?.stage, state.stage];
      if (other || (untouched() && before?.scenes.join() !== now?.scenes.join())) forgetSteps();
      const back = untouched() && !other && before?.scene === now?.scene && way();
      const was = chain.map(kept);
      if (other) {
        latest.clear();
        senders.clear();
        setTurned(reconcile({}));
        setChain([]);
        if (block !== undefined) setAsked();
      }
      last = state;
      setChain(reconcile(state.chain.map(shown), { key: "id" }));
      // what a foot or another phone did is a step too
      if (back && changed(was)) note(back);
      if (block !== undefined && !find(block)) setAsked();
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

export const limit = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));

/** How far something is turned, from 0 to 1. */
export const portion = (hold: Hold) => limit(position(hold.range, hold.value()), 0, 1);

/** Turns something by a part of its travel. */
export const move = (hold: Hold, by: number) =>
  hold.next ? hold.next(by) : hold.set(valueAt(hold.range, portion(hold) + by));

/** Turns something by the smallest step that people hear and read. */
export function nudge({ range, value, set, step }: Hold, by: 1 | -1) {
  const span = range.log ? value() * 2 : range.max - range.min;
  const size = step ?? 10 ** Math.floor(Math.log10(span / 50));
  set(limit((Math.round(value() / size) + by) * size, range.min, range.max));
}

const notes: Record<string, string> = { ".": " dotted", t: " triplet" };
export const noteName = (choice: string) =>
  choice === "led"
    ? "LED"
    : choice.replace(/^([A-G])#$/, "$1♯").replace(/(\/\d+)([.t])$/, (_, note, ending) => note + notes[ending]);

/** How long a note of the tempo is, in seconds: "1/8." has the dot of a dotted one. */
function lasting(note: string, tempo: number) {
  const [, above, below, ending] = note.match(/^(\d+)\/(\d+)([.t]?)$/) ?? [];
  return (240 / tempo) * (+above / +below) * (ending === "." ? 1.5 : ending === "t" ? 2 / 3 : 1);
}

/** What a time or a speed is when the tempo sets it by a note. */
function timed({ unit }: Range, note: string) {
  const time = lasting(note, rigState()?.tempo || 120);
  return unit === "ms" ? 1000 * time : unit === "s" ? time : 1 / time;
}

/** The parameter that sets this one by the tempo, right after it in the pedal, when it does so now. */
export function syncing({ idle }: Block, all: Param[], index: number) {
  const sync = index + 1;
  return idle.includes(index) && !idle.includes(sync) && all[sync]?.name.startsWith("sync") ? sync : undefined;
}

/** What a parameter is now, also when the tempo sets it. */
export function actual(block: Block, all: Param[], index: number) {
  const sync = syncing(block, all, index);
  return sync === undefined ? value(block, index) : timed(all[index], format(all[sync], value(block, sync)));
}

/** A time that the tempo sets: a hand turns it from note to note. */
export function stepping(hold: Hold, sync: Hold): Hold {
  const { range } = hold;
  const value = () => timed(range, format(sync.range, sync.value()));
  const notes = () =>
    sync.range.choices.flatMap((note, index) => {
      const to = timed(range, note);
      return to > 0 ? [{ at: position(range, to), index: sync.range.min + index }] : [];
    });
  const nearest = (to: number, among = notes()) => {
    if (!among.length) return;
    const best = among.reduce((best, next) => (Math.abs(next.at - to) < Math.abs(best.at - to) ? next : best));
    if (best.index !== Math.round(sync.value())) sync.set(best.index);
  };
  return {
    ...hold,
    value,
    set: (to) => nearest(position(range, to)),
    next: (by) => {
      const now = position(range, value());
      nearest(
        now,
        notes().filter(({ at }) => (at - now) * by > 1e-6),
      );
    },
    exact: sync,
  };
}

/** A value as people read it, and its unit. */
export function describe(range: Range, value: number): [string, string] {
  if (range.choices.length) {
    const choice = noteName(format(range, value));
    const [, number, unit] = choice.match(/^([\d.]+) ?(Hz|%)$/) ?? [choice, choice, ""];
    return [number, unit];
  }
  if ((range.offLeast && value <= range.min) || (range.offMost && value >= range.max)) return ["Off", ""];
  const size = +Math.abs(value).toPrecision(3); // for how many digits: 9.999 has as many as 10
  const text = (digits: number, unit = range.unit, over = 1): [string, string] => {
    const number = (Math.abs(value) / over).toFixed(digits);
    const sign = +number === 0 ? "" : value < 0 ? "−" : range.min < 0 && range.max > 0 ? "+" : "";
    return [sign + number, +number === 1 ? unit.replace(/(\w{3})s$/, "$1") : unit];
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
    case "Hz for A":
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

/** Whether each scene has a value of its own of a knob, and whether an expression pedal moves it. */
export const differs = ({ block, parameter }: Pick<Hold, "block" | "parameter">) =>
  !!rigState()?.stage?.knobs.some((one) => one.block === block && one.place === parameter);
const trodden = ({ block, parameter }: Pick<Hold, "block" | "parameter">) =>
  !!rigState()?.bindings?.bindings.some(
    ({ slot, targets }) =>
      slot?.action === Target_Action.EXPRESSION &&
      targets.some((one) => one.action === Target_Action.KNOB && one.block === block && one.knob === parameter),
  );
/** What a control tells of it: a small sign, see controls.css. */
export const signs = (hold: Hold) => {
  const one = hold.exact ?? hold;
  if (one.parameter === undefined) return {};
  return { "data-scenes": differs(one) || undefined, "data-pedal": trodden(one) || undefined };
};

export const spoken = (hold: Hold) => ({
  ...signs(hold),
  "aria-label": hold.range.title,
  "aria-valuemin": hold.range.min,
  "aria-valuemax": hold.range.max,
  "aria-valuenow": hold.value(),
  "aria-valuetext": said(hold.range, hold.value()),
});

/** A short knock in the hand, on the phones that can. */
export const knock = (length: number) => navigator.vibrate?.(length);

const steps: Record<string, number> = {
  ArrowUp: 0.01,
  ArrowRight: 0.01,
  ArrowDown: -0.01,
  ArrowLeft: -0.01,
  PageUp: 0.1,
  PageDown: -0.1,
  Home: -1,
  End: 1,
};
/** Turns something from a keyboard, and what lies across it with the arrows to the sides. */
export const keys =
  (hold: Hold, across = hold) =>
  (event: KeyboardEvent) => {
    const by = steps[event.key];
    if (event.key === "Enter") setAsked(hold.exact ?? hold);
    else if (by) move(/Left|Right/.test(event.key) ? across : hold, by);
    else return;
    event.preventDefault();
  };

let wheel: { over?: Element | null; time: number } = { time: 0 };
addEventListener(
  "wheel",
  ({ target, timeStamp }) => {
    const goes = timeStamp - wheel.time < 250; // it still belongs to what it began over
    wheel = {
      over: goes ? wheel.over : target instanceof Element ? target.closest("[role=slider]") : undefined,
      time: timeStamp,
    };
  },
  { capture: true, passive: true },
);
/** Whether something lies in what scrolls: there the wheel first of all does that. */
const scrolls = (inside: Element) => {
  const page = inside.closest("main, .sound, .sheet");
  return !!page && page.scrollHeight > page.clientHeight + 1;
};
/**
 * Turns something with the wheel of a mouse. One that began to scroll the page goes on to do that, and in a page that
 * scrolls, only what was chosen before turns.
 */
export function wheeling(hold: Hold) {
  let sum = 0;
  return {
    passive: false,
    handleEvent: (event: Event) => {
      if (!(event instanceof WheelEvent) || wheel.over !== event.currentTarget || event.ctrlKey) return;
      if (wheel.over !== document.activeElement && scrolls(wheel.over as Element)) return;
      event.preventDefault();
      const by = -(event.deltaY || event.deltaX) * (event.deltaMode ? 30 : 1); // up is more
      if (!hold.next) return move(hold, by / (event.shiftKey ? 20000 : 4000));
      sum += by;
      if (Math.abs(sum) < 60) return;
      hold.next(sum);
      sum = 0;
    },
  };
}

type Touch = PointerEvent & { currentTarget: HTMLElement };
/** Where a finger is in a field, in points of the screen, how large that is, and when, in milliseconds. */
export type Finger = { x: number; y: number; width: number; height: number; time: number };

/**
 * Lets a finger draw in a field that sets several values. It begins once the finger moves, so that nobody changes
 * a sound by touching it, but with the place that was touched: nothing of the way is lost. What the phone takes back
 * leaves the values as they were. With settle a tap counts too, and it has the last word when the finger lets go.
 * While one finger draws, others do nothing.
 */
export function draw(holds: () => Hold[], go: (finger: Finger, first: boolean) => void, settle?: () => void) {
  let start: Finger | undefined;
  let before: number[] | undefined;
  let drawing = 0;
  const other = (event: Touch) => event.pointerId !== drawing;
  const at = (event: Touch): Finger => {
    const { left, top, width, height } = event.currentTarget.getBoundingClientRect();
    return { x: event.clientX - left, y: event.clientY - top, width, height, time: event.timeStamp };
  };
  const begin = (event: Touch, from: Finger) => {
    event.currentTarget.setPointerCapture(event.pointerId);
    before = holds().map((hold) => hold.value());
    go(from, true);
  };
  const end = () => {
    start = undefined;
    before = undefined;
  };
  return {
    onPointerDown: (event: Touch) => {
      if (before) return;
      drawing = event.pointerId;
      start = at(event);
    },
    onPointerMove: (event: Touch) => {
      if (!start || other(event)) return;
      const finger = at(event);
      if (!before && Math.hypot(finger.x - start.x, finger.y - start.y) > 6) begin(event, start);
      if (before) go(finger, false);
    },
    onPointerUp: (event: Touch) => {
      if (other(event)) return;
      if (settle && start && !before) begin(event, start);
      if (before) settle?.();
      end();
    },
    onPointerCancel: (event: Touch) => {
      if (other(event)) return;
      before?.forEach((value, index) => void holds()[index].set(value));
      if (before) settle?.();
      end();
    },
  };
}

const travel = 220; // points of a drag that turn a knob all the way

/**
 * Makes an element a slider, or a knob: drag it, slowly for fine steps, or tap it to set it precisely. A slider
 * turns sideways, and a drag up or down scrolls the page. A knob turns up and to the right, but only sideways from
 * beside its drawing. A touch alone changes nothing. With a mouse the wheel turns it too, a click only chooses it, for
 * the wheel and the keys, and two clicks set it precisely: but one opens a list.
 */
export function slide(hold: Hold, round = false) {
  const range = hold.range;
  let last = { x: 0, y: 0, time: 0 };
  let place = 0;
  let first = 0;
  let speed = 0;
  let state: "" | "touched" | "turning" = "";
  let flat = !round;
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
    flat = !round || !(event.target as Element).closest("svg");
  };
  const drag = (event: Touch) => {
    if (!state) return;
    const across = event.clientX - last.x - (flat ? 0 : event.clientY - last.y);
    if (state === "touched") {
      if (flat && Math.abs(event.clientY - last.y) > 10) state = "";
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
    const lists = !!(hold.exact ?? hold).range.choices.length;
    if (state === "touched" && (event.pointerType !== "mouse" || lists)) setAsked(hold.exact ?? hold);
    leave(event);
  };
  // the page took the touch, to scroll
  const cancel = (event: Touch) => {
    if (state === "turning") hold.set(first);
    leave(event);
  };
  return {
    role: "slider" as const,
    tabindex: 0,
    onPointerDown: down,
    onPointerMove: drag,
    onPointerUp: up,
    onPointerCancel: cancel,
    onDblClick: () => setAsked(hold.exact ?? hold),
    onContextMenu: (event: MouseEvent) => {
      if (event.button === 2) setAsked(hold.exact ?? hold);
    },
    onKeyDown: keys(hold),
    "on:wheel": wheeling(hold),
  };
}
