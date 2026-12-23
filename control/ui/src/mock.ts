import { Code, ConnectError, createRouterTransport, type Interceptor } from "@connectrpc/connect";
import { Controllers } from "./gen/controllers_pb";
import { Debug } from "./gen/debug_pb";
import { Identity } from "./gen/identity_pb";
import { Looper } from "./gen/looper_pb";
import { Rig, type Source } from "./gen/rig_pb";
import { Sound } from "./gen/sound_pb";
import { Tuner } from "./gen/tuner_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";
import { standInFeet, tape } from "./mock-feet";
import all from "./mock-kinds.json";
import { standInLooper } from "./mock-looper";
import { me } from "./mock-pedals";
import photograph from "./mock-photograph.webp";
import { mode, much, sleep, states } from "./mock-states";

/** A pedal of before has one microphone. */
const kinds = mode("before")
  ? all.map((kind) => ({ ...kind, params: kind.params.filter(({ name }) => !/^(second|balance)/.test(name)) }))
  : all;

type Values = Record<string, number>;

let id = 0;
const block = (name: string, values: Values = {}, on = true, file = "", second = "") => ({
  id: ++id,
  kind: name,
  on,
  file,
  second,
  idle: [] as number[],
  loop: name === "looper" ? { seconds: 0, layered: false, undone: false } : undefined,
  values:
    kinds
      .find((kind) => kind.name === name)
      ?.params.map((parameter) => values[parameter.name] ?? parameter.defaultValue) ?? [],
});
const named: [string, string][] = [
  ["Sunday clean", "optical-compressor clean speaker-cabinet room"],
  ["Edge of breakup", "compressor blues chime speaker-cabinet spring"],
  ["Crunch", "noise-gate overdrive crunch speaker-cabinet graphic-equalizer tape plate"],
  ["", ""],
  ["Lead", "noise-gate tube lead speaker-cabinet graphic-equalizer tape plate"],
  ["Slow ambient swells", "swell shimmer dream cloud-reverb widener"],
  ["Funk", "transistor-compressor auto-wah solid speaker-cabinet phaser"],
  ["Doom", "noise-gate octave-fuzz modern impulse-response graphic-equalizer"],
  ["", ""],
  ["Surf", "treble tweed speaker-cabinet tremolo spring"],
  ["Eighties chorus", "compressor clean dimension chorus ping-pong reverb"],
  [
    "Everything at once",
    "noise-gate wah compressor overdrive fuzz neural-amp-modeler impulse-response graphic-equalizer chorus phaser delay tape spring plate widener level",
  ],
  [
    "Forty-eight",
    `${"noise-gate compressor overdrive neural-amp-modeler impulse-response phaser tape plate ".repeat(6)}`,
  ],
  ["Captured", "wah neural-amp-modeler impulse-response parametric-equalizer looper"],
  ["Empty board", ""],
  ["Missing tone", "neural-amp-modeler impulse-response shimmer"],
];
const last = mode("empty") ? 0 : mode("full") ? 128 : 40;
const long = "A preset with a name that somebody typed without thinking of small phones at all";
const presets = Array.from({ length: 128 }, (_, index) => {
  const name = index < last || (last && named[index]?.[0]) ? (named[index]?.[0] ?? `Song ${index + 1}`) : "";
  return name && mode("long") ? `${long} ${index + 1}`.slice(0, 60 + (index % 9)) : name;
});
const planned = (place: number) =>
  presets[place] ? (named[place]?.[1] || named[place % 3][1]).split(" ").filter((kind) => kind && place !== 14) : [];
const boards: Record<string, () => ReturnType<typeof block>[]> = {
  Crunch: () => [
    block("noise-gate", {}, false),
    block("overdrive", { drive: 32, tone: 58, level: 3 }),
    block("crunch", { gain: 72, presence: 60 }),
    block("speaker-cabinet", { position: 35, distance: 6 }),
    block("graphic-equalizer", { band1: -4, band2: 2, band4: -3, band6: 4, band7: 5, band8: -2 }),
    block("tape", { sync: 9, time: 380, mix: 30 }),
    block("plate", { mix: 22 }),
  ],
  Captured: () => [
    block("wah", { mode: 2, pedal: 60 }),
    block("neural-amp-modeler", {}, true, "Bright crunch.nam"),
    block("neural-amp-modeler", {}, true, files[7]?.name ?? ""),
    block("impulse-response", {}, true, "4x12 V30.wav"),
    block("parametric-equalizer", { cut1: 80, gain1: 4, frequency2: 420, gain2: -6, gain3: 5, gain4: 3, cut2: 12000 }),
    block("looper"),
  ],
  "Missing tone": () => [
    block("neural-amp-modeler", {}, true, "Gone.nam"),
    block("impulse-response"),
    block("shimmer"),
  ],
};
const cabinets = [1, 9, 3, 0, 12, 0, 11, 0, 0, 2, 10];
const board = (place: number) =>
  boards[named[place]?.[0]]?.() ??
  planned(place).map((kind) => block(kind, kind === "speaker-cabinet" ? { type: cabinets[place % 11] } : {}));
