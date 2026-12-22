import type { Block } from "./gen/rig_pb";
import { parameters, speakerCabinet } from "./names";
import { kind } from "./state";
import { value } from "./turn";

/** What to expect of a cabinet, by the pedal's name for it. */
const sounds: Record<string, string> = {
  "1x8": "Small and boxy, as in a practice amp",
  "1x10": "Punchy and clear, a small combo",
  "1x12 open": "Airy and loose, a combo with an open back",
  "1x12 closed": "Dark and tight for its size",
  "2x10 open": "Quick and sparkling, open back",
  "2x12 open": "Wide cleans with full middles, open back",
  "2x12 alnico": "Chimes, and turns sweet when pushed",
  "2x12 closed": "Warm and focused, closed back",
  "4x10 open": "Glassy and snappy, open back",
  "4x12 bright": "Cuts through a band, closed back",
  "4x12 vintage": "Warm and woody, closed back",
  "4x12 scooped": "Deep lows and hard highs, for metal",
  "2x10 tweeter": "For bass: quick, with a tweeter on top",
  "4x10 horn": "For bass: punch, and a horn for the attack",
  "8x10 bass": "For bass: the big one, a wall of growl",
  "1x15 bass": "For bass: round and deep",
  "2x15 bass": "For bass: deep and wide",
  "1x18 bass": "For bass: the lowest lows",
};
const forBass = (name: string) => /bass|tweeter|horn/.test(name);

const type = () => kind(speakerCabinet)?.params.find(({ name }) => name === parameters.speakers);
export const boxPlace = () => kind(speakerCabinet)?.params.findIndex(({ name }) => name === parameters.speakers) ?? -1;

/** The built-in cabinets, which are one kind of block for the pedal: small ones first, those for a bass last. */
export const boxes = () =>
  (type()?.choices ?? [])
    .map((name, box) => {
      const [count = 0, size = 0] = name.match(/\d+/g)?.map(Number) ?? [];
      return {
        box,
        title: name.replace(/(^| )\p{L}/gu, (letter) => letter.toUpperCase()),
        about: sounds[name] ?? "Speakers and a microphone",
        bass: forBass(name),
        rank: (forBass(name) ? 1e6 : 0) + 100 * count + size,
      };
    })
    .sort((one, other) => one.rank - other.rank);

/** The picture of the cabinet that a name tells of, "1x12 open back", or of any. */
export function boxNamed(name: string) {
  const [, count, size] = name.match(/(\d)\s*x\s*(\d+)/i) ?? [];
  const fitting = boxes().filter(({ title }) => title.startsWith(`${count}x${size} `));
  const words = name.toLowerCase().split(/\W+/);
  const alike = (title: string) =>
    title
      .toLowerCase()
      .split(" ")
      .filter((word) => words.includes(word)).length;
  const [best] = fitting.sort((one, other) => alike(other.title) - alike(one.title));
  return best ? `${speakerCabinet}-${best.box}` : speakerCabinet;
}

/** Which cabinet a block is. */
export const box = (block?: Block) =>
  block?.kind === speakerCabinet && type() ? Math.round(value(block, boxPlace())) : undefined;

/** The one that a new block is. */
export const firstBox = () => type()?.defaultValue;
