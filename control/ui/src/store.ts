import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { createEffect, createRoot, createSignal, on, untrack } from "solid-js";
import { boxPlace } from "./boxes";
import { prefer } from "./favorites";
import { treadle, trod } from "./feet";
import type { Block, File, FileSchema } from "./gen/rig_pb";
import { doing, heir, inherits, quietly, type Step, settled, waits } from "./history";
import { setJoining, setTab } from "./layers";
import { called, plays } from "./look";
import { flow } from "./names";
import { bare, parted, player, shelf } from "./packs";
import { until } from "./sorting";
import { act, group, kind, library, parting, partNow, rig, rigState, say, time, toast, told, wifiState } from "./state";
import { type Creator, getModel, type Model, renew, sleep, type Tone, token } from "./tone3000";
import { chain, darkly, turn, value } from "./turn";

/** What TONE3000 has: how people call it, where the pedal keeps it, and how its files end. */
export const formats: Record<string, { title: string; folder?: string; end?: string }> = {
  nam: { title: "Neural Amp Modeler", folder: "models", end: ".nam" },
  ir: { title: "Impulse response", folder: "impulses", end: ".wav" },
  "aida-x": { title: "AIDA-X", folder: "models", end: ".json" },
  proteus: { title: "Proteus", folder: "models", end: ".json" },
  "aa-snapshot": { title: "AA Snapshot" }, // a closed format of one company, which nothing else plays
};
/** What a file is in short, by the architecture of a Neural Amp Modeler model or its format. */
export const sort = (of: string) =>
  ({ "1": "A1", "2": "A2", custom: "Custom" })[of] ?? formats[of]?.title ?? formats.nam.title;

/** The format of a file on the pedal. */
export const formatOf = ({ folder, source }: File) => {
  const known = source?.architecture ?? "";
  return folder === "impulses" ? "ir" : known in formats ? known : "nam";
};

/** Where on the board something is wanted: in place of a block, at a place, or where it usually goes. */
export type Where = { place?: number; replace?: number; id?: number }; // of a block that was removed
export const [waiting, setWaiting] = createSignal<Where>();
/** The tones and creators on top of each other: the last one shows, and back leads to the one before. */
export const [trail, setTrail] = createSignal<(number | Creator)[]>([]);
export const back = () => setTrail(trail().slice(0, -1));
/** What the lists told of the tones that were opened. */
export const glimpses = new Map<number, Tone>();
export const [store, setStore] = createSignal(true); // or what the pedal has
export const [arriving, setArriving] = createSignal<number[]>([]);

type Playing = { kind: string; file: string };
/** What a block is for a player: a captured pedal is a pedal, whatever plays it. */
const role = (block: Playing) => plays(block)?.pack.group ?? kind(block.kind)?.group ?? "";
const rank = (role: string) => flow.indexOf(group(role));

/** Where players put something: with the fewest blocks on the wrong side of it, and as late as that allows. */
function fitting(it: string) {
  const mine = rank(it);
  const wrong = (place: number) =>
    chain.filter((block, index) => (index < place ? rank(role(block)) > mine : rank(role(block)) < mine)).length;
  return Array.from({ length: chain.length + 1 }, (_, place) => place).reduce((best, place) =>
    wrong(place) <= wrong(best) ? place : best,
  );
}

/** The block under the hand, and whether its page is open. */
export const [chosen, setChosen] = createSignal<number>();
export const [editing, setEditing] = createSignal(false);
/** The block that was chosen last in each preset. A preset that is loaded again may have other numbers. */
const opened = new Map<number, { id: number; kind: string; at: number }>();
createRoot(() => {
  const keep = () => {
    const { chain: blocks = [], preset = -1 } = untrack(rigState) ?? {};
    const at = blocks.findIndex(({ id }) => id === untrack(chosen));
    if (at >= 0) opened.set(preset, { id: blocks[at].id, kind: blocks[at].kind, at });
  };
  createEffect(on(chosen, keep, { defer: true }));
  let last: { preset: number; ids: string } | undefined;
  createEffect(
    on(rigState, (state) => {
      if (!state) return;
      const now = { preset: state.preset, ids: state.chain.map(({ id }) => id).join() };
      const [before, was] = [last, opened.get(state.preset)];
      last = now;
      if (!before || before.preset === now.preset) return;
      if (before.ids === now.ids) return keep(); // the same board, at another place
      setEditing(false);
      const same = (block: Block | undefined) => !!block && block.kind === was?.kind;
      const block =
        state.chain.find((block) => block.id === was?.id && same(block)) ??
        (was && same(state.chain[was.at]) ? state.chain[was.at] : state.chain.find(same));
      setChosen((block ?? state.chain[0])?.id);
    }),
  );
});
/** The list of what can be added is open: for another in place of a block, for a place, or to show a tone. */
export const [picking, setPicking] = createSignal<{ replace?: Block; place?: number; show?: string }>();
/** Leads to where a tone can be put on the board. */
export function lead(tone: string) {
  setEditing(false);
  setTab("board");
  setPicking({ show: tone });
}

