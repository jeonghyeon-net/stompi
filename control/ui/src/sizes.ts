/** Where the chain has its place: how large that is, and how it is used. */
export type Room = {
  width: number;
  height: number;
  line: number; // how high a line of a name is
  feet: boolean; // whether the blocks are foot switches, with a lamp under each
  framed: boolean; // whether one of the blocks has a frame
};
/** How blocks stand: one for all the chains that have the same size. */
export type Level = {
  rows: number;
  across: number;
  wide: number; // of the place of a block
  tall: number; // the gear at most
  broad: number; // the same to the side
  room: number; // for the gear, over the names
  lines: number; // of a name, or none
  letters: number; // how large those of a name are, as a share of the usual ones
  lane: number; // between two rows, for the cable
  high: number; // from one row to the next
};

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const largest = 380; // points that the gear is high
const legible = (framed: boolean) => (framed ? 40 : 26); // points of gear that make room for its name
const nameless = 0.4; // a name is worth more than larger gear
const least = 0.75; // of the usual size of a name: 9 points
/** How wide a name can be, on one line and on two: of all that the pedal has, in points at the usual size. */
const names = [124, 70];
const longest = 48; // blocks
/** What another size has to be worth, so that it does not change with every other block. */
const change = 1.5;
/** What the first row is worth where the controls of a block stand under the chain: they get the room of the others. */
const row = 0.15;
/** What is over the cable, and how high the gear is: parts of the room for the gear. */
export const [over, most] = [0.44, 0.875];
/** Left and right of the places, for the cable. */
export const side = (width: number) => (width < 360 ? 12 : 16);
/** How far a name stays from the end of its place. */
export const clear = (framed: boolean) => (framed ? 9 : 5);
/** What stands under the gear: its name, and its lamp. */
const below = ({ line, feet }: Room, { lines, letters }: Pick<Level, "lines" | "letters">) =>
  (lines ? lines * line * letters + 6 : 0) + (feet ? lamp * letters + 6 : 0);
/** How large a lamp is, beside names of the usual size. */
export const lamp = 10;

type Way = Level & { score: number };
/** Every way to use the room, the fewest places in a row first. */
function ways(room: Room) {
  const { width, height, line, feet, framed } = room;
  const inner = width - 2 * side(width);
  const [apart, lane] = framed ? [14, 20] : [6, 14];
  const usually = (12 * line) / 13;
  const all: Way[] = [];
  for (let across = 2; across <= inner / touch; across++)
    for (let rows = 1; rows * across < longest + across; rows++) {
      let best: Way | undefined;
      const wide = inner / across;
      const free = (height - lane * (rows - 1)) / rows;
      const add = (lines: number, letters: number, worth: number) => {
        const under = below(room, { lines, letters });
        const tall = Math.min(most * (free - under), usual * (wide - apart), largest);
        if (free < touch || tall < (lines ? legible(framed) : 12)) return;
        const score = tall * worth;
        if (score <= (best?.score ?? 0)) return;
        best = { rows, across, wide, tall, broad: 0, room: 0, lines, letters, lane, high: 0, score };
      };
      for (const [more, whole] of names.entries()) {
        const fits = ((wide - clear(framed)) / whole) * (12 / usually);
        // while the feet play, names are read from afar
        const sizes = feet ? [3, 2.5, 2, 1.75, 1.5, 1.25, 1, 0.85, least] : [1.25, 1, 0.9, 0.82, least];
        for (const size of sizes) if (size <= fits) add(more + 1, size, feet ? size ** 0.6 : Math.min(1, size));
      }
      add(0, 1, nameless);
      if (best) all.push(best);
    }
  return all;
}

/**
 * How the blocks stand in this room, for every number of them: a few sizes, each for as many as have room. A row never
 * has fewer places than with fewer blocks, and the gear is never larger. The first size is for all ordinary chains.
 */
export function levels(room: Room) {
  const all = ways(room);
  const holds = (way?: Way) => (way ? Math.min(longest, way.rows * way.across) : 0);
  const capacity = Math.max(0, ...all.map(holds));
  const first = Math.min(room.framed ? 12 : room.width < 360 ? 6 : 9, capacity);
  /** For each way the best that can come once it is full: the sum of what all numbers of blocks are worth. */
  const plans = new Map<Way | undefined, { sum: number; next?: Way }>();
  const plan = (way?: Way) => {
    // the last one scrolls, if it has to
    let best: { sum: number; next?: Way } = { sum: holds(way) < capacity ? Number.NEGATIVE_INFINITY : 0 };
    for (const next of all) {
      if (next.across < (way?.across ?? 0) || holds(next) <= holds(way)) continue;
      if (!way && holds(next) < first) continue;
      const score = Math.min(next.score, way?.score ?? next.score);
      let sum = (holds(next) - holds(way)) * Math.log(score) + (plans.get(next)?.sum ?? 0) - change;
      if (room.framed)
        for (let count = holds(way) + 1; count <= holds(next); count++)
          sum -= row * (Math.ceil(count / next.across) - 1);
      if (sum > best.sum - 1e-9) best = { sum, next };
    }
    plans.set(way, best);
  };
  for (const way of all.toReversed()) plan(way);
  plan();
  const found: { most: number; level: Level }[] = [];
  let tall = largest;
  for (let way = plans.get(undefined)?.next; way; way = plans.get(way)?.next) {
    tall = Math.min(tall, way.tall);
    found.push({ most: holds(way), level: arranged(way, tall, room) });
  }
  return (count: number) => (found.find(({ most }) => count <= most) ?? found.at(-1))?.level;
}

/** Gives what is left over to the lanes between the rows. */
function arranged(way: Level, tall: number, whole: Room): Level {
  const { rows, lane } = way;
  const room = tall / most;
  const under = below(whole, way);
  const loose = Math.min(24, Math.max(0, (whole.height - rows * (room + under) - lane * (rows - 1)) / rows));
  return { ...way, tall, broad: tall / usual, room, lane: lane + loose, high: room + under + lane + loose };
}
