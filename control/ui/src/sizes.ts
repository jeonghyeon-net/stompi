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
  top: number; // over the first row
  high: number; // from one row to the next
};

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const largest = 380; // points that the gear is high
const legible = 30; // points of gear that make room for its name
const nameless = 0.62; // names are worth it, until the gear is less than this of what it would be without them
const step = 1.1; // times as large as with one more block is the gear at most
const longest = 64; // blocks
/** What is over the cable, and how high the gear is: parts of the room for the gear. */
export const [over, most] = [0.44, 0.875];
export const side = (width: number) => (width < 360 ? 6 : 16); // left and right of the places, for the cable
/** How far a name stays from the end of its place. */
export const clear = (framed: boolean) => (framed ? 9 : 5);

/** Every way to use the room. */
function ways({ width, height, line, lamp, framed }: Room) {
  const inner = width - 2 * side(width);
  const [apart, least] = framed ? [14, 22] : [6, 14];
  const all: (Level & { score: number })[] = [];
  for (let rows = 1; rows <= 12; rows++)
    for (let across = 2; across <= inner / touch; across++) {
      const wide = inner / across;
      const free = (height - least * (rows - 1)) / rows - lamp;
      const add = (lines: number, letters: number) => {
        const label = lines ? lines * line * letters + 6 : 0;
        const tall = Math.min(most * (free - label), usual * (wide - apart), largest);
        if (tall < (lines ? legible : 12)) return;
        const score = tall * (lines ? 1 : nameless);
        all.push({ rows, across, wide, tall, broad: 0, room: 0, lines, letters, lane: least, top: 0, high: 0, score });
      };
      const name = (wide - clear(framed)) / line; // how wide a name can be
      if (wide > 150) add(1, 1.25);
      else if (name > 6.8) add(1, 1);
      else {
        if (name > 5.4) add(1, 0.84);
        if (name > 3.6) add(2, name > 5.4 ? 1 : 0.84);
      }
      add(0, 1);
    }
  return all;
}

/**
 * How the blocks stand in this room, for every number of them. The gear is as large with few blocks as with an ordinary
 * chain, and then a little smaller at a time: nobody shall see it shrink because one more came. The first row keeps its
 * place, and more of them come below it.
 */
export function levels(room: Room) {
  const all = ways(room);
  const ordinary = room.framed ? 12 : 9;
  const wanted: number[] = [];
  for (let count = 1; count <= longest; count++) {
    const best = all
      .filter(({ rows, across }) => rows * across >= Math.max(count, ordinary))
      .reduce((best, way) => (way.score > best.score ? way : best), { score: 0, tall: 0 });
    wanted.push(Math.min(best.tall, wanted.at(-1) ?? largest));
  }
  const found: Level[] = [];
  let last: Level | undefined;
  for (let count = longest; count > 0; count--) {
    const now = wanted[count - 1];
    if (!now) continue;
    const grows = !last || (count >= ordinary && now > 1.05 * last.tall);
    const tall = !last ? now : grows ? Math.min(now, step * last.tall) : last.tall;
    const way = nicest(
      all.filter((way) => way.rows * way.across >= count),
      tall,
      last?.tall ?? 0,
    );
    if (!last || grows || said(way) > said(last)) last = arranged(way, Math.min(tall, way.tall), room);
    found[count] = last;
  }
  return (count: number) => found[Math.max(1, count)] ?? found.at(-1);
}

/** How well names can be read. */
const said = ({ lines, letters }: Level) => (lines ? Math.min(1, letters) : 0);
/**
 * The way for gear of a size that has the best names, and then the fewest rows. Names may cost a little of the size, but
 * not so much that it is smaller than with one more block.
 */
function nicest(all: Level[], tall: number, least: number) {
  const named = all.filter((way) => way.lines && way.tall > Math.max(0.93 * tall, least - 0.01));
  const some = named.length ? named : all.filter((way) => way.tall > tall - 0.01);
  const lost = (way: Level) => Math.max(0, tall - way.tall);
  return some.sort(
    (one, other) =>
      said(other) - said(one) || lost(one) - lost(other) || one.rows - other.rows || one.across - other.across,
  )[0];
}

/** Gives what is left over to the lanes between the rows. */
function arranged(way: Level, tall: number, { height, line, lamp }: Room): Level {
  const { rows, lines, letters, lane } = way;
  const room = tall / most;
  const label = (lines ? lines * line * letters + 6 : 0) + lamp;
  const loose = Math.min(24, Math.max(0, (height - rows * (room + label) - lane * (rows - 1)) / (rows + 1)));
  const high = room + label + lane + loose;
  return { ...way, tall, broad: tall / usual, room, lane: lane + loose, top: loose, high };
}
