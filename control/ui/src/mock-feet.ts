/**
 * The scenes, the switches and the pedals of the stand-in, as the firmware has them in rig/scenes.go,
 * presses.go and bindings.go. Long presses are left out, and what the pedal checks: see mock-states.ts for how to press.
 */
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError, type ServiceImpl } from "@connectrpc/connect";
import {
  Target_Action as Action,
  type Binding,
  type BindingSchema,
  type Control,
  Control_Press,
  Controller_Input,
  ControllerSchema,
  type Controllers,
  Learning_Step,
  Mode,
  type Target,
  type TargetSchema,
} from "./gen/controllers_pb";
import { Reach } from "./gen/rig_pb";
import kinds from "./mock-kinds.json";
import type { standInLooper } from "./mock-looper";
import { mode, sleep, states } from "./mock-states";

type Looper = ReturnType<typeof standInLooper>;
type Tape = { seconds: number; layered: boolean; undone: boolean };
type Block = { id: number; kind: string; on: boolean; values: number[]; loop?: Tape };
type Move = MessageInitShape<typeof TargetSchema> & { action: Action };
type Bound = MessageInitShape<typeof BindingSchema> & { slot: Move; targets: Move[] };
type Pedal = {
  rig: { chain: Block[]; preset: number; changed: boolean };
  presets: string[];
  load: (place: number) => unknown;
  tap: () => void;
  bypass: (on?: boolean) => boolean;
  wake: () => Record<string, never>;
  looper: Looper;
};
type Knob = {
  name: string;
  title: string;
  min: number;
  max: number;
  live?: boolean;
  heavy?: boolean;
  treadle?: boolean;
};

const refuse = (text: string) => new ConnectError(text, Code.FailedPrecondition);
const about = (block?: Block) => kinds.find((kind) => kind.name === block?.kind);
const knobs = (block?: Block) => (about(block)?.params ?? []) as Knob[];
/** A wah only listens to a pedal in the mode for one. */
const listens = (block: Block) => block.kind !== "wah" || block.values[0] === 2;
const names: Partial<Record<Action, string>> = {
  [Action.VOLUME]: "Volume",
  [Action.TAP]: "Tap tempo",
  [Action.TUNER]: "Tuner",
  [Action.BYPASS]: "Bypass",
  [Action.LOOP_RECORD]: "Record",
  [Action.LOOP_PLAY]: "Play",
  [Action.LOOP_CLEAR]: "Clear",
  [Action.LOOP_UNDO]: "Undo",
  [Action.LOOP]: "Looper",
  [Action.LOOP_ONCE]: "Once",
  [Action.LOOP_HALF]: "Half speed",
  [Action.LOOP_REVERSE]: "Reverse",
  [Action.PREVIOUS]: "Previous",
  [Action.NEXT]: "Next",
  [Action.PREVIOUS_SCENE]: "Previous scene",
  [Action.NEXT_SCENE]: "Next scene",
  [Action.PREVIOUS_PRESET]: "Previous preset",
  [Action.NEXT_PRESET]: "Next preset",
  [Action.PREVIOUS_BANK]: "Previous bank",
  [Action.NEXT_BANK]: "Next bank",
  [Action.NEXT_MODE]: "Next mode",
};

/** What the looper does for a target, by its number. */
const loops: Partial<Record<Action, Parameters<Looper["does"]>[0][]>> = {
  [Action.LOOP]: ["one"],
  [Action.LOOP_RECORD]: ["record"],
  [Action.LOOP_PLAY]: ["play", "stop"],
  [Action.LOOP_CLEAR]: ["clear"],
  [Action.LOOP_UNDO]: ["undone", "undo", "redo"],
  [Action.LOOP_ONCE]: ["once"],
  [Action.LOOP_HALF]: ["half"],
  [Action.LOOP_REVERSE]: ["reverse"],
};

let since = 0;
/** What the switch of a looper makes of its tape. */
export function tape(looper: Block, to: number) {
  const [record, overdub, clear, undo] = [1, 3, 4, 5];
  const seconds = looper.values[0] === record ? (Date.now() - since) / 1000 : (looper.loop?.seconds ?? 0);
  looper.values[0] = to === overdub && !seconds ? record : to;
  if (looper.values[0] === record) since = Date.now();
  looper.loop = {
    seconds: to === record || to === clear ? 0 : seconds,
    layered: to === overdub ? seconds > 0 : seconds > 0 && !!looper.loop?.layered,
    undone: to === undo,
  };
}