const look = (one: ReturnType<typeof block>) => {
  const first: object = kinds.find(({ name }) => name === one.kind)?.params[0] ?? {};
  return { off: !one.on, file: one.file, choice: "choices" in first ? (one.values[0] ?? 0) : 0 };
};
/** What a preset looks like: a pedal of before tells only the kinds. */
const pictured = (chain: ReturnType<typeof block>[]) => ({
  kinds: chain.map(({ kind }) => kind),
  looks: mode("before") ? [] : chain.map(look),
});
const every = named[12][1].trim().split(" ");
const start = () =>
  much === undefined ? (last ? board(2) : []) : Array.from({ length: much }, (_, index) => block(every[index % 8]));
const rig = {
  chain: start(),
  preset: last ? 2 : -1,
  changed: last > 0,
  tempo: 120,
  catalog: `mock ${JSON.stringify(kinds).length}`,
};
type Saved = { folder: string; name: string; size: number; source?: Source; presets: number[] };
const source = (title: string, creator: string, image?: string): Source =>
  ({
    tone: title.length,
    model: title.length,
    title,
    name: "Channel 2, gain at noon",
    creator,
    gear: "amp",
    size: "standard",
    architecture: "2",
    license: "cc-by",
    url: "https://example.com",
    image,
  }) as Source;
const files: Saved[] = mode("empty")
  ? []
  : [
      {
        folder: "models",
        name: "Bright crunch.nam",
        size: 296000,
        source: source("Bright Crunch 50", "Studio Eleven"),
        presets: [2, 4],
      },
      { folder: "models", name: "Clean twin.nam", size: 58000, presets: [] },
      {
        folder: "impulses",
        name: "4x12 V30.wav",
        size: 144000,
        source: { ...source("4x12 V30", "North Light"), name: "Edge of the cone", gear: "cab" },
        presets: [2],
      },
      { folder: "impulses", name: "1x12 open back.wav", size: 96000, presets: [] },
      ...Array.from({ length: 240 }, (_, index) => {
        const title = "Bass preamp with every knob in every position, all channels";
        const name = `Gain ${1 + (index % 10)} Blend ${(Math.floor(index / 10) % 6) * 2} Treble ${index < 120 ? 3 : 7} ${index % 120 < 60 ? "STD" : "ESR low"}`;
        return {
          folder: "models",
          name: `${title} - ${name}.nam`,
          size: 296000,
          source: {
            ...source(title, "A creator with a rather long name", photograph),
            tone: 7,
            model: 700 + index,
            name,
            gear: "pedal",
          },
          presets: index === 3 ? [4] : [],
        };
      }),
    ];
const gear = presets.map((_, place) => pictured(board(place)));
const waiting: (() => void)[] = [];
let version = 0;
const wake = () => {
  version++;
  for (const next of waiting.splice(0)) next();
  return {};
};
const edit = (change: () => void) => {
  rig.changed = true;
  change();
  feet.seat();
  return wake();
};
Object.assign(states, {
  kinds: kinds.map(({ name }) => name),
  board: (...names: string[]) =>
    edit(() => {
      rig.chain = names.map((name) => block(name));
    }),
});
async function* stream<State>(get: () => State) {
  for (;;) {
    const seen = version;
    if (states.has("behind")) await sleep(400);
    yield get();
    // or something changed while the app took it
    if (seen === version) await new Promise<void>((next) => waiting.push(next));
  }
}
/** The board that was not saved when a preset was loaded over it. */
let unsaved: { board: typeof rig; back: () => void; last: number } | undefined;
const came = { count: 0, unsaved: 0 };
function leave() {
  if (!rig.changed || !rig.chain.length) return;
  unsaved = { board: { ...rig }, back: feet.leave(), last: id };
  came.unsaved++;
}
function load(place: number) {
  leave();
  came.count++;
  id = 0; // as on the pedal, where presets have blocks with the same numbers
  Object.assign(rig, { preset: place, changed: false, chain: board(place) });
  feet.unpack(place);
  feet.hold();
  return wake();
}
function recover() {
  const last = unsaved;
  if (!last) throw new ConnectError("there is no board to bring back", Code.FailedPrecondition);
  unsaved = undefined;
  leave();
  came.count++;
  id = last.last;
  Object.assign(rig, last.board);
  last.back();
  return wake();
}
const tap = () =>
  edit(() => {
    rig.tempo = 60 + Math.round(Math.random() * 100);
  });