/** What is on its way to the board, when the pedal takes its time. */
export const [coming, setComing] = createSignal<Where & { kind: string; file: string; box?: number }>();

type Settled = Pick<Block, "kind" | "file" | "values" | "on">;
/** What a block is, whatever happens to it. */
export const kept = (block: Block): Settled => {
  const { kind, file, on } = block;
  return { kind, file, on, values: block.values.map((_, index) => value(block, index)) };
};

let last: Promise<unknown> = Promise.resolve();
let placing = last; // the last one that got a place
/** What needs a place among the others waits until those before it have theirs, and until what goes is gone. */
function inTurn<Result>(go: () => Promise<Result>) {
  const mine = last.then(go);
  last = placing = mine.catch(() => {});
  return mine;
}

async function bring(kind: string, where: Where, file: string, box: number | undefined, as: string) {
  const known = new Set(chain.map(({ id }) => id));
  const before = chain.find(({ id }) => id === where.replace);
  if (before?.kind === kind && box !== undefined) {
    quietly(() => turn(before, boxPlace(), box));
    return before;
  }
  const to = { id: where.id, ...(before ? { replace: before.id } : { place: where.place ?? fitting(as) }) };
  const again = before?.kind === kind && !!file;
  const late = setTimeout(() => setComing({ kind, file, box, ...to }), 300);
  const done = await act(() => (again ? rig.choose({ id: before.id, file }) : rig.add({ kind, file, ...to })));
  const arrived = () =>
    chain.find((block) => (again ? block.id === before.id && block.file === file : !known.has(block.id)));
  if (done) await until(rigState, arrived); // which may come after the answer
  clearTimeout(late);
  setComing();
  if (!done) return;
  const block = arrived();
  if (before || block) setChosen(block?.id);
  if (block && box !== undefined) quietly(() => turn(block, boxPlace(), box));
  return block;
}

/**
 * Puts something on the board, and returns its block. One that only plays another file keeps its settings, and
 * another cabinet its microphone.
 */
export async function add(kind: string, where: Where, file = "", box?: number, as = role({ kind, file })) {
  const before = chain.find(({ id }) => id === where.replace);
  const was = before && kept(before);
  let block: Block | undefined;
  const ways = ({ id }: Block) => {
    if (!before || !was) return asNew(id);
    if (id !== before.id) return asOther(id, before.id, was);
    if (file && was.file !== file) return asFile(id, was.file, file);
    const go = (to: number) => () => turn({ id: heir(id) }, boxPlace(), to);
    return { back: go(was.values[boxPlace()]), again: go(box ?? 0) };
  };
  await doing(async () => {
    block = await inTurn(() => bring(kind, where, file, box, as));
    // with an expression pedal under the foot, a new wah listens to that
    const choice = block && before?.kind !== kind && trod() ? treadle(block)?.choice : undefined;
    if (block && choice) quietly(() => turn(block as Block, choice.knob, choice.to));
    return block && ways(block);
  }).done;
  return block;
}

const find = (id: number) => chain.find((block) => block.id === heir(id));
/** The place after those that were before a block, whichever of them are there now. */
const after = (those: number[], but?: number) => {
  const others = chain.map(({ id }) => id).filter((id) => id !== but);
  return 1 + Math.max(-1, ...those.map((id) => others.indexOf(heir(id))));
};
/** A block that went back to where it was: the board brings it into sight. */
export const [sought, seek] = createSignal<{ id: number }>();
/** Those that stand before a block. */
const before = (block: Block) => chain.slice(0, chain.indexOf(block)).map(({ id }) => id);
/** What was put on the board goes off it, and comes back as it was then. */
function asNew(id: number) {
  let last: { was: Settled; those: number[] } | undefined;
  const back = () => {
    const block = find(id);
    if (block) last = { was: kept(block), those: before(block) };
    return drop(heir(id));
  };
  const again = async () => {
    const now = last;
    return now && !!(await put(now.was, () => ({ place: after(now.those) }), id));
  };
  return { back, again };
}
/** What took the place of another block goes for that. */
function asOther(id: number, before: number, was: Settled) {
  const block = find(id);
  let now = block && kept(block);
  const back = async () => {
    const block = find(id);
    if (block) now = kept(block);
    return !!(await put(was, () => ({ replace: heir(id) }), before));
  };
  return { back, again: async () => now && !!(await put(now, () => ({ replace: heir(before) }), id)) };
}
const asFile = (id: number, was: string, now: string) => ({
  back: () => act(() => rig.choose({ id: heir(id), file: was })),
  again: () => act(() => rig.choose({ id: heir(id), file: now })),
});

