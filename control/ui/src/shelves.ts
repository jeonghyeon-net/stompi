import { boxes } from "./boxes";
import { speakerCabinet } from "./names";

/** The parts of each group, and what is in them: what most players reach for comes first. */
const sorted: Record<string, Record<string, string>> = {
  dynamics: {
    Compressors:
      "compressor optical-compressor transistor-compressor sustainer multi-band-compressor upward-compressor limiter",
    Gates: "noise-gate expander",
    "Shape of the note": "swell transient tamer",
  },
  drive: {
    Boost: "boost treble",
    Overdrive: "overdrive gold blues tube warm-drive british-crunch split feedback-drive",
    Distortion: "distortion rodent metal chainsaw torn-speaker recorder-drive",
    Fuzz: "face fuzz octave-fuzz biting-fuzz reed-fuzz gated doom-fuzz",
    Bass: "growl bass-driver pulse-fuzz sub-fuzz",
    Wild: "crusher folder plasma",
  },
  amplifier: {
    Clean: "clean black-panel jazz bold solid",
    Crunch: "crunch chime tweed pentode small garage vintage fuzzy",
    "High gain": "lead modern hard-rock smooth-lead graphic-lead dry scooped doom",
    Bass: "deep flip-top clear-bass slap parallel-bass studio-channel",
  },
  equalizer: { "": "graphic-equalizer parametric-equalizer tilt exciter pickup" },
  filter: {
    Wah: "wah auto-wah talk-box sequencer",
    "Other instruments": "acoustic resonator-guitar banjo sitar bowed-strings muted-strings",
    "Synthesizers and machines": "ladder wave-synthesizer comb vocoder radio",
  },
  modulation: {
    Chorus: "chorus bucket-chorus studio-chorus dimension ensemble",
    Phaser: "phaser vibe twin-phaser touch-phaser random-phaser barber",
    Flanger: "flanger jet",
    Tremolo: "tremolo harmonic tube-tremolo slicer panner",
    "Rotary and vibrato": "rotary vibrato warble",
    Wild: "ring frequency",
  },
  pitch: {
    "Octaves and voices": "octaver polyphonic-octave shifter bend harmony detune twelve",
    "Keys and synthesizers": "synthesizer chord-synthesizer organ bells choir theremin game-console",
    "Freeze and chop": "freeze arpeggio glitch",
  },
  delay: {
    Everyday: "delay analog tape ping-pong dual ducking multi-tap",
    "Old machines": "drum-echo oil-can dub-echo tape-loop rack-delay low-fidelity-delay",
    "Clouds and patterns": "dream crystals reverse filter-delay prism-delay raindrops stutter",
  },
  reverb: {
    "Springs, plates and rooms": "spring plate room reverb church slap-room",
    "Shape of the tail": "ducked-reverb gated-reverb reverse-reverb pulse-reverb low-fidelity-reverb",
    Clouds: "shimmer bloom cloud-reverb swarm snowfall choir-reverb melting-reverb open-piano fuzz-reverb",
  },
  utility: { "": "looper level hum feedback-stopper stereo widener" },
};
const places = new Map(
  Object.values(sorted)
    .flatMap((parts) => Object.entries(parts))
    .flatMap(([title, kinds]) => kinds.split(" ").map((kind) => ({ title, kind })))
    .map(({ title, kind }, rank) => [kind, { title, rank }]),
);

/** Where a kind stands in its group. One that the app does not know yet comes last. */
export const place = (kind: string, box?: number) =>
  kind === speakerCabinet
    ? { title: boxes().find((one) => one.box === box)?.bass ? "Bass" : "Guitar", rank: 0 }
    : (places.get(kind) ?? { title: "More", rank: places.size });