let bypass = mode("bypass");
const looper = standInLooper(
  () => rig.tempo,
  () => wake(),
);
const feet = standInFeet({
  looper,
  rig,
  presets,
  load,
  tap,
  wake,
  bypass: (on?: boolean) => {
    bypass = on ?? bypass;
    return bypass;
  },
});
type Knobs = (name: string) => number;
type Rules = { files?: string; params: { name: string; needs?: { knob: string; choices: number[] } }[] };
/** What works in more ways than the needs in mock-kinds.json say, as works() of the firmware does. */
const works: Record<string, (name: string, knobs: Knobs, second: string) => boolean> = {
  "tape-loop": (name, knobs) =>
    /^(mix|record)$/.test(name) || (!knobs("record") && (name !== "time" || !knobs("bars"))),
  shifter: (name, knobs) => name !== "second" || knobs("level") > 0,
  gated: (name, knobs) => name !== "pitch" || knobs("squeal") > 0,
  ring: (name, knobs) => !/^(rate|sync)$/.test(name) || knobs("depth") > 0,
  stereo: (name, knobs) =>
    !/^(width|source)$/.test(name) || (mode("stereo") && (name === "source" || [0, 4].includes(knobs("source")))),
  "talk-box": (name, knobs) =>
    /^(from|to|size|focus|drive|mix)$/.test(name) || Math.round(knobs("from")) !== Math.round(knobs("to")),
  // one size, no knobs of its own, and it tells how loud it is
  "neural-amp-modeler": (name, knobs) =>
    !/^(size|drive|tone|full-scale)$/.test(name) ||
    (name === "full-scale" && (knobs("calibrate") > 0 || knobs("normalize") === 2)),
  "impulse-response": (name, _, second) => !/^(second|balance)/.test(name) || !!second,
  "impulse-response-reverb": (name) => name !== "width" || mode("stereo"),
};
/** The knobs that change nothing, as the pedal tells them. */
function rest(block: (typeof rig.chain)[number]) {
  const { files: folder, params } = kinds.find((kind) => kind.name === block.kind) as Rules;
  const missing = folder && !files.some((file) => file.folder === folder && file.name === block.file);
  const knobs: Knobs = (name) => block.values[params.findIndex((parameter) => parameter.name === name)] ?? 0;
  return params.flatMap(({ name, needs }, index) => {
    const synced = params[index + 1]?.name.startsWith("sync") && knobs(params[index + 1].name) > 0;
    const needed = !needs || needs.choices.includes(Math.round(knobs(needs.knob)));
    return !missing && !synced && needed && (works[block.kind]?.(name, knobs, block.second) ?? true) ? [] : [index];
  });
}
const rigNow = () => ({
  ...rig,
  full: mode("late") ? 1 : Math.min(1, rig.chain.length * 0.02),
  late: mode("late"),
  looper: mode("before") ? undefined : looper.mode(),
  ...(mode("before") ? {} : feet.now({ ...came, preset: unsaved?.board.preset ?? 0 })),
  chain: rig.chain.map((block) => ({
    ...block,
    values: [...block.values],
    idle: rest(block),
    // only the first one is the looper of the pedal
    loop: block.loop && { ...block.loop, own: block !== rig.chain.find(({ kind }) => kind === "looper") },
  })),
});
const find = (blockId: number) => {
  const place = rig.chain.findIndex((block) => block.id === blockId);
  if (place < 0) throw new ConnectError("no such block", Code.FailedPrecondition);
  return place;
};
let tuner = { on: false, reference: 440, mute: true };
let watchers = 0;
let settings = { input: 0, output: 0, mono: false };
const longNetwork = "The guest network of the rehearsal room on the second floor";
let network = mode("empty") || mode("alone") ? "" : mode("long") ? longNetwork : "Home";
const down = () => new ConnectError("The pedal does not answer.", Code.Unavailable);

