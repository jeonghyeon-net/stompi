/** Where the chain has its place: how large that is, and how it is used. */
export type Room = {
  width: number;
  height: number;
  line: number; // how high a line of a name is
  feet: boolean; // whether the blocks are foot switches, with a lamp under each
  framed: boolean; // whether one of the blocks has a frame
};
/** How blocks stand. */
export type Level = {
  rows: number; // that are in sight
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
const value = ({ tall, worth }: Way) => tall * worth;
const numbers = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, index) => from + index);

/** Points that a place on the board of a phone is wide, about. There are never fewer than four in a row. */
const place = 95;
const [few, fewer] = [7, 4];
/** So much of the largest gear is enough where that gives more places. */
const nearly = 0.88;

/**
 * How all chains stand on the board: the same for one block and for as many as there can be, so that nothing changes its
 * size when one comes or goes. Two rows are always in sight, and more where they have room.
 */
export function board(room: Room): Level {
  const usable = room.width - 2 * side(room.width);
  const across = Math.max(fewer, Math.round(usable / place));
  const of = (rows: number) =>
    (room.framed ? numbers(few, Math.max(few, Math.floor(usable / touch))) : [across]).flatMap(
      (across) => way(room, across, rows) ?? [],
    );
  const ways = of(2).length ? of(2) : of(1);
  if (!ways.length) return none;
  const enough = nearly * Math.max(...ways.map(value));
  const all = room.framed ? ways : [...ways, ...numbers(3, 8).flatMap(of)];
  const best = all.filter((way) => value(way) >= enough);
  return arranged(best[best.length - 1], room);
}

/** How blocks stand while the feet play: a few sizes, each for as many as have a place. */
export function levels(room: Room) {
  const all = numbers(fewer, longest).flatMap((across) =>
    numbers(1, Math.ceil(longest / across)).flatMap((rows) => way(room, across, rows) ?? []),
  );
  const found: Way[] = [];
  const holds = ({ rows, across }: Level) => rows * across;
  for (const count of [8, 12, 16, 20, 24, 32, 40, longest]) {
    const last = found.at(-1);
    if (last && holds(last) >= count) continue;
    const worth = (way: Way) => Math.min(way.tall, last?.tall ?? way.tall) * way.worth;
    const best = all
      .filter((way) => holds(way) >= count && way.across >= (last?.across ?? 0))
      .reduce<Way | undefined>((best, way) => (best && worth(best) >= worth(way) ? best : way), undefined);
    if (best) found.push({ ...best, tall: Math.min(best.tall, last?.tall ?? best.tall) });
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