/** Gives a block the settings that another one had. */
async function become(block: Block, { values, on }: Pick<Settled, "values" | "on">) {
  quietly(() =>
    values.forEach((to, index) => {
      if (to !== value(block, index)) turn(block, index, to);
    }),
  );
  return block.on === on || act(() => rig.switch({ id: block.id, on }));
}

/** Puts a block on the board as it was: with its file, its settings, and on or off. It may be one that was there. */
async function put({ kind, file, values, on }: Settled, where: () => Where, before?: number) {
  const come = async () => {
    const twin = await bring(kind, { ...where(), id: before }, file, undefined, "");
    if (!twin) return;
    if (before !== undefined) inherits(before, twin.id);
    await become(twin, { values, on });
    return twin;
  };
  return inTurn(() => (on ? come() : darkly(come)));
}

/** Has a block play another file of its tone. */
export async function choose({ id, file: was }: Block, file: string) {
  await doing(async () => (await act(() => rig.choose({ id, file }))) && asFile(id, was, file)).done;
}

/** Puts a block at another place among the others. */
export async function move(id: number, to: number) {
  const from = chain.findIndex((block) => block.id === id);
  if (from === to || from < 0) return false;
  const others = chain.map((block) => block.id).filter((other) => other !== id);
  const go = (place: number) =>
    inTurn(async () => {
      const now = heir(id);
      const there = after(others.slice(0, place), now);
      if (!(await act(() => rig.move({ id: now, place: there })))) return false;
      await until(rigState, () => chain[there]?.id === now);
      return true;
    });
  const show = (place: number) => async () => {
    if (!(await go(place))) return false;
    setChosen(heir(id));
    seek({ id: heir(id) });
  };
  return doing(async () => (await go(to)) && { back: show(from), again: show(to) }).done;
}

/** What was copied, for this board or another one. */
export const [copied, setCopied] = createSignal<{ block: Settled; title: string }>();
export function copy(block: Block) {
  setCopied({ block: kept(block), title: called(block) });
  say(`${called(block)} is copied.`);
}
async function another(block: Settled, place: number) {
  await doing(async () => {
    const twin = await put(block, () => ({ place }));
    if (!twin) return;
    setChosen(twin.id);
    return asNew(twin.id);
  }).done;
}
export const paste = (place: number) => {
  const what = copied();
  return what && another(what.block, place);
};
export const duplicate = (block: Block) => another(kept(block), chain.indexOf(block) + 1);

const sorted = "sorted the board";
/** Whether somebody knows how to move and remove a block, because it was done. */
const [knows, setKnows] = createSignal(!!localStorage.getItem(sorted));
export const known = knows;
export function setKnown() {
  localStorage.setItem(sorted, "yes");
  setKnows(true);
}

/** The blocks that are on their way off the board. */
export const [going, setGoing] = createSignal<number[]>([]);

/** Takes a block off the board, once that is ready for it, and tells whether the pedal did. */
export async function drop(id: number, ready?: () => Promise<unknown>) {
  setGoing([...going(), id]);
  await ready?.();
  const go = async () => {
    const done = await act(() => rig.remove({ id }));
    if (done) await until(rigState, () => !chain.some((block) => block.id === id));
    return done;
  };
  const mine = placing.then(go);
  last = Promise.all([last, mine]);
  const done = await mine;
  setGoing(going().filter((one) => one !== id));
  return done;
}

let newest: Step | undefined; // of those that removed a block
export async function remove(block: Block) {
  if (going().includes(block.id)) return;
  let those = before(block);
  const was = kept(block);
  const title = called(block);
  /** What is on its way back has its place among those before it. */
  const ready = async () => {
    await settled();
    if (chain.some(({ id }) => id === block.id)) those = before(chain.find(({ id }) => id === block.id) ?? block);
  };
  const step = doing(
    async () =>
      (await drop(block.id, ready)) && {
        back: async () => !!(await put(was, () => ({ place: after(those) }), block.id)),
        again: () => drop(heir(block.id)),
      },
  );
  newest = step;
  // while one goes, no message offers to take back another one that went before it
  const say = (text: string) => (newest === step || !newest || !waits(newest)) && waits(step) && told(text, step);
  const late = setTimeout(() => say(`Removing ${title}…`), toast()?.step ? 0 : 300);
  const done = await step.done;
  clearTimeout(late);
  if (!done) return;
  setKnown();
  say(`${title} is off the board.`);
}

/** Shows a tone, over what led to it, or in place of that when a list beside it did. */
export function open(tone: number, glimpse?: Tone, first = false) {
  if (glimpse) glimpses.set(tone, glimpse);
  if (trail().at(-1) !== tone) setTrail(first ? [tone] : [...trail(), tone]);
  setTab("tones");
}

