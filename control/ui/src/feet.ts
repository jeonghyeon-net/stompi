import type { MessageInitShape } from "@bufbuild/protobuf";
import { createEffect, createMemo, createRoot, createSignal, on, untrack } from "solid-js";
import { Target_Action as Action, type Binding, Control_Press, Mode, type TargetSchema } from "./gen/controllers_pb";
import { type Block, type Param, Reach } from "./gen/rig_pb";
import { eitherWay, heir, note } from "./history";
import { setTuning, tuning } from "./layers";
import { called } from "./look";
import { act, controllers, group, kind, presetName, rig, rigState, valueAt } from "./state";
import { chain, type Hold, value } from "./turn";

/** What the feet have before them. A pedal with an older program tells nothing of it: then all of this is hidden. */
export const stage = () => rigState()?.stage;
export const known = () => rigState()?.controls?.controllers ?? [];
/** An older pedal has no looper of its own. */
export const hasLooper = () => rigState()?.looper !== undefined;
/** Whether there is a controller: without one nobody has to read about switches. */
export const afoot = () => !!stage() && known().length > 0;
export const scenes = () => stage()?.scenes ?? [];
export const severalScenes = () => scenes().length > 1;
export const count = () => rigState()?.controls?.switches || 4;
export const mostScenes = 8;

/** Something that a foot does: see Target in proto/controllers.proto. */
export type Aim = { action: Action; block: number; knob: number; from: number; to: number; number: number };
export const aim = (action: Action, more: Partial<Aim> = {}): Aim => ({
  ...{ action, block: 0, knob: 0, from: 0, to: 0, number: 0 },
  ...more,
});
export type Deed = { targets: Aim[]; name: string; momentary: boolean; curve: number; smoothing: number };
export const deed = (targets: Aim[], more: Partial<Deed> = {}): Deed => ({
  ...{ targets, name: "", momentary: false, curve: 0, smoothing: 0 },
  ...more,
});
/** A switch or an expression pedal, by its place from the left. */
export type Slot = { pedal: boolean; number: number };
export const slotName = ({ pedal, number }: Slot) => `${pedal ? "Expression pedal" : "Switch"} ${number + 1}`;
const target = ({ pedal, number }: Slot) => aim(pedal ? Action.EXPRESSION : Action.SWITCH, { number });

/** Does what a foot would do. */
export const tread = (what: MessageInitShape<typeof TargetSchema>) => act(() => controllers.do(what));
export const setMode = (mode: Mode) => tread({ action: Action.SET_MODE, number: mode });
export const modes: [Mode, string][] = [
  [Mode.PRESET, "Presets"],
  [Mode.STOMP, "Stomps"],
  [Mode.SCENE, "Scenes"],
  [Mode.LOOPER, "Looper"],
];

/** What a foot does with its button, and how it is called. */
export const actions: Partial<Record<Action, [title: string, line: string, icon: string]>> = {
  [Action.VOLUME]: ["Volume", "Of everything", "sound"],
  [Action.TAP]: ["Tap tempo", "Press it in time", "timer"],
  [Action.TUNER]: ["Tuner", "Opens and closes it", "tuner"],
  [Action.BYPASS]: ["Bypass", "Only the clean sound passes", "bypass"],
  [Action.LOOP]: ["Looper", "One switch: records, plays, overdubs. Twice stops, held undoes", "looper"],
  [Action.LOOP_RECORD]: ["Record", "Records, then plays and layers", "microphone"],
  [Action.LOOP_PLAY]: ["Play", "Plays the loop, or stops it", "play"],
  [Action.LOOP_UNDO]: ["Undo", "Takes the last layer off, or puts it back", "undo"],
  [Action.LOOP_CLEAR]: ["Clear", "Empties the loop", "trash"],
  [Action.LOOP_ONCE]: ["Play once", "From the start to the end", "play"],
  [Action.LOOP_HALF]: ["Half speed", "Slower and lower, and back", "timer"],
  [Action.LOOP_REVERSE]: ["Backwards", "The loop, and back", "swap"],
  [Action.PREVIOUS]: ["Previous", "The bank, preset or scene before", "back"],
  [Action.NEXT]: ["Next", "The bank, preset or scene after", "next"],
  [Action.PREVIOUS_SCENE]: ["Previous scene", "", "back"],
  [Action.NEXT_SCENE]: ["Next scene", "", "next"],
  [Action.PREVIOUS_PRESET]: ["Previous preset", "", "back"],
  [Action.NEXT_PRESET]: ["Next preset", "", "next"],
  [Action.PREVIOUS_BANK]: ["Previous bank", "", "back"],
  [Action.NEXT_BANK]: ["Next bank", "", "next"],
  [Action.NEXT_MODE]: ["Next mode", "Presets, Stomps, Scenes, Looper", "switch"],
};

