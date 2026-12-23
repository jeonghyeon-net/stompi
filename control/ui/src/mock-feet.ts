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
import { mode, sleep, states } from "./mock-states";

type Block = { id: number; kind: string; on: boolean; values: number[] };
type Move = MessageInitShape<typeof TargetSchema> & { action: Action };
type Bound = MessageInitShape<typeof BindingSchema> & { slot: Move; targets: Move[] };
type Pedal = {
  rig: { chain: Block[]; preset: number; changed: boolean };
  presets: string[];
  load: (place: number) => void;
  tap: () => void;
  bypass: (on?: boolean) => boolean;
  wake: () => Record<string, never>;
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
const names: Partial<Record<Action, string>> = {
  [Action.VOLUME]: "Volume",
  [Action.TAP]: "Tap tempo",
  [Action.TUNER]: "Tuner",
  [Action.BYPASS]: "Bypass",
  [Action.LOOP_RECORD]: "Record",
  [Action.LOOP_PLAY]: "Play",
  [Action.LOOP_CLEAR]: "Clear",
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

export function standInFeet({ rig, presets, load, tap, bypass, wake }: Pedal) {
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
  let playing: Mode = mode("stomp") ? Mode.STOMP : mode("scene") ? Mode.SCENE : Mode.PRESET;
  let bank = 0;
  let tuner = false;
  let volume = 1;
  let scene = 0;
  let previous = 0;
  let scenes: { name: string; off: number[]; values: number[] }[] = [];
  let differ: { block: number; place: number }[] = [];
  let bindings: Bound[] = [];
  const held = new Map<number, Bound | undefined>();

  const count = () => settings.switches || 4;
  const find = (id = 0) => rig.chain.find((block) => block.id === id);
  const of = (kind: string) => rig.chain.find((block) => block.kind === kind);
  const place = (block: Block | undefined, name: string) => knobs(block).findIndex((knob) => knob.name === name);
  const off = () => rig.chain.filter((block) => !block.on).map((block) => block.id);

  /** What a preset has for the feet: the third one has the most. */
  function unpack(at: number) {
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

  const steppedOn = (number: number): Move | undefined => {
    const block = rig.chain.filter(
      (block) => !/^(amplifier|cabinet|equalizer|utility)$/.test(about(block)?.group ?? ""),
    )[number];
    return block && { action: Action.BLOCK, block: block.id, from: 0, to: 1 };
  };
  const treadle = (number: number): Move | undefined => {
    for (const block of number === 0 ? rig.chain : []) {
      const at = knobs(block).findIndex((knob) => knob.treadle);
      const { min, max } = knobs(block)[at] ?? {};
      if (at >= 0) return { action: Action.KNOB, block: block.id, knob: at, from: min, to: max };
    }
    return number < 2 ? { action: Action.VOLUME, from: 0, to: 1 } : undefined;
  };
  function bound(action: Action, number: number): Bound | undefined {
    const mine = ({ slot }: Bound) => slot.action === action && (slot.number ?? 0) === number;
    const usual = action === Action.SWITCH ? steppedOn(number) : treadle(number);
    return (
      bindings.find(mine) ??
      everywhere.find(mine) ??
      (usual && { slot: { action, number }, name: "", targets: [usual] })
    );
  }
  function does(number: number): Bound | undefined {
    const slot = { action: Action.SWITCH, number };
    const at = bank * count() + number;
    if (playing === Mode.STOMP) return bound(Action.SWITCH, number);
    if (playing === Mode.SCENE) return scenes[number] && { slot, targets: [{ action: Action.CHOOSE_SCENE, number }] };
    return presets[at] ? { slot, targets: [{ action: Action.LOAD_PRESET, number: at }] } : undefined;
  }
  const nearer = (value: number, { from = 0, to = 0 }: Move) => Math.abs(value - to) < Math.abs(value - from);
  function lit(target: Move): boolean {
    const block = find(target.block);
    const loop = of("looper")?.values[0] ?? 0;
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
      case Action.LOOP_RECORD:
        return loop === 1 || loop === 3;
      case Action.LOOP_PLAY:
        return loop === 2 || loop === 3;
      default:
        return false;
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
    for (const block of rig.chain) block.on = !scenes[scene].off.includes(block.id);
    for (const [index, { block, place }] of differ.entries()) {
      const values = find(block)?.values;
      if (values) values[place] = scenes[scene].values[index];
    }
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
    if (target.action === Action.KNOB && block) block.values[target.knob ?? 0] = value;
    if (target.action === Action.VOLUME) volume = value;
    if (target.action === Action.CHOOSE_SCENE) choose(on ? number : previous);
    if (target.action === Action.TUNER) tuner = asked;
    if (target.action === Action.BYPASS) bypass(asked);
    if (!down) return;
    const by = { [Mode.PRESET]: showBank, [Mode.STOMP]: loadBeside, [Mode.SCENE]: besideScene }[playing];
    const others: Partial<Record<Action, () => void>> = {
      [Action.LOAD_PRESET]: () => load(number),
      [Action.SET_MODE]: () => setMode(number),
      [Action.NEXT_MODE]: () => setMode((playing + 1) % 3),
      [Action.SHOW_BANK]: () => {
        bank = number;
      },
      [Action.TAP]: tap,
      [Action.LOOP_RECORD]: () => loop([3, 2, 3, 2, 1]),
      [Action.LOOP_PLAY]: () => loop([2, 2, 0, 0, 2]),
      [Action.LOOP_CLEAR]: () => loop([4, 4, 4, 4, 4]),
      [Action.PREVIOUS]: () => by(-1),
      [Action.NEXT]: () => by(1),
      [Action.PREVIOUS_SCENE]: () => besideScene(-1),
      [Action.NEXT_SCENE]: () => besideScene(1),
      [Action.PREVIOUS_PRESET]: () => loadBeside(-1),
      [Action.NEXT_PRESET]: () => loadBeside(1),
      [Action.PREVIOUS_BANK]: () => showBank(-1),
      [Action.NEXT_BANK]: () => showBank(1),
      [Action.SWITCH]: () => act(does(number), true, false),
    };
    others[target.action]?.();
  }
  const besideScene = (by: number) => choose((scene + by + scenes.length) % scenes.length);
  function setMode(next: Mode) {
    playing = next;
    bank = Math.max(0, Math.floor(rig.preset / count()));
  }
  function loop(next: number[]) {
    const looper = of("looper");
    if (!looper) throw refuse("there is no looper on the board");
    looper.values[0] = next[looper.values[0]];
  }
  function act(binding: Bound | undefined, down: boolean, momentary = !!binding?.momentary) {
    if (!binding?.targets.length || (!down && !momentary)) return;
    const on = momentary ? down : !lit(binding.targets[0]);
    // only a switch that the player bound to a scene goes back
    const back = playing === Mode.STOMP && binding.slot.action === Action.SWITCH;
    for (const target of binding.targets) turn(target, on || (target.action === Action.CHOOSE_SCENE && !back), down);
  }

  Object.assign(states, {
    press: (number: number) => {
      held.set(number, does(number));
      act(held.get(number), true);
      wake();
    },
    release: (number: number) => {
      act(held.get(number), false);
      held.delete(number);
      wake();
    },
    tread: (position: number, number = 0) => {
      const binding = bound(Action.EXPRESSION, number);
      const bent = position ** (2 ** (binding?.curve ?? 0));
      for (const target of binding?.targets ?? []) {
        const { from = 0, to = 0 } = target;
        if (target.action === Action.BLOCK) turn(target, position > 0, true);
        else turn({ ...target, to: from + bent * (to - from) }, true, true);
      }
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
      act({ slot: { action: Action.NOTHING }, targets: [wanted] }, true, false);
      return wake();
    },
    setScenes: (request) => {
      if (request.scenes.length < 1 || request.scenes.length > 8) throw refuse("a preset has 1 to 8 scenes");
      const at = request.scenes.findIndex(({ from }) => from === scene);
      const next = Math.min(scene, request.scenes.length - 1);
      scenes = request.scenes.map(({ from, name }, index) => ({
        name: name || `Scene ${index + 1}`,
        off: [...scenes[from].off],
        values: [...scenes[from].values],
      }));
      scene = Math.max(at, 0);
      if (at < 0) choose(next);
      previous = scene;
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
    unpack,
    /** The scene that is heard is the one that is kept. */
    pack: () => {
      scenes[scene].off = off();
      scenes[scene].values = differ.map(
        ({ block, place }, index) => find(block)?.values[place] ?? scenes[scene].values[index],
      );
    },
    now: () => ({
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
      },
      bindings: { bindings },
      controls: { ...settings, bindings: everywhere, controllers },
    }),
    /** A block that comes back after it was removed is as it was in every scene. */
    revive: (block: Block, id: number) => {
      block.id = id;
      block.on = !scenes[scene].off.includes(id);
    },
    keepSwitch: (id: number, on: boolean, reach: Reach) => {
      for (const [index, one] of scenes.entries()) {
        if (index !== scene && reach !== Reach.ALL) continue;
        one.off = [...one.off.filter((other) => other !== id), ...(on ? [] : [id])];
      }
    },
    /** Whether the knob now has a value for each scene, or has lost them. */
    keepKnob: (block: Block, place: number, before: number, reach: Reach) => {
      const at = differ.findIndex((knob) => knob.block === block.id && knob.place === place);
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
