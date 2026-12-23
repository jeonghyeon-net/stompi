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
  rows: number; // at most
  across: number;
  wide: number; // of the place of a block
  tall: number; // the gear at most
  broad: number; // the same to the side
  room: number; // for the gear, over the names
  lines: number; // of a name, or none
  under: number; // the gear: a name and a lamp
  letters: number; // how large those of a name are, as a share of the usual ones
  lane: number; // between two rows, for the cable
  high: number; // from one row to the next
  lamp: number; // how large that is
};

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const largest = 380; // points that the gear is high
const legible = 26; // points of gear that make room for its name
const nameless = 0.4; // a name is worth more than larger gear
const least = 0.75; // of the usual size of a name: 9 points, however large the text is
/** How wide a name can be, on one line and on two: of all that the pedal has, in points at the usual size. */
const names = [124, 70];
/** What a page has that shows no chain. */
export const none = {
  rows: 1,
  across: 8,
  wide: 44,
  tall: 44,
  broad: 44,
  room: 44,
  lines: 0,
  under: 0,
  letters: 1,
  lane: 14,
  high: 60,
  lamp: 0,
};
const longest = 48; // blocks
const many = 20; // blocks: with more of them the gear may get small at once
const usually = 12; // blocks at most: all these chains have one size, if it does not get too small
/** Places in a row over the controls: as many as show their names well, and as many as still can be read. */
const [clearly, full] = [80, 12];
/** How much larger the gear may be than with more blocks: more would be a leap when one comes. */
const step = 1.3;
/** The part of a size that another one keeps, so that it can do for both. */
const enough = 0.7;
/** What is over the cable, and how high the gear is: parts of the room for the gear. */
export const [over, most] = [0.44, 0.875];
/** Left and right of the places, for the cable. */
export const side = (width: number) => (width < 360 ? 12 : 16);
/** How far a name stays from the end of its place. */
export const clear = (framed: boolean) => (framed ? 9 : 5);

type Way = Level & { worth: number }; // of a point of its gear
/** The best use of the room with so many places. */
function way({ width, height, line, feet, framed }: Room, across: number, rows: number) {
  const wide = (width - 2 * side(width)) / across;
  const [apart, lane] = framed ? [14, 20] : [6, height < 340 ? 8 : 14];
  const free = (height - lane * (rows - 1)) / rows;
  if (wide < touch || free < touch) return;
  let best: Way | undefined;
  const add = (lines: number, letters: number, worth: number) => {
    const lamp = feet ? 10 * Math.max(1, letters) : 0;
    const under = (lines && lines * line * letters + 6) + (lamp && lamp + 6);
    const tall = Math.min(most * (free - under), usual * (wide - apart), largest);
    if (tall < (lines ? legible : 12) || (best && tall * worth <= best.tall * best.worth)) return;
    best = { rows, across, wide, tall, broad: 0, room: 0, under, lines, letters, lane, high: 0, lamp, worth };
  };
  for (const [more, whole] of names.entries()) {
    const fits = ((wide - clear(framed)) / whole) * (13 / line);
    // while the feet play, names are read from afar
    for (const share of feet ? [1, 0.8, 0.65, 0.5] : [1]) {
      const size = Math.min(feet ? 3 : 1, share * fits);
      if (size * line >= least * 13) add(more + 1, size, feet ? size ** 0.6 : size);
    }
  }
  add(0, 1, nameless);
  return best;
}
const holds = ({ rows, across }: Level) => rows * across;

/**
 * How the blocks stand in this room: a few sizes, each for as many as have a place. A row never has fewer places than
 * with fewer blocks, and the gear is never larger. The first size is for all ordinary chains.
 */
export function levels(room: Room) {
  const { width, feet, framed } = room;
  const all = Array.from({ length: longest }, (_, across) =>
    Array.from({ length: Math.ceil(longest / (across + 1)) }, (_, rows) => way(room, across + 1, rows + 1) ?? []),
  ).flat(2);
  const found: Way[] = [];
  const find = (count: number, among = all) => {
    const last = found.at(-1);
    const value = ({ tall, worth }: Way) => Math.min(tall, last?.tall ?? tall) * worth;
    return among
      .filter((way) => holds(way) >= count && way.across >= (last?.across ?? 0))
      .reduce<Way | undefined>((best, way) => (best && value(best) >= value(way) ? best : way), undefined);
  };
  const held = () => (found.length ? holds(found[found.length - 1]) : 0);
  const add = (way?: Way) => {
    if (way && holds(way) > held()) found.push({ ...way, tall: Math.min(way.tall, found.at(-1)?.tall ?? way.tall) });
  };
  if (feet) for (const count of [8, 12, 16, 20, 24, 32, 40, longest]) add(find(count));
  else {
    let among = all;
    if (framed) {
      // one row as long as that is possible: what is under it stays where it is
      const first = Math.min(full, Math.floor((width - 2 * side(width)) / clearly));
      const single = all.filter(({ rows, lines }) => rows === 1 && lines);
      const [some, more] = [first, full].map((count) => single.find(({ across }) => across === count));
      add(some);
      if (some && more && more.tall > enough * some.tall) add(more);
      among = all.filter(({ rows, across }) => rows > 1 && (across === first || across >= full));
    } else {
      const [some, more] = [find(8), find(usually)];
      add(some && more && more.tall < enough * some.tall ? some : more);
    }
    if (held() < usually) add(find(usually, among));
    for (let next = find(held() + 1, among); next && held() < longest; next = find(held() + 1, among)) add(next);
    for (let place = found.length - 2; place >= 0; place--)
      if (holds(found[place]) < many) found[place].tall = Math.min(found[place].tall, step * found[place + 1].tall);
  }
  return found.map((way) => arranged(way, room));
}

/** Gives what is left over to the lanes between the rows. */
function arranged(way: Level, { height }: Room): Level {
  const { rows, lane, tall, under } = way;
  const room = tall / most;
  const loose = Math.min(24, Math.max(0, (height - rows * (room + under) - lane * (rows - 1)) / rows));
  return { ...way, broad: tall / usual, room, lane: lane + loose, high: room + under + lane + loose };
}
