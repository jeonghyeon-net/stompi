/** Names of the pedal's program that the app gives a look, or a hand, of its own. */

export const parametricEqualizer = "parametric-equalizer";
export const graphicEqualizer = "graphic-equalizer";
export const speakerCabinet = "speaker-cabinet";
export const looper = "looper";
export const neuralAmpModeler = "neural-amp-modeler";
export const response = "impulse-response";
export const responseReverb = "impulse-response-reverb";

/** What a foot would move, by kind. */
export const foot: Record<string, string> = { wah: "pedal", bend: "position" };

export const parameters = {
  speakers: "type",
  microphone: "microphone",
  position: "position",
  distance: "distance",
  angle: "angle",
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

/** Boards to begin with. */
export const starters = [
  { title: "Clean", kinds: ["compressor", "clean", "speaker-cabinet", "room"] },
  { title: "Crunch", kinds: ["overdrive", "crunch", "speaker-cabinet", "spring"] },
  { title: "Lead", kinds: ["noise-gate", "lead", "speaker-cabinet", "tape", "plate"] },
  { title: "Ambient", kinds: ["chime", "speaker-cabinet", "chorus", "dream", "shimmer"] },
];