export const saved = (id: number) =>
  library()?.files.find((file) => file.source?.model === id && !parting().includes(parted(file)));

export const unplayable = (tone: Tone) =>
  `StomPi cannot play ${formats[tone.format]?.title ?? tone.format} files: their format is not open.`;

const clean = (text: string) =>
  text
    .replace(/[\\/:*?"<>|\p{Cc}]/gu, " ")
    .replace(/\s+/g, " ")
    .replace(/^[. ]+|[. ]+$/g, "");

function fileName(tone: Tone, model: Model) {
  const title = clean(tone.title).slice(0, 60);
  const whole = clean(model.name);
  const part = whole.slice(0, 60);
  const name = part.toLowerCase().startsWith(title.toLowerCase()) ? part : `${title} - ${part}`;
  const end = formats[tone.format].end ?? new URL(model.model_url).pathname.match(/\.\w+$/)?.[0] ?? "";
  // of a tone with hundreds of models, many start with the same words
  const taken =
    whole !== part || library()?.files.some((file) => file.name.toLowerCase() === (name + end).toLowerCase());
  return bare(name) + (taken ? ` ${model.id}` : "") + end;
}

/** Says that a tone is there, and leads to where it can be played. */
export const offer = (text: string, tone: string) => say(text, () => lead(tone), "Add it");

const patience = 3 * 60_000;
/**
 * Has the pedal get a file from TONE3000, and tells whether it did. A token that is not taken is renewed once. The
 * firewall there lets only so many come from one network at a time: the pedal asks again as long as that is wanted.
 */
async function obtain(file: MessageInitShape<typeof FileSchema>, url: string, wanted = () => true) {
  const end = Date.now() + patience;
  for (let renewed = false, waits = false; wanted(); ) {
    try {
      await rig.fetch({ file, url, token: await token(), time: time() });
      return true;
    } catch (problem) {
      const { code, rawMessage } = ConnectError.from(problem);
      if (code === Code.PermissionDenied && !renewed) {
        renewed = true;
        await renew();
      } else if (code === Code.ResourceExhausted && Date.now() < end) {
        if (!waits) say("TONE3000 is busy. The pedal tries again by itself.");
        waits = true;
        for (let second = 0; second < 15 && wanted(); second++) await sleep(1000);
      } else if (code === Code.PermissionDenied || code === Code.ResourceExhausted)
        throw new ConnectError(rawMessage, Code.FailedPrecondition); // in words for the player
      else throw problem;
    }
  }
  return false;
}

/** Has the pedal get a model from TONE3000, and plays it if the place that waited for it still does. */
export async function download(tone: Tone, model: Model, now = true, wanted?: () => boolean) {
  const folder = formats[tone.format]?.folder;
  if (!folder) return say(unplayable(tone));
  const where = waiting();
  await partNow(); // it may be the same file
  if (!wifiState()?.name && !(await new Promise<boolean>((done) => setJoining({ done })))) return;
  if (arriving().includes(model.id)) return;
  setArriving([...arriving(), model.id]);
  const file = {
    folder,
    name: fileName(tone, model),
    source: {
      tone: tone.id,
      model: model.id,
      title: tone.title,
      name: model.name,
      creator: tone.user.display_name || tone.user.username,
      gear: tone.gear,
      size: model.size ?? "",
      architecture: model.architecture_version ?? (tone.format in { nam: 0, ir: 0 } ? "" : tone.format),
      license: tone.license,
      image: tone.images?.[0] ?? "",
      url: tone.url,
    },
  };
  let done = false;
  await act(async () => {
    done = await obtain(file, model.model_url, wanted);
  });
  setArriving(arriving().filter((id) => id !== model.id));
  if (done && tone.is_favorite) prefer(`${folder}/${tone.id}`);
  if (!done || !now) return done;
  if (where && where === waiting()) await play(saved(model.id) ?? { ...file, size: 0 });
  else offer("Now on the pedal.", `${folder}/${tone.id}`);
  return done;
}

/** Gets a file that the pedal has once more, such as after its creator changed it. */
export const again = (file: File) =>
  act(async () => {
    if (!file.source) return;
    const model = await getModel(file.source.model);
    await obtain(file, model.model_url);
    say(`“${file.name}” is up to date.`);
  });

type Playable = Parameters<typeof player>[0] & { name: string };

/** Plays a file in the place that waits for it. In place of a block, its page opens again. */
export async function play(file: Playable) {
  const where = waiting();
  if (!where) return;
  setWaiting();
  if (await add(player(file), where, file.name, undefined, shelf(file))) setTab("board");
}

/** Puts a file on the board, where players put such a thing. */
export function place(file: Playable) {
  setEditing(false);
  setTab("board");
  return add(player(file), {}, file.name, undefined, shelf(file));
}
