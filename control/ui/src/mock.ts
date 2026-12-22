import { createRouterTransport } from "@connectrpc/connect";
import { Debug } from "./gen/debug_pb";
import { Rig, type Source } from "./gen/rig_pb";
import { Sound } from "./gen/sound_pb";
import { Tuner } from "./gen/tuner_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";
import kinds from "./mock-kinds.json";

type Values = Record<string, number>;

let id = 0;
const block = (name: string, values: Values = {}, on = true, file = "") => ({
  id: ++id,
  kind: name,
  on,
  file,
  idle: [] as number[],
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
const presets = Array.from({ length: 128 }, (_, index) => named[index]?.[0] ?? (index < 40 ? `Song ${index + 1}` : ""));
const gear = presets.map((name, index) => ({
  kinds: name ? (named[index] ?? named[index % 3])[1].split(" ").filter(Boolean) : [],
}));
const boards: Record<string, () => ReturnType<typeof block>[]> = {
  Crunch: () => [
    block("noise-gate", {}, false),
    block("overdrive", { drive: 32, tone: 58, level: 3 }),
    block("crunch", { gain: 72, presence: 60 }),
    block("speaker-cabinet", { position: 30, distance: 6 }),
    block("graphic-equalizer", { band1: -4, band2: 2, band4: -3, band6: 4, band7: 5, band8: -2 }),
    block("tape", { sync: 9, time: 380, mix: 30 }),
    block("plate", { mix: 22 }),
  ],
  Captured: () => [
    block("wah", { mode: 2, pedal: 60 }),
    block("neural-amp-modeler", {}, true, "Bright crunch.nam"),
    block("neural-amp-modeler", {}, true, files[7].name),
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
const board = (place: number) => boards[presets[place]]?.() ?? gear[place].kinds.map((kind) => block(kind));
const rig = { chain: board(2), preset: 2, changed: true, tempo: 120, catalog: `mock ${JSON.stringify(kinds).length}` };
type Saved = { folder: string; name: string; size: number; source?: Source; presets: number[] };
const source = (title: string, creator: string, from: string, to: string): Source =>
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
    image: `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="300"><linearGradient id="a" x2="1" y2="1"><stop stop-color="${from}"/><stop offset="1" stop-color="${to}"/></linearGradient><rect width="400" height="300" fill="url(#a)"/><rect x="60" y="70" width="280" height="160" rx="10" fill="#111"/><rect x="72" y="120" width="256" height="98" fill="#333"/></svg>`)}`,
  }) as Source;
const files: Saved[] = [
  {
    folder: "models",
    name: "Bright crunch.nam",
    size: 296000,
    source: source("Bright Crunch 50", "Studio Eleven", "#a2542b", "#251a3a"),
    presets: [2, 4],
  },
  { folder: "models", name: "Clean twin.nam", size: 58000, presets: [] },
  {
    folder: "impulses",
    name: "4x12 V30.wav",
    size: 144000,
    source: source("4x12 V30", "North Light", "#2b5a72", "#141a20"),
    presets: [2],
  },
  { folder: "impulses", name: "1x12 open back.wav", size: 96000, presets: [] },
  ...Array.from({ length: 240 }, (_, index) => {
    const title = "Bass preamp with every knob in every position, all channels";
    const name = `Gain ${1 + (index % 10)} Blend ${(Math.floor(index / 10) % 6) * 2} Treble ${index < 120 ? 3 : 7} ${index % 2 ? "STD" : "ESR low"}`;
    return {
      folder: "models",
      name: `${title} - ${name}.nam`,
      size: 296000,
      source: {
        ...source(title, "A creator with a rather long name", "#31507a", "#12181f"),
        tone: 7,
        model: 700 + index,
        name,
        gear: "pedal",
      },
      presets: index === 3 ? [4] : [],
    };
  }),
];
const waiting: (() => void)[] = [];
const wake = () => {
  for (const next of waiting.splice(0)) next();
  return {};
};
const edit = (change: () => void) => {
  rig.changed = true;
  change();
  return wake();
};
async function* stream<State>(get: () => State) {
  for (;;) {
    yield get();
    await new Promise<void>((next) => waiting.push(next));
  }
}
/** The knobs that change nothing, as the pedal tells them: some of them. */
function rest(block: (typeof rig.chain)[number]) {
  const all = kinds.find((kind) => kind.name === block.kind)?.params ?? [];
  const index = (name: string) => all.findIndex((parameter) => parameter.name === name);
  const synced = all.flatMap(({ name }, index) => (name.startsWith("sync") && block.values[index] ? [index - 1] : []));
  if (block.kind !== "neural-amp-modeler") return synced;
  const level = block.values[index("calibrate")] ? [] : ["full-scale"];
  return [...synced, ...["size", "drive", "tone", ...level].map(index)];
}
const rigNow = () => ({
  ...rig,
  full: Math.min(1, rig.chain.length * 0.02),
  chain: rig.chain.map((block) => ({ ...block, values: [...block.values], idle: rest(block) })),
});
const find = (blockId: number) => rig.chain.findIndex((block) => block.id === blockId);
const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));
let tuner = { on: false, reference: 440, mute: true };
let watchers = 0;
let bypass = false;
let settings = { input: 0, output: 0, mono: false };
let network = "Home";

export const transport = createRouterTransport((router) => {
  router.service(Rig, {
    watch: () => stream(rigNow),
    follow: async function* () {
      let before = new Map<number, string>();
      for await (const state of stream(rigNow)) {
        const now = new Map(state.chain.map((block) => [block.id, JSON.stringify(block)]));
        yield {
          ...state,
          chain: state.chain.map((block) => (before.get(block.id) === now.get(block.id) ? { id: block.id } : block)),
        };
        before = now;
      }
    },
    watchLibrary: () => stream(() => ({ presets, files, gear, free: 31_200_000_000n, total: 31_900_000_000n })),
    kinds: async () => ({ kinds }),
    add: (request) =>
      edit(() =>
        request.replace
          ? rig.chain.splice(find(request.replace), 1, block(request.kind, {}, true, request.file))
          : rig.chain.splice(request.place, 0, block(request.kind, {}, true, request.file)),
      ),
    remove: (request) => edit(() => rig.chain.splice(find(request.id), 1)),
    move: (request) => edit(() => rig.chain.splice(request.place, 0, ...rig.chain.splice(find(request.id), 1))),
    switch: (request) =>
      edit(() => {
        rig.chain[find(request.id)].on = request.on;
      }),
    set: (request) => {
      const block = rig.chain[find(request.id)];
      const before = `${rest(block)}`;
      block.values[request.param] = request.value;
      rig.changed = true;
      return before === `${rest(block)}` ? {} : wake();
    },
    choose: (request) =>
      edit(() => {
        rig.chain[find(request.id)].file = request.file;
      }),
    load: (request) =>
      edit(() => {
        rig.preset = request.place;
        rig.changed = false;
        rig.chain = board(request.place);
      }),
    save: (request) =>
      edit(() => {
        presets[request.place] = request.name;
        gear[request.place] = { kinds: rig.chain.map((block) => block.kind) };
        rig.preset = request.place;
        rig.changed = false;
      }),
    delete: (request) =>
      edit(() => {
        presets[request.place] = "";
        if (rig.preset === request.place) rig.preset = -1;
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
        rig.preset = rig.preset === place ? free : rig.preset === free ? place : rig.preset;
        free = place;
      }
      return wake();
    },
    tap: () =>
      edit(() => {
        rig.tempo = 60 + Math.round(Math.random() * 100);
      }),
    setTempo: (request) =>
      edit(() => {
        rig.tempo = request.tempo;
      }),
    fetch: async (request) => {
      await sleep(1500);
      const file = request.file;
      if (file && !files.some((other) => other.name === file.name)) files.push({ ...file, size: 296000, presets: [] });
      return wake();
    },
    renameFile: (request) =>
      edit(() => {
        for (const file of files) if (file.name === request.file?.name) file.name = request.name;
        for (const block of rig.chain) if (block.file === request.file?.name) block.file = request.name;
      }),
    deleteFile: (request) =>
      edit(() =>
        files.splice(
          files.findIndex((file) => file.name === request.name),
          1,
        ),
      ),
  });
  router.service(Tuner, {
    watch: async function* () {
      tuner.on = ++watchers > 0;
      try {
        for (let time = 0; ; time++) {
          yield { settings: tuner, note: 45, cents: 6 * Math.sin(time / 10), frequency: 110 };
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
    watch: () => stream(() => ({ name: network })),
    scan: async () => {
      await sleep(500);
      return { names: ["Home", "Studio 5G", "Next door"] };
    },
    join: async (request) => {
      await sleep(1000);
      network = request.name;
      return wake();
    },
  });
  router.service(Update, {
    watch: () => stream(() => ({ version: "0.9.0", ready: false })),
    download: () => sleep(1000).then(() => ({})),
    restart: () => ({}),
  });
  router.service(Debug, {
    get: () => ({
      log: "started\nbluetooth: phone connected\nrig: loaded preset 3\n",
      temperature: 52.5,
      dropouts: 0n,
      load: 0.31,
      mostLoad: 0.46,
      faults: 0n,
    }),
  });
});
