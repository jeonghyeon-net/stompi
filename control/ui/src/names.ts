/** Names of the pedal's program that the app gives a look, or a hand, of its own. */

export const parametricEqualizer = "parametric";

export const parameters = {
  sync: "sync", // all that begin so hold notes
  speakers: "type",
  microphone: "microphone",
  position: "position",
  distance: "distance",
  angle: "angle",
  speed: "speed",
};

export const bands = [
  { shape: "cut", frequency: "cut1", above: false },
  { shape: "shelf", frequency: "frequency1", gain: "gain1", above: true },
  { shape: "bell", frequency: "frequency2", gain: "gain2", width: "q2", above: true },
  { shape: "bell", frequency: "frequency3", gain: "gain3", width: "q3", above: true },
  { shape: "shelf", frequency: "frequency4", gain: "gain4", above: false },
  { shape: "cut", frequency: "cut2", above: true },
];

/** The gear that stands for each group. */
export const emblems: Record<string, string> = {
  dynamics: "compressor",
  drive: "overdrive",
  amp: "tweed",
  cabinet: "speaker",
  eq: "eq",
  filter: "autowah",
  modulation: "chorus",
  pitch: "octaver",
  delay: "analog",
  reverb: "spring",
  utility: "looper",
};

export const groupTitles: Record<string, string> = { eq: "EQ" };

/** Boards to begin with. */
export const starters = [
  { title: "Clean", kinds: ["compressor", "clean", "speaker", "room"] },
  { title: "Crunch", kinds: ["overdrive", "crunch", "speaker", "spring"] },
  { title: "Lead", kinds: ["gate", "lead", "speaker", "tape", "plate"] },
  { title: "Ambient", kinds: ["chime", "speaker", "chorus", "dream", "shimmer"] },
];