export function standInFeet({ rig, presets, load, tap, bypass, wake, looper }: Pedal) {
  const small = create(ControllerSchema, {
    id: "C4:00:00:00:00:01",
    name: "Four switches",
    input: Controller_Input.BLUETOOTH,
    connected: true,
  });
  const cable = create(ControllerSchema, {
    id: "input",
    name: "MIDI input",
    input: Controller_Input.DIN,
    connected: true,
  });
  let controllers = mode("barefoot") ? [] : mode("feet") ? [small, cable] : [small];
  let settings = { switches: mode("feet") ? 10 : 0, channel: 0, hold: false, controls: [] as Control[] };
  let everywhere: Bound[] = [];
  let playing: Mode = mode("stomp")
    ? Mode.STOMP
    : mode("scene")
      ? Mode.SCENE
      : mode("looper")
        ? Mode.LOOPER
        : Mode.PRESET;
  let bank = 0;
  let tuner = false;
  let volume = mode("silent") ? 0 : 1;
  /** What moved the volume last: an expression pedal by its number, or a switch. */
  let mover: number | "switch" | undefined = mode("silent") ? 1 : undefined;
  let scene = 0;
  let previous = 0;
  let scenes: { name: string; off: number[]; values: number[] }[] = [];
  let differ: { block: number; place: number }[] = [];
  let bindings: Bound[] = [];
  /** The blocks by their places among the switches, and the chain that they were given for. */
  let seats: number[] = [];
  let seated: number[] = [];
  /** The scenes that were deleted, with the knobs that their values are of. */
  let gone: { scene: (typeof scenes)[number]; differ: typeof differ }[] = [];
  const held = new Map<number, { binding?: Bound; chosen: number }>();
  /** How often a scene was chosen. */
  let chosen = 0;
  /** What a foot pressed last, and how often one did. */
  let [pressed, presses]: [Move | undefined, number] = [undefined, 0];
  /** Where the expression pedals are that moved, whether the foot has left the heel, and whether they moved something. */
  const treads = new Map<number, { position: number; lifted: boolean; used: boolean }>();
  /** The values that the app gave to the knobs that a foot moved since, for those that are the same in all scenes. */
  let edited: { block: number; place: number; value: number }[] = [];

  const ofBlock = (action: Action) => action === Action.BLOCK || action === Action.KNOB;
  const count = () => settings.switches || 4;
  const find = (id = 0) => rig.chain.find((block) => block.id === id);
  const of = (kind: string) => rig.chain.find((block) => block.kind === kind);
  const place = (block: Block | undefined, name: string) => knobs(block).findIndex((knob) => knob.name === name);
  const off = () => rig.chain.filter((block) => !standing(block).on).map((block) => block.id);

  /** What a preset has for the feet: the third one has the most. */
  function unpack(at: number) {
    [edited, gone] = [[], []];
    seated = rig.chain.map(({ id }) => id);
    seats = seated.filter(isStepped);
    for (const one of held.values())
      if (one.binding) {
        const targets: Move[] = one.binding.targets;
        const kept = targets.filter(({ action }) => !ofBlock(action) && action !== Action.CHOOSE_SCENE);
        one.binding = { slot: one.binding.slot, momentary: one.binding.momentary, targets: kept };
      }
    [scene, previous, differ, bindings, bank] = [0, 0, [], [], Math.max(0, Math.floor(at / count()))];
    scenes = [{ name: "Scene 1", off: off(), values: [] }];
    const [drive, amp, echo] = [of("overdrive"), of("crunch"), of("tape")];
    if (!drive || !amp || !echo) return;
    const [gain, mix] = [place(amp, "gain"), place(echo, "mix")];
    differ = [
      { block: amp.id, place: gain },
      { block: echo.id, place: mix },
    ];
    const usual = [amp.values[gain], echo.values[mix]];
    scenes = [
      { name: "Verse", off: off(), values: usual },
      { name: "Chorus", off: off().filter((id) => id !== drive.id), values: [80, 20] },
      { name: "Solo", off: [], values: [88, 42] },
    ];
    if (mode("feet"))
      for (const name of ["Bridge", "Breakdown before the last chorus", "Clean", "Swell", "Ending"])
        scenes.push({ name, off: [drive.id], values: usual });
    bindings = [
      {
        slot: { action: Action.SWITCH, number: 0 },
        name: "Lead",
        targets: [
          { action: Action.BLOCK, block: drive.id, from: 0, to: 1 },
          { action: Action.KNOB, block: echo.id, knob: mix, from: 20, to: 45 },
        ],
      },
      { slot: { action: Action.SWITCH, number: 3 }, targets: [{ action: Action.TAP }] },
      {
        slot: { action: Action.EXPRESSION, number: 0 },
        curve: 1,
        targets: [{ action: Action.KNOB, block: echo.id, knob: mix, from: 0, to: 60 }],
      },
    ];
    if (mode("feet"))
      bindings.push(
        {
          slot: { action: Action.SWITCH, number: 4 },
          momentary: true,
          targets: [{ action: Action.BLOCK, block: echo.id, from: 0, to: 1 }],
        },
        { slot: { action: Action.SWITCH, number: 5 }, targets: [{ action: Action.CHOOSE_SCENE, number: 2 }] },
        { slot: { action: Action.SWITCH, number: 6 }, targets: [{ action: Action.TUNER }] },
        { slot: { action: Action.SWITCH, number: 7 }, targets: [{ action: Action.BYPASS }] },
        { slot: { action: Action.EXPRESSION, number: 1 }, targets: [{ action: Action.VOLUME, from: 0, to: 1 }] },
      );
  }

  /** What the board has for the feet, and the way back to it. */
  function leave() {
    const was = { scene, scenes, differ, previous, bindings, seats, seated, gone, edited };
    const chain = rig.chain.map(standing);
    return () => {
      ({ scene, scenes, differ, previous, bindings, seats, seated, gone, edited } = was);
      for (const [place, block] of rig.chain.entries()) Object.assign(block, chain[place]);
      hold();
    };
  }

  const isStepped = (id: number) => {
    const block = find(id);
    return !!block && !/^(amplifier|cabinet|equalizer|utility)$/.test(about(block)?.group ?? "");
  };
  /** Which block each switch has without a binding, and which switches have one. */
  const steppedOn = () => {
    const bound = [...bindings, ...everywhere].filter(({ slot }) => slot.action === Action.SWITCH);
    const taken = new Set(bound.map(({ slot }) => slot.number ?? 0));
    const own = bound
      .filter(({ slot, targets }) => (slot.number ?? 0) < count() && targets.length === 1)
      .flatMap(({ targets: [one] }) => (one.action === Action.BLOCK ? [one.block] : []));
    const blocks = seats.map((id) => (isStepped(id) && !own.includes(id) ? id : undefined));
    const usual = Array.from({ length: 10 }, (_, place) =>
      place < count() && !taken.has(place) ? blocks[place] : undefined,
    );
    const moved = blocks.filter((id) => id !== undefined && !usual.includes(id));
    for (const place of usual.keys()) if (usual[place] === undefined && !taken.has(place)) usual[place] = moved.shift();
    return { usual, taken };
  };
  /** A new block has the place of the one that it replaces, or the first switch with nothing to do. */
  function seat() {
    const now = rig.chain.map(({ id }) => id);
    for (const [index, id] of now.entries()) {
      const place = seats.indexOf(seated[index]);
      if (now.length === seated.length && place >= 0 && !seats.includes(id) && !now.includes(seated[index]))
        seats[place] = id;
    }
    for (const id of now) {
      if (!isStepped(id) || seats.includes(id)) continue;
      const { usual, taken } = steppedOn();
      let place = 0;
      while (isStepped(seats[place] ?? -1) || taken.has(place) || usual[place] !== undefined) place++;
      while (seats.length < place) seats.push(-1);
      seats[place] = id;
    }
    seated = now;
  }
  const treadle = (number: number): Move | undefined => {
    for (const block of number === 0 ? rig.chain : []) {
      const at = knobs(block).findIndex((knob) => knob.treadle && listens(block));
      const { min, max } = knobs(block)[at] ?? {};
      if (at >= 0) return { action: Action.KNOB, block: block.id, knob: at, from: min, to: max };
    }
    return number < 2 ? { action: Action.VOLUME, from: 0, to: 1 } : undefined;
  };
  function bound(action: Action, number: number): Bound | undefined {
    const mine = ({ slot }: Bound) => slot.action === action && (slot.number ?? 0) === number;
    const block = action === Action.SWITCH ? steppedOn().usual[number] : undefined;
    const usual =
      action === Action.SWITCH
        ? block !== undefined && { action: Action.BLOCK, block, from: 0, to: 1 }
        : treadle(number);
    return (
      bindings.find(mine) ??
      everywhere.find(mine) ??
      (usual ? { slot: { action, number }, name: "", targets: [usual] } : undefined)
    );
  }
  function does(number: number): Bound | undefined {
    const slot = { action: Action.SWITCH, number };
    const at = bank * count() + number;
    if (playing === Mode.STOMP) return bound(Action.SWITCH, number);
    if (playing === Mode.SCENE) return scenes[number] && { slot, targets: [{ action: Action.CHOOSE_SCENE, number }] };
    if (playing === Mode.LOOPER) {
      const last = count() - 1;
      const all = [Action.LOOP, Action.LOOP_PLAY, Action.LOOP_CLEAR, Action.LOOP_ONCE];
      const action = number && number === last ? Action.LOOP_UNDO : all[number];
      return action ? { slot, targets: [{ action }] } : undefined;
    }
    return presets[at] ? { slot, targets: [{ action: Action.LOAD_PRESET, number: at }] } : undefined;
  }
  const nearer = (value: number, { from = 0, to = 0 }: Move) => Math.abs(value - to) < Math.abs(value - from);
  function lit(target: Move): boolean {
    const block = find(target.block);
    switch (target.action) {
      case Action.BLOCK:
        return !!block && block.on === (target.to ?? 1) >= 0.5;
      case Action.KNOB:
        return !!block && nearer(block.values[target.knob ?? 0], target);
      case Action.VOLUME:
        return nearer(volume, target);
      case Action.CHOOSE_SCENE:
        return scene === (target.number ?? 0);
      case Action.LOAD_PRESET:
        return rig.preset === (target.number ?? 0);
      case Action.SET_MODE:
        return playing === (target.number ?? 0);
      case Action.TUNER:
        return tuner;
      case Action.BYPASS:
        return bypass();
      default:
        return looper.lit(loops[target.action]?.[0] ?? "stop");
    }
  }
  function called(target: Move): string {
    const block = find(target.block);
    const number = target.number ?? 0;
    if (target.action === Action.BLOCK) return about(block)?.title ?? "";
    if (target.action === Action.KNOB) return knobs(block)[target.knob ?? 0]?.title ?? "";
    if (target.action === Action.CHOOSE_SCENE) return scenes[number]?.name ?? "";
    if (target.action === Action.LOAD_PRESET) return presets[number] ?? "";
    if (target.action === Action.SET_MODE) return ["Presets", "Stomps", "Scenes"][number] ?? "";
    if (target.action === Action.SHOW_BANK) return `Bank ${number + 1}`;
    return names[target.action] ?? "";
  }

  function choose(number: number) {
    if (!scenes[number]) throw refuse("no such scene");
    if (number !== scene) [previous, scene] = [scene, number];
    chosen++;
    for (const { block, place, value } of edited) {
      const values = find(block)?.values;
      if (values) values[place] = value;
    }
    edited = [];
    for (const block of rig.chain) block.on = !scenes[scene].off.includes(block.id);
    for (const [index, { block, place }] of differ.entries()) {
      const values = find(block)?.values;
      if (values) values[place] = scenes[scene].values[index];
    }
    hold();
  }
  /** The expression pedals stay where they are, whatever comes. */
  const hold = () => {
    for (const number of treads.keys()) tread(number);
  };
  /** Turns a knob as a foot does: the scenes do not know of it. */
  function move(block: Block, place: number, value: number) {
    const known = [...differ, ...edited].some((knob) => knob.block === block.id && knob.place === place);
    if (!known) edited = [...edited, { block: block.id, place, value: block.values[place] }];
    block.values[place] = value;
  }
  /** Gives the knobs that a switch moved a value in each scene, so that one can keep it. Where a pedal is, it is in all. */
  function part() {
    const trod = [...treads.keys()].flatMap((number) => bound(Action.EXPRESSION, number)?.targets ?? []);
    for (const { block, place, value } of scenes.length > 1 ? edited : []) {
      const one = find(block);
      if (!one || standing(one).values[place] === value) continue;
      if (trod.some((knob) => knob.action === Action.KNOB && knob.block === block && (knob.knob ?? 0) === place))
        continue;
      differ = [...differ, { block, place }];
      for (const one of scenes) one.values = [...one.values, value];
    }
    // what is held goes back by itself
    edited = edited.filter(({ block, place }) => {
      const one = find(block);
      return one && standing(one).values[place] !== one.values[place];
    });
  }
  const heard = () =>
    differ.map(({ block, place }, index) => {
      const one = find(block);
      return one ? standing(one).values[place] : scenes[scene].values[index];
    });
  const isVolume = ({ action }: Move) => action === Action.VOLUME;
  const bend = (position: number, { from = 0, to = 0 }: Move, curve = 0) =>
    from + position ** (2 ** curve) * (to - from);
  /** Has everything where an expression pedal is. The volume only follows once the pedal has reached it. */
  function tread(number: number) {
    const { position, lifted } = treads.get(number) ?? { position: 0, lifted: false };
    const binding = bound(Action.EXPRESSION, number);
    for (const target of binding?.targets ?? []) {
      if (target.action === Action.BLOCK) turn(target, lifted, true);
      else if (!isVolume(target)) turn({ ...target, to: bend(position, target, binding?.curve) }, true, true);
      else if (mover === number) volume = bend(position, target, binding?.curve);
    }
  }
  /** Whether a pedal that moves passes where the volume is, or comes close. A new one only has to move. */
  function reaches(number: number, position: number) {
    const binding = bound(Action.EXPRESSION, number);
    const target = binding?.targets.find(isVolume);
    const before = treads.get(number);
    if (!target || !before?.used) return !!target;
    const [from, to] = [target.from ?? 0, target.to ?? 0];
    const there = Math.min(Math.max(volume, Math.min(from, to)), Math.max(from, to));
    const was = bend(before.position, target, binding?.curve) - there;
    const is = bend(position, target, binding?.curve) - there;
    return Math.abs(is) <= 0.1 || was * is < 0;
  }
  /** The volume comes back when nothing moves it any more. */
  function freeVolume() {
    const pedal = typeof mover === "number" && bound(Action.EXPRESSION, mover)?.targets.some(isVolume);
    const all = [...bindings, ...everywhere];
    const one = all.some(({ slot, targets }) => slot.action === Action.SWITCH && targets.some(isVolume));
    if (mover !== undefined && !pedal && (mover !== "switch" || !one)) [mover, volume] = [undefined, 1];
  }
  const waits = (number: number) => mover !== number && !!bound(Action.EXPRESSION, number)?.targets.some(isVolume);
  /** How a block will be when no foot holds a switch any more. */
  function standing(block: Block) {
    const kept = { on: block.on, values: [...block.values] };
    for (const one of held.values())
      for (const target of one.binding?.momentary && one.chosen === chosen ? one.binding.targets : []) {
        if (target.block !== block.id) continue;
        if (target.action === Action.BLOCK) kept.on = (target.from ?? 0) >= 0.5;
        if (target.action === Action.KNOB) kept.values[target.knob ?? 0] = target.from ?? 0;
      }
    return kept;
  }
  function showBank(by: number) {
    const banks = Math.ceil(presets.length / count());
    for (let steps = 0; steps < banks; steps++) {
      bank = (bank + by + banks) % banks;
      if (presets.slice(bank * count(), (bank + 1) * count()).some(Boolean)) return;
    }
  }
  function loadBeside(by: number) {
    let at = rig.preset;
    for (let steps = 0; steps < presets.length; steps++) {
      at = (at + by + presets.length) % presets.length;
      if (presets[at]) return load(at);
    }
  }
  function turn(target: Move, on: boolean, down: boolean) {
    const value = (on ? target.to : target.from) ?? 0;
    const number = target.number ?? 0;
    const block = find(target.block);
    const asked = number === 1 || (number !== 2 && on);
    if (target.action === Action.BLOCK && block) block.on = value >= 0.5;
    if (target.action === Action.KNOB && block) move(block, target.knob ?? 0, value);
    if (isVolume(target)) [volume, mover] = [value, "switch"];
    if (target.action === Action.CHOOSE_SCENE) choose(on ? number : previous);
    if (target.action === Action.TUNER) tuner = asked;
    if (target.action === Action.BYPASS) bypass(asked);
    if (!down) return;
    const by = {
      [Mode.PRESET]: showBank,
      [Mode.STOMP]: loadBeside,
      [Mode.SCENE]: besideScene,
      [Mode.LOOPER]: loadBeside,
    }[playing];
    const others: Partial<Record<Action, () => void>> = {
      [Action.LOAD_PRESET]: () => load(number),
      [Action.SET_MODE]: () => setMode(number),
      [Action.NEXT_MODE]: () => setMode((playing + 1) % 4),
      [Action.SHOW_BANK]: () => {
        bank = number;
      },
      [Action.TAP]: tap,
      [Action.PREVIOUS]: () => by(-1),
      [Action.NEXT]: () => by(1),
      [Action.PREVIOUS_SCENE]: () => besideScene(-1),
      [Action.NEXT_SCENE]: () => besideScene(1),
      [Action.PREVIOUS_PRESET]: () => loadBeside(-1),
      [Action.NEXT_PRESET]: () => loadBeside(1),
      [Action.PREVIOUS_BANK]: () => showBank(-1),
      [Action.NEXT_BANK]: () => showBank(1),
      [Action.SWITCH]: () => act(does(number), true, { momentary: false }),
    };
    const loop = loops[target.action];
    if (loop) return looper.does(loop[number] ?? loop[0]);
    others[target.action]?.();
  }
  const besideScene = (by: number) => choose((scene + by + scenes.length) % scenes.length);
  function setMode(next: Mode) {
    playing = next;
    bank = Math.max(0, Math.floor(rig.preset / count()));
  }
  /** A scene comes before what else a switch does, which it would undo, and a preset after it. */
  function rank({ action }: Move) {
    if ([Action.CHOOSE_SCENE, Action.PREVIOUS_SCENE, Action.NEXT_SCENE].includes(action)) return 0;
    const presets = [Action.LOAD_PRESET, Action.PREVIOUS_PRESET, Action.NEXT_PRESET, Action.PREVIOUS, Action.NEXT];
    return presets.includes(action) ? 2 : 1;
  }
  function act(binding: Bound | undefined, down: boolean, { momentary = !!binding?.momentary, moved = false } = {}) {
    if (!binding?.targets.length || (!down && !momentary)) return;
    const on = momentary ? down : !lit(binding.targets[0]);
    // only a switch that the player bound to a scene goes back
    const back = playing === Mode.STOMP && binding.slot.action === Action.SWITCH;
    const targets = [...binding.targets].sort((one, other) => rank(one) - rank(other));
    const returns = !on && rank(targets[0]) === 0;
    for (const target of targets) {
      // a scene that was chosen while the switch was held says how things are
      if (moved && (ofBlock(target.action) || target.action === Action.CHOOSE_SCENE)) continue;
      // so does the one that the switch goes back to
      if (returns && ofBlock(target.action)) continue;
      turn(target, on || (target.action === Action.CHOOSE_SCENE && !back), down);
    }
  }

  Object.assign(states, {
    press: (number: number) => {
      const binding = does(number);
      [pressed, presses] = [{ action: Action.SWITCH, number }, presses + 1];
      const one = { binding: binding && { ...binding }, chosen };
      held.set(number, one);
      act(binding, true);
      one.chosen = chosen;
      wake();
    },
    release: (number: number) => {
      const one = held.get(number);
      act(one?.binding, false, { moved: one?.chosen !== chosen });
      held.delete(number);
      wake();
    },
    tread: (position: number, number = 0) => {
      const before = treads.get(number);
      const volumes = bound(Action.EXPRESSION, number)?.targets.some(isVolume);
      if (reaches(number, position)) mover = number;
      treads.set(number, {
        position,
        lifted: position > 0.03 || (position > 0 && !!before?.lifted),
        used: !!before?.used || !volumes || mover === number,
      });
      tread(number);
      wake();
    },
  });
  unpack(rig.preset);

  const same = (first: Control, second: Control) => {
    const [one, other] = [first.triggers[0], second.triggers[0]];
    return one.sort === other.sort && one.channel === other.channel && one.number === other.number;
  };
  const plain = (binding: Binding): Bound => ({
    ...binding,
    slot: { ...(binding.slot as Target) },
    targets: binding.targets.map((target) => ({ ...target })),
  });
  const answers: ServiceImpl<typeof Controllers> = {
    do: (target) => {
      const wanted: Move = { ...target };
      if (wanted.action === Action.BLOCK && wanted.from === wanted.to) [wanted.from, wanted.to] = [0, 1];
      if (isVolume(wanted)) [volume, mover] = [target.to, undefined];
      else act({ slot: { action: Action.NOTHING }, targets: [wanted] }, true, { momentary: false });
      return wake();
    },
    setScenes: (request) => {
      if (request.scenes.length < 1 || request.scenes.length > 8) throw refuse("a preset has 1 to 8 scenes");
      // the one that keeps the name is the scene, and the others from there are copies
      const places = scenes.map(({ name }, old) => {
        const same = (one: { from: number; name: string }, index: number) =>
          one.from === old && (one.name || `Scene ${index + 1}`) === name;
        const kept = request.scenes.findIndex(same);
        return kept >= 0 ? kept : request.scenes.findIndex(({ from }) => from === old);
      });
      for (const { from, name } of request.scenes)
        if (from >= 8 && !gone.some(({ scene }) => scene.name === name)) throw refuse("no such scene");
      const at = places[scene];
      const next = Math.min(scene, request.scenes.length - 1);
      const copied = (from: number, index: number) => from === scene && index !== at;
      if (request.scenes.some(({ from }, index) => copied(from, index))) {
        const before = edited;
        part();
        edited = before.filter(
          ({ block, place }) => !differ.some((knob) => knob.block === block && knob.place === place),
        );
      }
      // a copy of the one that plays is as it is heard
      const back = request.scenes.map(({ from, name }) => {
        const one = from >= 8 ? gone.findLast(({ scene }) => scene.name === name) : undefined;
        gone = gone.filter((other) => other !== one);
        for (const { block, place } of one?.differ ?? []) {
          const values = find(block)?.values;
          if (!values || differ.some((knob) => knob.block === block && knob.place === place)) continue;
          differ = [...differ, { block, place }];
          for (const one of scenes) one.values = [...one.values, values[place]];
        }
        return one;
      });
      /** One that was deleted, with a value for each knob that differs now. */
      const again = ({ scene, differ: known }: (typeof gone)[number]) => ({
        ...scene,
        values: differ.map(({ block, place }) => {
          const at = known.findIndex((knob) => knob.block === block && knob.place === place);
          return at >= 0 ? scene.values[at] : (find(block)?.values[place] ?? 0);
        }),
      });
      const before = scenes;
      const made = request.scenes.map(({ from, name }, index) => {
        const one = back[index];
        if (one) return again(one);
        return {
          name: name || `Scene ${index + 1}`,
          off: copied(from, index) ? off() : [...scenes[from].off],
          values: copied(from, index) ? heard() : [...scenes[from].values],
        };
      });
      gone = [...gone, ...before.filter((_, from) => places[from] < 0).map((scene) => ({ scene, differ }))];
      scenes = made;
      const last = places[previous];
      const follow = (binding: Bound) => {
        const moved = (target: Move) =>
          target.action === Action.CHOOSE_SCENE
            ? { ...target, number: places[target.number ?? 0] ?? target.number }
            : target;
        const there = (target: Move) => target.action !== Action.CHOOSE_SCENE || target.number !== -1;
        return { ...binding, targets: binding.targets.map(moved).filter(there) } as Bound;
      };
      bindings = bindings.map(follow).filter(({ targets }) => targets.length);
      for (const one of held.values()) one.binding &&= follow(one.binding);
      scene = Math.max(at, 0);
      if (at < 0) choose(next);
      previous = last < 0 ? scene : last;
      if (scenes.length === 1) [differ, scenes[0].values] = [[], []];
      rig.changed = true;
      return wake();
    },
    bind: (request) => {
      const binding = request.binding && plain(request.binding);
      if (!binding) throw refuse("only switches and expression pedals can be bound");
      const heavy = binding.targets.find(
        ({ action, block, knob = 0 }) => action === Action.KNOB && knobs(find(block))[knob]?.heavy,
      );
      if (heavy)
        throw refuse(`${called({ ...heavy, action: Action.KNOB })} takes the pedal a while: a foot cannot turn it`);
      const other = ({ slot }: Bound) =>
        slot.action !== binding.slot.action || (slot.number ?? 0) !== (binding.slot.number ?? 0);
      const next = [
        ...(request.everywhere ? everywhere : bindings).filter(other),
        ...(binding.targets.length ? [binding] : []),
      ];
      if (request.everywhere) everywhere = next;
      else {
        bindings = next;
        rig.changed = true;
      }
      return wake();
    },
    configure: ({ switches, channel, hold, controls }) => {
      settings = {
        switches,
        channel,
        hold,
        controls: controls.filter((one, index) => !controls.slice(index + 1).some((later) => same(one, later))),
      };
      setMode(playing);
      return wake();
    },
    learn: async function* () {
      yield { step: Learning_Step.PRESS };
      if (mode("barefoot")) return await new Promise<never>(() => {});
      const from = { controller: small.name };
      const moves = states.has("treadle");
      const message = (value: number) => ({ number: moves ? 11 : 20 + settings.controls.length, channel: 1, value });
      await sleep(2500);
      yield { step: Learning_Step.PRESS, ...from, last: message(moves ? 64 : 127) };
      await sleep(1000);
      yield { step: moves ? Learning_Step.HEEL_TO_TOE : Learning_Step.AGAIN, ...from, last: message(127) };
      await sleep(2500);
      const control = moves
        ? { triggers: [message(64)], press: Control_Press.MOVES, released: 0, pressed: 127 }
        : { triggers: [message(127)], press: Control_Press.HOLDS, released: 0, pressed: 127 };
      yield { step: Learning_Step.DONE, ...from, last: message(127), control };
    },
    find: async function* () {
      yield { found: [] };
      if (mode("barefoot")) return await new Promise<never>(() => {});
      const nearby = [
        { ...small, strength: -45 },
        { id: "C4:00:00:00:00:02", name: "Two switches and a pedal", strength: -60 },
        { id: "C4:00:00:00:00:03", name: "MIDI controller", strength: -85 },
      ];
      for (let count = 1; ; count = Math.min(count + 1, nearby.length)) {
        await sleep(1200);
        yield {
          found: nearby.slice(0, count).map(({ id, name, strength }) => {
            const known = controllers.find((controller) => controller.id === id);
            return { controller: { id, name, connected: !!known?.connected }, strength, known: !!known };
          }),
        };
      }
    },
    keep: ({ id, name }) => {
      const kept = create(ControllerSchema, { id, name, input: Controller_Input.BLUETOOTH });
      controllers = [...controllers.filter((controller) => controller.id !== id), kept];
      setTimeout(() => {
        controllers = controllers.map((controller) =>
          controller === kept ? { ...kept, connected: true } : controller,
        );
        wake();
      }, 1500);
      return wake();
    },
    forget: ({ id }) => {
      controllers = controllers.filter((controller) => controller.id !== id);
      return wake();
    },
  };

  return {
    answers,
    seat,
    unpack,
    leave,
    hold,
    /** The scene that is heard is the one that is kept. */
    pack: () => {
      part();
      scenes[scene].off = off();
      scenes[scene].values = heard();
    },
    now: (boards: { count: number; unsaved: number; preset: number }) => {
      freeVolume();
      return {
        stage: {
          mode: playing,
          scenes: scenes.map(({ name }) => name),
          scene,
          knobs: differ,
          switches: Array.from({ length: count() }, (_, number) => {
            const [binding, target] = [does(number), does(number)?.targets[0]];
            return target ? { name: binding?.name || called(target), on: lit(target), target } : {};
          }),
          bank,
          tuner,
          volume,
          waits: [...treads.keys()].some(waits),
          pressed,
          presses,
          treads: [...treads].map(([number, { position }]) => ({ number, position, waits: waits(number) })),
          boards,
        },
        bindings: { bindings, blocks: seats.map((id) => (isStepped(id) ? id : 0)) },
        controls: { ...settings, bindings: everywhere, controllers },
      };
    },
    /** A block that comes back after it was removed is as it was in every scene. */
    revive: (block: Block, id: number) => {
      block.id = id;
      block.on = !scenes[scene].off.includes(id);
    },
    /** Gives a block what the scenes and the bindings have for the one it replaces. */
    inherit: (from: number, to: number) => {
      const next = <Of extends { block?: number }>(one: Of) => (one.block === from ? { ...one, block: to } : one);
      const all = [...scenes, ...gone.map(({ scene }) => scene)];
      for (const one of all) one.off = one.off.map((id) => (id === from ? to : id));
      gone = gone.map(({ scene, differ }) => ({ scene, differ: differ.map(next) }));
      [differ, edited] = [differ.map(next), edited.map(next)];
      bindings = bindings.map((binding) => ({ ...binding, targets: binding.targets.map(next) }) as Bound);
    },
    keepSwitch: (id: number, on: boolean, reach: Reach) => {
      for (const [index, one] of scenes.entries()) {
        if (index !== scene && reach !== Reach.ALL) continue;
        one.off = [...one.off.filter((other) => other !== id), ...(on ? [] : [id])];
      }
    },
    /** Whether the knob now has a value for each scene, or has lost them. */
    keepKnob: (block: Block, place: number, old: number, reach: Reach) => {
      const mine = (knob: { block: number; place: number }) => knob.block === block.id && knob.place === place;
      const before = edited.find(mine)?.value ?? old;
      edited = edited.filter((knob) => !mine(knob));
      const at = differ.findIndex(mine);
      const { live, heavy } = knobs(block)[place] ?? {};
      if (at >= 0 && reach === Reach.ALL) {
        differ = differ.filter((_, index) => index !== at);
        for (const one of scenes) one.values = one.values.filter((_, index) => index !== at);
        return true;
      }
      if (at >= 0) scenes[scene].values[at] = block.values[place];
      else if (reach === Reach.ACTIVE && scenes.length > 1 && !live && !heavy) {
        differ = [...differ, { block: block.id, place }];
        for (const one of scenes) one.values = [...one.values, one === scenes[scene] ? block.values[place] : before];
        return true;
      }
      return false;
    },
  };
}