export const blockOf = ({ action, block }: Pick<Aim, "action" | "block">) =>
  action === Action.BLOCK || action === Action.KNOB ? chain.find(({ id }) => id === block) : undefined;
export const knobOf = (one: Pick<Aim, "action" | "block" | "knob">): Param | undefined =>
  one.action === Action.KNOB ? kind(blockOf(one)?.kind ?? "")?.params[one.knob] : undefined;

/** What a target is called, and what else there is to say about it. */
export function told(one: Aim): { title: string; line: string; icon: string; block?: Block } {
  const block = blockOf(one);
  if (one.action === Action.BLOCK || (one.action === Action.KNOB && !block))
    return { title: called(block) || "A block that is gone", line: block ? "On and off" : "", icon: "power", block };
  if (one.action === Action.KNOB)
    return { title: knobOf(one)?.title ?? "A knob that is gone", line: called(block), icon: "adjust", block };
  if (one.action === Action.CHOOSE_SCENE)
    return { title: scenes()[one.number] ?? `Scene ${one.number + 1}`, line: "Scene, and back", icon: "scene" };
  if (one.action === Action.LOAD_PRESET)
    return { title: presetName(one.number), line: `Preset ${one.number + 1}`, icon: "presets" };
  if (one.action === Action.SET_MODE) return { title: modes[one.number]?.[1] ?? "", line: "Mode", icon: "switch" };
  if (one.action === Action.SHOW_BANK) return { title: `Bank ${one.number + 1}`, line: "", icon: "presets" };
  const [title = "", line = "", icon = "switch"] = actions[one.action] ?? [];
  return { title, line, icon };
}

/** What a target is called: the block first, as on the gear. A wah under an expression pedal is just that. */
export function brief(one: Aim, pedal: boolean) {
  const { title, block } = told(one);
  if (one.action !== Action.KNOB || !block) return title;
  return pedal && knobOf(one)?.treadle ? called(block) : `${called(block)}: ${title}`;
}
/** What a switch or a pedal does, in one line. */
export const inShort = ({ pedal }: Slot, what?: Deed) =>
  [...new Set(what?.targets.map((one) => brief(one, pedal)))].join(", ") || "Nothing";

// always the same ones, so that no button is made anew under a finger
const slots = (pedal: boolean, length: number): Slot[] => Array.from({ length }, (_, number) => ({ pedal, number }));
export const [everySwitch, everyPedal] = [slots(false, 10), slots(true, 8)];
/** Groups that nobody steps on */
const fixed = ["amplifier", "cabinet", "equalizer", "utility"];

/** What this preset says about a switch, and what holds in all that say nothing. */
type Said = { here?: Deed; everywhere?: Deed };
const plain = (all: Binding[] | undefined, slot: Slot): Deed | undefined => {
  const mine = all?.find(({ slot: one }) => one?.action === target(slot).action && one.number === slot.number);
  if (!mine) return;
  const { name, momentary, curve, smoothing } = mine;
  const targets = mine.targets.map((one) => aim(one.action, { ...one }));
  return deed(
    targets.map(({ action, block, knob, from, to, number }) => ({ action, block, knob, from, to, number })),
    { name, momentary, curve, smoothing },
  );
};
const keyOf = ({ pedal, number }: Slot) => `${pedal} ${number}`;
/** Ahead of the pedal. Each is whole and never changed: the last one that the pedal has is compared with the next. */
const [ahead, setAhead] = createSignal<Record<string, Said | undefined>>({});
const hurry = (key: string, next?: Said) => setAhead({ ...ahead(), [key]: next });
const reported = (slot: Slot): Said => ({
  here: plain(rigState()?.bindings?.bindings, slot),
  everywhere: plain(rigState()?.controls?.bindings, slot),
});
export const said = (slot: Slot): Said => ahead()[keyOf(slot)] ?? reported(slot);

