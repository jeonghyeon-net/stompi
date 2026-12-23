/** Names of the pedal's program that the app gives a look, or a hand, of its own. */

export const parametricEqualizer = "parametric-equalizer";
export const graphicEqualizer = "graphic-equalizer";
export const speakerCabinet = "speaker-cabinet";
export const looper = "looper";
export const neuralAmpModeler = "neural-amp-modeler";
export const response = "impulse-response";
export const responseReverb = "impulse-response-reverb";

/** The names that two lines on the board have no room for. */
export const brief: Record<string, string> = { "Impulse Response Reverb": "Response Reverb" };

/** What a foot would move, by kind. */
export const foot: Record<string, string> = { wah: "pedal", bend: "position" };

export const parameters = {
  speakers: "type",
  microphone: "microphone",
  position: "position",
  distance: "distance",
  angle: "angle",
  second: "second",
  delay: "delay",
  drive: "drive",
  room: "room",
  balance: "balance",
  speed: "speed",
  loop: "loop",
};

export const bands = [
  { shape: "cut", frequency: "cut1", above: false },
  { shape: "shelf", frequency: "frequency1", gain: "gain1", above: true },
  { shape: "bell", frequency: "frequency2", gain: "gain2", width: "quality2", above: true },
  { shape: "bell", frequency: "frequency3", gain: "gain3", width: "quality3", above: true },
  { shape: "shelf", frequency: "frequency4", gain: "gain4", above: false },
  { shape: "cut", frequency: "cut2", above: true },
];

/** What a cabinet has of the second microphone too. */
export const ofSecond = (name: string) => `second-${name}`;

/** The switch between the microphones tells whose it is, and the delay belongs to both. */
export const titles: Record<string, string> = {
  "second-position": "Position",
  "second-distance": "Distance",
  "second-angle": "Angle",
  "second-delay": "Delay of 2",
};

/**
 * The controls that come first, where the pedal keeps them in another order: what players look for side by side, and
 * the switches that others depend on.
 */
export const orders: Record<string, string[]> = {
  "tape-loop": ["record", "bars"],
  bend: ["auto"],
  sitar: ["scale"],
  "twin-phaser": ["sweep"],
  "bucket-chorus": ["mode"],
  [speakerCabinet]: ["angle", "second-angle", "room", "drive", "level", "low", "high", "balance", "second-delay"],
  [neuralAmpModeler]: ["input", "gate", "tight", "bass", "middle", "treble", "presence", "mix", "level"],
};

/** From the guitar to the end: where a new block goes among the others. */
export const flow = [
  "filter",
  "pitch",
  "dynamics",
  "drive",
  "amplifier",
  "cabinet",
  "equalizer",
  "modulation",
  "delay",
  "reverb",
  "utility",
];

/** What TONE3000 has more of, by group: how to call it, and its gear there. */
export const captured: Record<string, { title: string; gears: string[] }> = {
  drive: { title: "pedals", gears: ["pedal"] },
  amplifier: { title: "amps", gears: ["amp", "amp-cab"] },
  cabinet: { title: "cabinets", gears: ["cab"] },
  reverb: { title: "rooms", gears: ["space"] },
  dynamics: { title: "studio gear", gears: ["outboard"] },
};

/** Boards to begin with. */
export const starters = [
  { title: "Clean", kinds: ["compressor", "clean", "speaker-cabinet", "room"] },
  { title: "Crunch", kinds: ["crunch", "speaker-cabinet", "spring"] },
  { title: "Lead", kinds: ["noise-gate", "lead", "speaker-cabinet", "tape", "plate"] },
  { title: "Ambient", kinds: ["clean", "speaker-cabinet", "chorus", "dream", "shimmer"] },
];
