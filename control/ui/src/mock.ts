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
const block = (name: string, set: Values = {}, on = true, file = "") => ({
  id: ++id,
  kind: name,
  on,
  file,
  values: kinds.find((k) => k.name === name)?.params.map((p) => set[p.name] ?? p.defaultValue) ?? [],
});
const chains = [
  () => [
    block("compressor"),
    block("clean", { gain: 35, treble: 62 }),
    block("speaker", { type: 2, position: 45 }),
    block("chorus", { mix: 35 }, false),
    block("reverb", { mix: 28 }),
  ],
  () => [block("overdrive"), block("tweed"), block("speaker", { type: 1 }), block("spring")],
  () => [
    block("gate", {}, false),
    block("overdrive", { drive: 32, tone: 58, level: 3 }),
    block("crunch", { gain: 72, presence: 60 }),
    block("speaker", { position: 30, distance: 6 }),
    block("eq", { band1: -4, band2: 2, band4: -3, band6: 4, band7: 5, band8: -2 }),
    block("tape", { sync: 9, time: 380, mix: 30 }),
    block("plate", { mix: 22 }),
  ],
  () => [],
  () => [
    block("wah", { mode: 2, pedal: 60 }),
    block("amp", {}, true, "Bright crunch.nam"),
    block("cabinet", {}, true, "4x12 V30.wav"),
    block("parametric", { cut1: 80, gain1: 4, frequency2: 420, gain2: -6, gain3: 5, gain4: 3, cut2: 12000 }),
    block("looper"),
  ],
  () => [block("amp", {}, true, "Gone.nam"), block("cabinet"), block("shimmer")],
];
const rig = { chain: chains[2](), preset: 2, changed: true, tempo: 120, catalog: "mock 111" };
const presets = Array.from(
  { length: 128 },
  (_, i) => ["Clean", "Edge of breakup", "Crunch", "Empty board", "Captured", "Missing tone"][i] ?? "",
);
type Saved = { folder: string; name: string; size: number; source?: Source; presets: number[] };
const source = (title: string, creator: string, from: string, to: string): Source =>
  ({
    tone: 1,
    model: 1,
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
    source: source("4x12 V30", "Northlight", "#2b5a72", "#141a20"),
    presets: [2],
  },
  { folder: "impulses", name: "1x12 open back.wav", size: 96000, presets: [] },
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
async function* stream<T>(get: () => T) {
  for (;;) {
    yield get();
    await new Promise<void>((next) => waiting.push(next));
  }
}
const find = (blockId: number) => rig.chain.findIndex((b) => b.id === blockId);
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
let tuner = { on: false, reference: 440, mute: true };
let watchers = 0;
let bypass = false;
let settings = { input: 0, output: 0, mono: false };
let network = "Home";

export const transport = createRouterTransport((router) => {
  router.service(Rig, {
    watch: () => stream(() => ({ ...rig, chain: rig.chain.map((b) => ({ ...b, values: [...b.values] })) })),
    watchLibrary: () => stream(() => ({ presets, files })),
    kinds: async () => ({ kinds }),
    add: (q) =>
      edit(() =>
        q.replace
          ? rig.chain.splice(find(q.replace), 1, block(q.kind, {}, true, q.file))
          : rig.chain.splice(q.place, 0, block(q.kind, {}, true, q.file)),
      ),
    remove: (q) => edit(() => rig.chain.splice(find(q.id), 1)),
    move: (q) => edit(() => rig.chain.splice(q.place, 0, ...rig.chain.splice(find(q.id), 1))),
    switch: (q) =>
      edit(() => {
        rig.chain[find(q.id)].on = q.on;
      }),
    set: (q) => {
      rig.chain[find(q.id)].values[q.param] = q.value;
      rig.changed = true;
      return {};
    },
    choose: (q) =>
      edit(() => {
        rig.chain[find(q.id)].file = q.file;
      }),
    load: (q) =>
      edit(() => {
        rig.preset = q.place;
        rig.changed = false;
        rig.chain = chains[q.place]?.() ?? [];
      }),
    save: (q) =>
      edit(() => {
        presets[q.place] = q.name;
        rig.preset = q.place;
        rig.changed = false;
      }),
    delete: (q) =>
      edit(() => {
        presets[q.place] = "";
      }),
    tap: () =>
      edit(() => {
        rig.tempo = 60 + Math.round(Math.random() * 100);
      }),
    setTempo: (q) =>
      edit(() => {
        rig.tempo = q.tempo;
      }),
    fetch: async (q) => {
      await sleep(1500);
      const file = q.file;
      if (file && !files.some((f) => f.name === file.name)) files.push({ ...file, size: 296000, presets: [] });
      return wake();
    },
    renameFile: (q) =>
      edit(() => {
        for (const f of files) if (f.name === q.file?.name) f.name = q.name;
        for (const b of rig.chain) if (b.file === q.file?.name) b.file = q.name;
      }),
    deleteFile: (q) =>
      edit(() =>
        files.splice(
          files.findIndex((f) => f.name === q.name),
          1,
        ),
      ),
  });
  router.service(Tuner, {
    watch: async function* () {
      tuner.on = ++watchers > 0;
      try {
        for (let t = 0; ; t++) {
          yield { settings: tuner, note: 45, cents: 6 * Math.sin(t / 10), frequency: 110 };
          await sleep(50);
        }
      } finally {
        tuner.on = --watchers > 0;
      }
    },
    set: (q) => {
      tuner = { ...tuner, reference: q.reference, mute: q.mute };
      return {};
    },
  });
  router.service(Sound, {
    watch: () => stream(() => ({ bypass, settings })),
    set: (q) => {
      settings = { input: q.input, output: q.output, mono: q.mono };
      return wake();
    },
    setBypass: (q) => {
      bypass = q.bypass;
      return wake();
    },
  });
  router.service(Wifi, {
    watch: () => stream(() => ({ name: network })),
    scan: async () => {
      await sleep(500);
      return { names: ["Home", "Studio 5G", "Next door"] };
    },
    join: async (q) => {
      await sleep(1000);
      network = q.name;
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
