import { createRouterTransport } from "@connectrpc/connect";
import { Debug } from "./gen/debug_pb";
import { Rig, type Source } from "./gen/rig_pb";
import { Sound } from "./gen/sound_pb";
import { Tuner } from "./gen/tuner_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";

const knob = (title: string, unit: string, min: number, max: number, defaultValue: number, log = false) => ({
  name: title.toLowerCase(),
  title,
  unit,
  min,
  max,
  defaultValue,
  log,
  choices: [] as string[],
});
const choice = (title: string, choices: string[]) => ({ ...knob(title, "", 0, choices.length - 1, 0), choices });
const mix = knob("Mix", "%", 0, 100, 30);
const kinds = [
  { name: "gate", title: "Noise gate", group: "dynamics", params: [knob("Threshold", "dB", -90, 0, -60)] },
  {
    name: "compressor",
    title: "Compressor",
    group: "dynamics",
    params: [knob("Sustain", "", 0, 10, 5), knob("Level", "dB", -20, 20, 0)],
  },
  {
    name: "overdrive",
    title: "Overdrive",
    group: "drive",
    params: [knob("Drive", "", 0, 10, 4), knob("Tone", "", 0, 10, 5), knob("Level", "dB", -20, 20, 0)],
  },
  {
    name: "amp",
    title: "NAM",
    group: "amp",
    files: "models",
    params: [knob("Input", "dB", -20, 20, 0), knob("Output", "dB", -40, 12, 0)],
  },
  {
    name: "cabinet",
    title: "IR",
    group: "cabinet",
    files: "impulses",
    params: [knob("Low cut", "Hz", 20, 500, 80, true), knob("High cut", "Hz", 2000, 20000, 8000, true)],
  },
  {
    name: "eq",
    title: "Five bands",
    group: "eq",
    params: ["100", "400", "1k", "3k", "8k"].map((b) => knob(b, "dB", -12, 12, 0)),
  },
  {
    name: "chorus",
    title: "Chorus",
    group: "modulation",
    params: [knob("Rate", "Hz", 0.1, 10, 1, true), knob("Depth", "%", 0, 100, 50), mix],
  },
  {
    name: "delay",
    title: "Echo",
    group: "delay",
    params: [
      knob("Time", "ms", 20, 2000, 380, true),
      knob("Feedback", "%", 0, 100, 35),
      mix,
      choice("Note", ["Free", "1/4", "1/8", "1/8."]),
    ],
  },
  {
    name: "reverb",
    title: "Hall",
    group: "reverb",
    params: [knob("Decay", "s", 0.2, 10, 2.5, true), mix, choice("Space", ["Room", "Hall", "Plate"])],
  },
  {
    name: "speaker",
    title: "Speaker",
    group: "cabinet",
    about: "Speakers and microphones to choose from",
    params: [choice("Size", ["1x12", "2x12", "4x12"]), knob("Distance", "cm", 0, 50, 5)],
  },
  { name: "level", title: "Level", group: "utility", params: [knob("Level", "dB", -60, 12, 0)] },
];

let id = 0;
const block = (kind: string, file = "", on = true) => ({
  id: ++id,
  kind,
  on,
  file,
  values: kinds.find((k) => k.name === kind)?.params.map((p) => p.defaultValue) ?? [],
});
const rig = {
  chain: [
    block("gate"),
    block("overdrive", "", false),
    block("amp", "Bright crunch.nam"),
    block("cabinet", "4x12 V30.wav"),
    block("delay"),
    block("reverb"),
  ],
  preset: 2,
  changed: true,
  tempo: 120,
  catalog: "mock",
};
const named: [string, string][] = [
  ["Sunday clean", "opto clean speaker room"],
  ["Edge of breakup", "compressor blues chime speaker spring"],
  ["Crunch", "gate overdrive amp cabinet delay reverb"],
  ["", ""],
  ["Lead", "gate tube lead speaker eq tape plate"],
  ["Slow ambient swells", "swell shimmer dream cloud-reverb widener"],
  ["Funk", "fet autowah solid speaker phaser"],
  ["Doom", "gate octafuzz modern cabinet eq"],
  ["", ""],
  ["Surf", "treble tweed speaker tremolo spring"],
  ["Eighties chorus", "compressor clean dimension chorus pingpong reverb"],
  [
    "Everything at once",
    "gate wah compressor overdrive fuzz amp cabinet eq chorus phaser delay tape spring plate widener level",
  ],
];
const presets = Array.from({ length: 128 }, (_, i) => named[i]?.[0] ?? (i < 40 ? `Song ${i + 1}` : ""));
const gear = presets.map((name, i) => ({ kinds: name ? (named[i] ?? named[i % 3])[1].split(" ") : [] }));
type Saved = { folder: string; name: string; size: number; source?: Source; presets: number[] };
const files: Saved[] = [
  { folder: "models", name: "Bright crunch.nam", size: 296000, presets: [2, 4] },
  { folder: "models", name: "Clean twin.nam", size: 58000, presets: [] },
  { folder: "impulses", name: "4x12 V30.wav", size: 144000, presets: [2] },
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
    watchLibrary: () => stream(() => ({ presets, files, gear })),
    kinds: async () => ({ kinds }),
    add: (q) =>
      edit(() =>
        q.replace
          ? rig.chain.splice(find(q.replace), 1, block(q.kind, q.file))
          : rig.chain.splice(q.place, 0, block(q.kind, q.file)),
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
      }),
    save: (q) =>
      edit(() => {
        presets[q.place] = q.name;
        gear[q.place] = { kinds: rig.chain.map((b) => b.kind) };
        rig.preset = q.place;
        rig.changed = false;
      }),
    delete: (q) =>
      edit(() => {
        presets[q.place] = "";
        if (rig.preset === q.place) rig.preset = -1;
      }),
    renamePreset: (q) => {
      presets[q.place] = q.name;
      return wake();
    },
    movePreset: (q) => {
      const by = q.to < q.from ? -1 : 1;
      let free = q.from;
      for (let i = q.from + by; i !== q.to + by; i += by) {
        if (!presets[i]) continue;
        [presets[free], presets[i]] = [presets[i], presets[free]];
        [gear[free], gear[i]] = [gear[i], gear[free]];
        rig.preset = rig.preset === i ? free : rig.preset === free ? i : rig.preset;
        free = i;
      }
      return wake();
    },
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