/**
 * The blocks that people step on, by their switches, where the pedal keeps them. One that has a switch of its own leaves
 * its place, and one whose switch does something else goes to the first that is free. As in rig/bindings.go.
 */
function seat(taken: (Deed | undefined)[]) {
  const own = taken
    .slice(0, count())
    .flatMap((what) => (what?.targets.length === 1 && what.targets[0].action === Action.BLOCK ? what.targets : []))
    .map(({ block }) => block);
  const steps = chain.filter(({ kind: name }) => !fixed.includes(group(kind(name)?.group ?? ""))).map(({ id }) => id);
  const kept = rigState()?.bindings?.blocks ?? [];
  // a pedal of before keeps none: there they follow the chain
  const blocks = (kept.length ? kept : steps).map((id) => (steps.includes(id) && !own.includes(id) ? id : undefined));
  const placed = everySwitch.map((_, place) => (taken[place] || place >= count() ? undefined : blocks[place]));
  const moved = blocks.filter((id) => id !== undefined && !placed.includes(id));
  return placed.map((id, place) => id ?? (taken[place] ? undefined : moved.shift()));
}
/** What the player gave the switches to do. */
const given = () => everySwitch.map((slot) => said(slot).here ?? said(slot).everywhere);
const stepped = createRoot(() => createMemo(() => seat(given())));
/** What one does without being told: a block that people step on, the wah or the volume. As in rig/bindings.go. */
function usual({ pedal, number }: Slot): Deed | undefined {
  if (!pedal) {
    const block = stepped()[number];
    return block === undefined ? undefined : deed([aim(Action.BLOCK, { block, to: 1 })]);
  }
  for (const block of number ? [] : chain) {
    const knob = kind(block.kind)?.params.findIndex((one, index) => one.treadle && !block.idle.includes(index)) ?? -1;
    const range = kind(block.kind)?.params[knob];
    if (range) return deed([aim(Action.KNOB, { block: block.id, knob, from: range.min, to: range.max })]);
  }
  return number < 2 ? deed([aim(Action.VOLUME, { to: 1 })]) : undefined;
}

export type Where = "here" | "everywhere" | "usual";
/** What a switch or a pedal does now, and who says so. */
export function doing(slot: Slot): { what?: Deed; where: Where } {
  const { here, everywhere } = said(slot);
  if (here) return { what: here, where: "here" };
  if (everywhere) return { what: everywhere, where: "everywhere" };
  return { what: usual(slot), where: "usual" };
}

const same = (one?: Deed, other?: Deed) => JSON.stringify(one) === JSON.stringify(other);
const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));
const sending = new Map<string, Promise<boolean>>();
/** Has the pedal know what a switch does, the newest at most some times a second. */
async function send(slot: Slot, before: Said) {
  const key = keyOf(slot);
  let has = before;
  for (let now = ahead()[key]; now && now !== has; now = ahead()[key]) {
    for (const everywhere of [true, false]) {
      const [next, last] = everywhere ? [now.everywhere, has.everywhere] : [now.here, has.here];
      const binding = { ...(next ?? deed([])), slot: target(slot) };
      if (same(next, last) || (await act(() => controllers.bind({ binding, everywhere })))) continue;
      hurry(key);
      return false;
    }
    has = now;
    await sleep(50);
  }
  // until the pedal tells the same
  setTimeout(() => ahead()[key] === has && hurry(key), 1000);
  return true;
}
function keep(slot: Slot, next: Said) {
  const key = keyOf(slot);
  const before = said(slot);
  hurry(key, next);
  const busy = sending.get(key);
  if (busy) return busy;
  const going = send(slot, before).finally(() => sending.delete(key));
  sending.set(key, going);
  return going;
}