/** What stands between the app and the pedal: a pedal that is away, slow or refuses. */
const trouble: Interceptor = (next) => async (request) => {
  if (states.has("new")) throw new ConnectError("Who is this?", Code.Unauthenticated);
  if (states.has("offline")) throw down();
  if (states.has("slow")) await sleep(3000);
  if (!request.stream && states.has("failing") && !/^(Kinds|Get)$/.test(request.method.name)) {
    await sleep(300);
    throw new ConnectError("The pedal could not do that.", Code.Internal);
  }
  const answer = await next(request);
  if (!answer.stream) return answer;
  const until = async function* (all: AsyncIterable<never>) {
    const each = all[Symbol.asyncIterator]();
    for (;;) {
      const one = await Promise.race([each.next(), states.gone()]);
      if (!one) throw down();
      if (one.done) return;
      yield one.value;
    }
  };
  return { ...answer, message: until(answer.message as AsyncIterable<never>) } as typeof answer;
};

const played = (time: number) => ({
  note: mode("flat") ? 46 : 45,
  cents: mode("flat") ? -32 : 6 * Math.sin(time / 10),
  frequency: 110,
});

export const transport = createRouterTransport(
  (router) => {
    router.service(Rig, {
      watch: () => stream(rigNow),
      follow: async function* () {
        let before = new Map<number, string>();
        const sent: Record<string, string> = {};
        // left out while it is as it was sent before
        const news = <Part>(name: string, part: Part) => {
          const text = JSON.stringify(part);
          if (sent[name] === text) return undefined;
          sent[name] = text;
          return part;
        };
        for await (const state of stream(rigNow)) {
          const now = new Map(state.chain.map((block) => [block.id, JSON.stringify(block)]));
          yield {
            ...state,
            stage: news("stage", state.stage),
            bindings: news("bindings", state.bindings),
            controls: news("controls", state.controls),
            chain: state.chain.map((block) => (before.get(block.id) === now.get(block.id) ? { id: block.id } : block)),
          };
          before = now;
        }
      },
      watchLibrary: () => stream(() => ({ presets, files, gear, free: 31_200_000_000n, total: 31_900_000_000n })),
      kinds: async () => ({ kinds }),
      add: (request) => {
        if (states.has("picky") && request.kind === "chorus")
          throw new ConnectError("no room for a chorus", Code.FailedPrecondition);
        return edit(() => {
          const added = block(request.kind, {}, true, request.file, request.second);
          if (request.id && !rig.chain.some((block) => block.id === request.id)) feet.revive(added, request.id);
          if (request.replace) rig.chain.splice(find(request.replace), 1, added);
          else rig.chain.splice(request.place, 0, added);
        });
      },
      remove: (request) => edit(() => rig.chain.splice(find(request.id), 1)),
      move: (request) => edit(() => rig.chain.splice(request.place, 0, ...rig.chain.splice(find(request.id), 1))),
      switch: (request) =>
        edit(() => {
          rig.chain[find(request.id)].on = request.on;
          feet.keepSwitch(request.id, request.on, request.reach);
        }),
      set: (request) => {
        const block = rig.chain[find(request.id)];
        const before = `${rig.changed} ${rest(block)}`;
        const old = block.values[request.param];
        if (block.kind === "looper" && !request.param) {
          tape(block, request.value);
          return wake();
        }
        block.values[request.param] = request.value;
        rig.changed = true;
        if (feet.keepKnob(block, request.param, old, request.reach)) return wake();
        return before === `true ${rest(block)}` ? {} : wake();
      },
      choose: (request) =>
        edit(() => {
          const block = rig.chain[find(request.id)];
          Object.assign(block, { id: ++id, [request.second ? "second" : "file"]: request.file }); // a new one, as on the pedal
          feet.inherit(request.id, block.id);
        }),
      load: (request) => load(request.place),
      recover,
      save: (request) =>
        edit(() => {
          presets[request.place] = request.name;
          gear[request.place] = pictured(rig.chain);
          rig.preset = request.place;
          rig.changed = false;
          feet.pack();
        }),
      delete: (request) =>
        edit(() => {
          presets[request.place] = "";
          for (const one of [rig, unsaved?.board]) if (one?.preset === request.place) one.preset = -1;
        }),
      renamePreset: (request) => {
        presets[request.place] = request.name;
        return wake();
      },
      movePreset: (request) => {
        const by = request.to < request.from ? -1 : 1;
        let free = request.from;
        for (let place = request.from + by; place !== request.to + by; place += by) {
          if (!presets[place]) continue;
          [presets[free], presets[place]] = [presets[place], presets[free]];
          [gear[free], gear[place]] = [gear[place], gear[free]];
          for (const one of [rig, unsaved?.board])
            if (one && [place, free].includes(one.preset)) one.preset = one.preset === place ? free : place;
          free = place;
        }
        return wake();
      },
      tap,
      setTempo: (request) =>
        edit(() => {
          rig.tempo = request.tempo;
        }),
      fetch: async (request) => {
        await sleep(1500);
        if (states.has("forbidden"))
          throw new ConnectError(
            "this one is not for the pedal, as its creator may keep it private: choose another one",
            Code.FailedPrecondition,
          );
        if (states.has("clock"))
          throw new ConnectError(
            `Get "${request.url}": tls: failed to verify certificate: x509: certificate has expired or is not yet valid`,
            Code.FailedPrecondition,
          );
        const file = request.file;
        if (file && !files.some((other) => other.name === file.name))
          files.push({ ...file, size: 296000, presets: [] });
        return wake();
      },
      renameFile: (request) =>
        edit(() => {
          for (const file of files) if (file.name === request.file?.name) file.name = request.name;
          for (const block of [...rig.chain, ...(unsaved?.board.chain ?? [])])
            for (const place of ["file", "second"] as const)
              if (block[place] === request.file?.name) block[place] = request.name;
        }),
      deleteFile: (request) =>
        edit(() =>
          files.splice(
            files.findIndex((file) => file.name === request.name),
            1,
          ),
        ),
    });
    router.service(Identity, {
      watch: () => stream(() => ({ id: me.id, name: me.name })),
      rename: (request) => {
        if (new TextEncoder().encode(request.name.trim()).length > 29)
          throw new ConnectError("the name is too long", Code.FailedPrecondition);
        me.name = request.name.trim() || `StomPi ${me.id.slice(0, 4).toUpperCase()}`;
        return wake();
      },
    });
    if (!mode("before")) {
      router.service(Controllers, feet.answers);
      router.service(Looper, { ...looper.answers, watch: () => stream(looper.state) });
    }
    router.service(Tuner, {
      watch: async function* () {
        tuner.on = ++watchers > 0;
        try {
          for (let time = 0; ; time++) {
            const heard = mode("quiet") ? { note: -1, cents: 0, frequency: 0 } : played(time);
            yield { settings: tuner, ...heard };
            await sleep(50);
          }
        } finally {
          tuner.on = --watchers > 0;
        }
      },
      set: (request) => {
        tuner = { ...tuner, reference: request.reference, mute: request.mute };
        return {};
      },
    });
    router.service(Sound, {
      watch: () => stream(() => ({ bypass, settings })),
      set: (request) => {
        settings = { input: request.input, output: request.output, mono: request.mono };
        return wake();
      },
      measureLatency: () => sleep(2000).then(() => ({ milliseconds: 2.19 })),
      setBypass: (request) => {
        bypass = request.bypass;
        return wake();
      },
    });
    router.service(Wifi, {
      watch: () => stream(() => ({ name: network, known: network })),
      scan: async () => {
        await sleep(500);
        return { names: mode("empty") ? [] : [network, "Home", "Studio 5G", "Next door"].filter(Boolean) };
      },
      join: async (request) => {
        await sleep(1000);
        if (request.password === "wrong") throw new ConnectError("the password is wrong", Code.FailedPrecondition);
        network = request.name;
        return wake();
      },
      forget: () => {
        network = "";
        return wake();
      },
    });
    router.service(Update, {
      watch: () => stream(() => ({ version: "0.9.0", ready: mode("ready") })),
      download: () => sleep(1000).then(() => ({})),
      restart: () => ({}),
    });
    router.service(Debug, {
      get: () => ({
        log: "started\nbluetooth: phone connected\nrig: loaded preset 3\n",
        temperature: mode("late") ? 84.5 : 52.5,
        dropouts: mode("late") ? 128n : 0n,
        load: mode("late") ? 0.97 : 0.4 * rigNow().full,
        mostLoad: mode("late") ? 1 : 0.7 * rigNow().full,
        input: mode("late") ? 0 : -18,
        faults: 0n,
      }),
    });
  },
  { transport: { interceptors: [trouble] } },
);
