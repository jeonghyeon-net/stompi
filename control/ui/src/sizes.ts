/** Where the chain has its place: how large that is, and how it is used. */
export type Room = {
  width: number;
  height: number;
  line: number; // how high a line of a name is
  lamp: number; // what a lamp under the gear takes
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
const legible = 30; // points of gear that make room for its name
const nameless = 0.62; // names are worth it, until the gear is less than this of what it would be without them
const small = 0.9; // the same for names in small letters
const longest = 48; // blocks
/** What is over the cable, and how high the gear is: parts of the room for the gear. */
export const [over, most] = [0.44, 0.875];
/** Left and right of the places, for the cable. */
export const side = (width: number) => (width < 360 ? 12 : 16);
/** How far a name stays from the end of its place. */
export const clear = (framed: boolean) => (framed ? 9 : 5);

type Way = Level & { score: number };
/** Every way to use the room, the fewest places in a row first. */
function ways({ width, height, line, lamp, framed }: Room) {
  const inner = width - 2 * side(width);
  const [apart, least] = framed ? [14, 22] : [6, 14];
  const all: Way[] = [];
  for (let across = 2; across <= inner / touch; across++)
    for (let rows = 1; rows * across < longest + across; rows++) {
      let best: Way | undefined;
      const wide = inner / across;
      const free = (height - least * (rows - 1)) / rows - lamp;
      const add = (lines: number, letters: number, worth: number) => {
        const label = lines ? lines * line * letters + 6 : 0;
        const tall = Math.min(most * (free - label), usual * (wide - apart), largest);
        if (free < touch || tall < (lines ? legible : 12)) return;
        const score = tall * worth;
        if (score <= (best?.score ?? 0)) return;
        best = { rows, across, wide, tall, broad: 0, room: 0, lines, letters, lane: least, high: 0, score };
      };
      const name = (wide - clear(framed)) / line; // how wide a name can be
      if (wide > 150) add(1, 1.25, 1);
      else {
        if (name > 6.8) add(1, 1, name > 7.1 ? 1 : small);
        if (name > 5.4) add(2, 1, 1);
        else if (name > 3.6) add(2, 0.84, small);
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
  const first = Math.min(room.framed ? 12 : 9, capacity);
  /** For each way the best that can come once it is full: the sum of what all numbers of blocks are worth. */
  const plans = new Map<Way | undefined, { sum: number; next?: Way }>();
  const plan = (way?: Way) => {
    // the last one scrolls, if it has to
    let best: { sum: number; next?: Way } = { sum: holds(way) < capacity ? Number.NEGATIVE_INFINITY : 0 };
    for (const next of all) {
      if (next.across < (way?.across ?? 0) || holds(next) <= holds(way)) continue;
      if (!way && holds(next) < first) continue;
      const score = Math.min(next.score, way?.score ?? next.score);
      const sum = (holds(next) - holds(way)) * Math.log(score) + (plans.get(next)?.sum ?? 0);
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

/** Gives what is left over to the lanes between the rows, and below the last one: the first keeps its place. */
function arranged(way: Level, tall: number, { height, line, lamp }: Room): Level {
  const { rows, lines, letters, lane } = way;
  const room = tall / most;
  const label = (lines ? lines * line * letters + 6 : 0) + lamp;
  const loose = Math.min(24, Math.max(0, (height - rows * (room + label) - lane * (rows - 1)) / rows));
  const high = room + label + lane + loose;
  return { ...way, tall, broad: tall / usual, room, lane: lane + loose, high };
}