/** Blocks that came back have other numbers, and some are gone. */
const heirs = (what?: Deed) => {
  if (!what) return;
  const targets = what.targets
    .map((one) => (one.block ? { ...one, block: heir(one.block) } : one))
    .filter((one) => !one.block || blockOf(one));
  return targets.length ? { ...what, targets } : undefined;
};
export const restore = (slot: Slot, { here, everywhere }: Said) => keep(slot, { here: heirs(here), everywhere });
let last: { key: string; time: number; next: Said } | undefined;
/** Changes what a switch or a pedal does. What a hand turns is one step for as long as it goes on. */
export function change(slot: Slot, next: Said, turned = "") {
  const key = turned && `${keyOf(slot)} ${turned}`;
  const time = performance.now();
  if (key && last?.key === key && time - last.time < 1000) Object.assign(last, { time, next });
  else {
    const before = said(slot);
    const step = { key, time, next };
    last = step;
    note(
      eitherWay(
        () => restore(slot, before),
        () => restore(slot, step.next),
      ),
    );
  }
  return keep(slot, next);
}

/** Whether something can be the same in every preset: blocks and knobs are only in this one. */
export const general = ({ targets }: Deed) =>
  targets.every(({ action }) => action !== Action.BLOCK && action !== Action.KNOB && action !== Action.CHOOSE_SCENE);
/** Has a switch do this, in this preset or where it was said before. */
export const have = (slot: Slot, what: Deed, turned = "") =>
  change(
    slot,
    doing(slot).where === "everywhere" && general(what)
      ? { ...said(slot), everywhere: what }
      : { ...said(slot), here: what },
    turned,
  );
export const mostTargets = 8;

/** What a switch can tell, once it was taught to the pedal: only one that says when the foot goes can be held. */
export const taught = (slot: Slot) =>
  rigState()?.controls?.controls.findLast(
    ({ target: one }) => one?.action === target(slot).action && one.number === slot.number,
  );
export const holds = (slot: Slot) => taught(slot)?.press === Control_Press.HOLDS;

/** The switches of the controller. */
export const switches = () => everySwitch.slice(0, count());
/** The first two expression pedals, and those that something was said about. */
export const pedals = () =>
  everyPedal.filter((slot) => slot.number < 2 || !!said(slot).here || !!said(slot).everywhere || !!taught(slot));

const title = (block: number) => called(blockOf({ action: Action.BLOCK, block }));
/** What the switches turn on and off: without being told, and all of it. */
function homes(all = given()) {
  const usual = seat(all).slice(0, count());
  const own = all
    .slice(0, count())
    .flatMap((what) => what?.targets.flatMap(({ action, block }) => (action === Action.BLOCK ? [block] : [])) ?? []);
  return { usual, blocks: new Set([...own, ...usual.filter((block) => block !== undefined)]) };
}
/** The blocks that have a switch before, and none after. */
const lost = (before: ReturnType<typeof homes>, after: ReturnType<typeof homes>) =>
  [...before.blocks].filter((block) => !after.blocks.has(block) && title(block));
/** Does something to a switch, and says which others do something else since: "Switch 3 is Spring now." */
export function reseat(slot: Slot, go: () => unknown) {
  const before = homes();
  go();
  const after = homes();
  return [
    ...switches().flatMap((other) => {
      const block = after.usual[other.number];
      if (block === undefined || block === before.usual[other.number] || (!slot.pedal && other === slot)) return [];
      return [`${slotName(other)} is ${title(block)} now.`];
    }),
    ...lost(before, after).map((block) => `${title(block)} has no switch now.`),
  ];
}
/** The blocks that would have no switch any more if this one did something else. */
export const bereft = ({ number }: Slot, what: Deed) =>
  lost(homes(), homes(given().with(number, what)))
    .map(title)
    .join(", ");

/** A block, or a knob of it, that somebody wants under the foot. */
export type Thing = { block: Block; knob?: number };
/** The switches and the pedals that the player put it on. */
export const under = ({ block, knob }: Thing) =>
  [...switches(), ...pedals()].filter((slot) => {
    const { what, where } = doing(slot);
    const mine = (one: Aim) =>
      one.block === block.id &&
      one.action === (knob === undefined ? Action.BLOCK : Action.KNOB) &&
      one.knob === (knob ?? 0);
    return where !== "usual" && what?.targets.some(mine);
  });
/** An echo that gives back more than about this much of itself never ends. */
const runaway = 90;
/** What a switch or a pedal does with it at first: a pedal the whole way, a switch between now and clearly more or less. */
export function first({ block, knob }: Thing, { pedal }: Slot): Aim {
  if (knob === undefined) return aim(Action.BLOCK, { block: block.id, to: 1 });
  const range = kind(block.kind)?.params[knob];
  if (!range) return aim(Action.KNOB, { block: block.id, knob });
  const now = value(block, knob);
  const { min, max, choices } = range;
  const far = () => {
    if (choices.length) return now + 1 > max ? min : now + 1;
    const [low, high] = [valueAt(range, 0.35), valueAt(range, 0.75)];
    return Math.abs(high - now) > Math.abs(low - now) ? high : low;
  };
  const echoes =
    ["delay", "reverb"].includes(kind(block.kind)?.group ?? "") &&
    range.unit === "%" &&
    /feedback|repeats/i.test(range.title);
  const most = echoes ? Math.min(max, runaway) : max;
  return aim(Action.KNOB, {
    block: block.id,
    knob,
    ...(pedal ? { from: min, to: most } : { from: now, to: Math.min(most, far()) }),
  });
}

const ranged = ({ block, parameter }: Hold) =>
  kind(chain.find(({ id }) => id === block)?.kind ?? "")?.params[parameter ?? -1];
/** Whether there is more to say about a knob than its value. Some take too long for a foot, and some no scene has. */
export function footed(hold: Hold) {
  const range = ranged(hold.exact ?? hold);
  return !!range && !range.heavy && !range.live && (afoot() || severalScenes());
}
export const thing = (hold: Hold): Thing | undefined => {
  const block = chain.find(({ id }) => id === hold.block);
  return block && { block, knob: hold.parameter };
};
/** Has a knob the same in all scenes, or with a value of its own in the one that plays. */
export const share = ({ block, parameter, value }: Hold, all: boolean) =>
  act(() => rig.set({ id: block, param: parameter, value: value(), reach: all ? Reach.ALL : Reach.ACTIVE }));

/** What is open about the feet: the controllers, the list of the switches, one of them, or what wants one. */
export const [wiring, setWiring] = createSignal(false);
export const [listing, setListing] = createSignal(false);
export const [binding, setBinding] = createSignal<Slot>();
export const [putting, setPutting] = createSignal<Thing>();
export function clearFeet() {
  setWiring(false);
  setListing(false);
  setBinding();
  setPutting();
}

/** The expression pedals that have moved. */
export const treads = () => stage()?.treads ?? [];
/** Whether one shall move the volume, and has yet to reach it: nothing gets silent by itself. */
export const waits = ({ pedal, number }: Slot) => pedal && treads().some((one) => one.number === number && one.waits);
/** Whether an expression pedal is there: one has moved, or somebody taught it. */
export const trod = () => treads().length > 0 || !!taught({ pedal: true, number: 0 });
/** What a block has for an expression pedal: which one moves it, or the choice that has it listen to one at all. */
export function treadle(block: Block) {
  const all = kind(block.kind)?.params ?? [];
  const place = all.findIndex((one) => one.treadle);
  if (place < 0) return;
  const { title } = all[place];
  const by = everyPedal.find((slot) =>
    doing(slot).what?.targets.some((one) => one.action === Action.KNOB && one.block === block.id && one.knob === place),
  );
  if (!block.idle.includes(place)) return { title, by };
  for (const [knob, { choices, min }] of all.entries()) {
    const at = choices.indexOf("pedal");
    if (at >= 0) return { title, by, choice: { knob, to: min + at, title: "Pedal" } };
  }
}

/** Leads from a block to its switch, or to all of them. */
export function toSwitch(block: Block) {
  const [slot] = under({ block });
  return {
    label: slot ? `On ${slotName(slot).toLowerCase()}` : "Put on a switch",
    icon: "switch",
    run: () => (slot ? setBinding(slot) : setPutting({ block })),
  };
}

/** A foot opens the tuner and closes it. Who closes it by hand ends it for the foot too. */
createRoot(() => {
  let byFoot = false;
  createEffect(
    on(
      () => !!stage()?.tuner,
      (on) => {
        if (on === byFoot) return;
        byFoot = on;
        setTuning(on);
      },
    ),
  );
  createEffect(
    on(
      tuning,
      (open) => {
        if (open || !byFoot) return;
        byFoot = false;
        if (untrack(stage)?.tuner) tread({ action: Action.TUNER, number: 2 });
      },
      { defer: true },
    ),
  );
});
