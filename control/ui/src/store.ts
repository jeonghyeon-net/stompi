import type { MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { createEffect, createRoot, createSignal, on, untrack } from "solid-js";
import { boxPlace } from "./boxes";
import { prefer } from "./favorites";
import { treadle, trod } from "./feet";
import type { Block, File, FileSchema } from "./gen/rig_pb";
import { doing, heir, inherits, remember, type Step } from "./history";
import { setJoining, setTab } from "./layers";
import { called, plays } from "./look";
import { flow } from "./names";
import { bare, parted, player, shelf } from "./packs";
import {
  act,
  catalog,
  group,
  kind,
  library,
  parting,
  partNow,
  rig,
  rigState,
  say,
  time,
  told,
  until,
  wifiState,
} from "./state";
import { type Creator, forgetDownloads, getModel, type Model, renew, sleep, type Tone, token } from "./tone3000";
import { chain, darkly, kept, light, type Settled, strays, turn, visit } from "./turn";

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
export const [picking, setPicking] = createSignal<Picking>();
type Picking = { replace?: Block; place?: number; show?: string; group?: string; words?: string };
/** Leads to where a tone can be put on the board. */
export function lead(tone: string) {
  setEditing(false);
  setTab("board");
  setPicking({ show: tone });
}

/** What is on its way to the board, when the pedal takes its time. */
export const [coming, setComing] = createSignal<Where & { kind: string; file: string; box?: number }>();

/** Puts something on the board, and returns its block once the pedal tells of it. */
async function bring(kind: string, to: Where, file: string, box?: number, second = "") {
  const known = new Set(chain.map(({ id }) => id));
  const late = setTimeout(() => setComing({ kind, file, box, ...to }), 300);
  const arrived = () => chain.find(({ id }) => !known.has(id));
  const done = await act(() => rig.add({ kind, file, second, ...to }));
  if (done) await until(rigState, arrived); // which may come after the answer
  clearTimeout(late);
  setComing();
  const block = done ? arrived() : undefined;
  if (block) setChosen(block.id);
  if (block && box !== undefined) turn(block, boxPlace(), box);
  return block;
}

/** Has a block play another file, or another second one, and returns it: the pedal may give it another number. */
async function refile(block: Block, file: string, which: "file" | "second" = "file") {
  if (block[which] === file) return block;
  const place = chain.indexOf(block);
  const late = setTimeout(
    () => setComing({ kind: block.kind, file: which === "file" ? file : block.file, replace: block.id }),
    300,
  );
  const done = await act(() => rig.choose({ id: block.id, file, second: which === "second" }));
  if (done) await until(rigState, () => chain[place]?.[which] === file);
  clearTimeout(late);
  setComing();
  const now = chain[place];
  if (!done || now?.[which] !== file) return;
  inherits(block.id, now.id);
  return now;
}

/**
 * Puts something on the board, and returns its block. One that only plays another file keeps its settings, and
 * another cabinet its microphone.
 */
export async function add(kind: string, { place, replace }: Where, file = "", box?: number, as = role({ kind, file })) {
  let block: Block | undefined;
  await doing(async () => {
    const before = replace === undefined ? undefined : find(replace);
    if (before?.kind === kind && (box !== undefined || file)) {
      block = before;
      if (box === undefined ? before.file === file : !strays(before, boxPlace(), box)) return;
      if (box === undefined) block = await refile(before, file);
      else turn(before, boxPlace(), box);
    } else block = await bring(kind, before ? { replace: before.id } : { place: place ?? fitting(as) }, file, box);
    if (block) setChosen(block.id);
    // with an expression pedal under the foot, a new wah listens to that
    const choice = block && before?.kind !== kind && trod() ? treadle(block)?.choice : undefined;
    if (block && choice) turn(block, choice.knob, choice.to);
    return block;
  });
  return block;
}

const find = (id: number) => chain.find((block) => block.id === heir(id));
/** A block that went back to where it was: the board brings it into sight. */
export const [sought, seek] = createSignal<{ id: number }>();

/** Gives a block the settings that another one had. */
async function become(block: Block, { values, on }: Settled) {
  values.forEach((to, index) => {
    if (strays(block, index, to)) turn(block, index, to);
  });
  return block.on === on || light(block.id, on);
}

/** Puts a block on the board with the file and the settings of another one, and on or off as that was. */
async function put(what: Settled, where: Where) {
  const come = async () => {
    const block = await bring(what.kind, where, what.file, undefined, what.second);
    return block && (await become(block, what)) ? block : undefined;
  };
  if (what.on) return come();
  const block = await darkly(come);
  return block && (await light(block.id, false)) ? block : undefined;
}

/** Puts a block at another place. */
async function shift(id: number, place: number) {
  if (!(await act(() => rig.move({ id, place })))) return false;
  await until(rigState, () => chain[place]?.id === id);
  setChosen(id);
  seek({ id });
  return true;
}

/** Makes the board what it was, whatever is on it now. */
async function restore(blocks: Settled[]) {
  const missing = blocks.filter(({ id }) => !find(id));
  const strangers = chain.map(({ id }) => id).filter((id) => !blocks.some((one) => heir(one.id) === id));
  const replace = missing.length === 1 && strangers.length === 1 ? strangers[0] : undefined;
  if (replace === undefined) for (const id of strangers) if (!(await drop(id))) return false;
  for (const [place, one] of blocks.entries()) {
    if (find(one.id)) continue;
    const block = await put(one, { ...(replace === undefined ? { place } : { replace }), id: heir(one.id) });
    if (!block) return false;
    inherits(one.id, block.id);
  }
  for (const [place, { id }] of blocks.entries())
    if (chain[place]?.id !== heir(id) && !(await shift(heir(id), place))) return false;
  for (const one of blocks) {
    const now = find(one.id);
    const first = now && (await refile(now, one.file));
    const block = first && (await refile(first, one.second, "second"));
    if (!block || !(await become(block, one))) return false;
  }
  return true;
}
/** The way back to the board as it is now, in the scene that plays now. */
const wayBack = (): Step => {
  const [blocks, scene] = [chain.map(kept), rigState()?.stage?.scene ?? 0];
  return async () => {
    if (!(await visit(scene))) return;
    const again = wayBack();
    return (await restore(blocks)) ? again : undefined;
  };
};
remember(wayBack);

/** Has a block play another file of its tone. */
export const choose = (block: Block, file: string) => add(block.kind, { replace: block.id }, file);

/** Has a block play another file beside its own, or none. */
export const chooseSecond = (block: Block, file: string) =>
  doing(async () => {
    const now = find(block.id);
    return now && refile(now, file, "second");
  });

/** Puts a block at another place among the others. */
export const move = (id: number, to: number) =>
  doing(async () => {
    const from = chain.findIndex((block) => block.id === id);
    return from >= 0 && from !== to && shift(id, to);
  });

/** What was copied, for this board or another one, until the pedal has other kinds, whose knobs may turn otherwise. */
export const [copied, setCopied] = createSignal<{ block: Settled; title: string }>();
createRoot(() => createEffect(on(catalog, () => setCopied(undefined), { defer: true })));
export function copy(block: Block) {
  setCopied({ block: kept(block), title: called(block) });
  say(`${called(block)} is copied.`);
}
const another = (block: Settled, place: () => number) => doing(() => put(block, { place: place() }));
export const paste = (place: number) => {
  const what = copied();
  return what && another(what.block, () => place);
};
export const duplicate = (block: Block) => another(kept(block), () => chain.indexOf(block) + 1);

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

/** Takes a block off the board, and tells whether the pedal did. */
export async function drop(id: number) {
  setGoing([...going(), id]);
  const done = await act(() => rig.remove({ id }));
  if (done) await until(rigState, () => !chain.some((block) => block.id === id));
  setGoing(going().filter((one) => one !== id));
  return done;
}

export async function remove(block: Block) {
  if (going().includes(block.id)) return;
  const title = called(block);
  setGoing([...going(), block.id]);
  const late = setTimeout(() => say(`Removing ${title}…`), 300);
  const step = await doing(() => drop(block.id));
  clearTimeout(late);
  setGoing(going().filter((one) => one !== block.id));
  if (!step) return;
  setKnown();
  told(`${title} is off the board.`, step);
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

/** A name without the signs that a card does not take. */
export const clean = (text: string) =>
  text
    .replace(/[\\/:*?"<>|\p{Cc}]/gu, " ")
    .replace(/\s+/g, " ")
    .replace(/^[. ]+|[. ]+$/g, "");

/** The start of a name, without half a sign at its end. */
const short = (text: string) => clean(text.slice(0, 60).replace(/[\uD800-\uDBFF]$/, ""));
/** The names that were given, before the library tells of them, and to which model. */
const given = new Map<string, number>();

function fileName(tone: Tone, model: Model) {
  const title = short(clean(tone.title));
  const whole = clean(model.name);
  const part = short(whole);
  const both = part.toLowerCase().startsWith(title.toLowerCase()) ? [part] : [title, part];
  const name = both.filter(Boolean).join(" - ") || "Tone";
  const end = formats[tone.format].end ?? new URL(model.model_url).pathname.match(/\.\w+$/)?.[0] ?? "";
  // of a tone with hundreds of models, many start with the same words
  const key = (name + end).toLowerCase();
  const other = library()?.files.find((file) => file.name.toLowerCase() === key);
  const taken = whole !== part || !part || (other ? other.source?.model : (given.get(key) ?? model.id)) !== model.id;
  if (!taken) given.set(key, model.id);
  return bare(name) + (taken ? ` ${model.id}` : "") + end;
}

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

const unreached = "The pedal could not get this tone. Check its Wi-Fi and try again.";
/** What tells two versions of a model apart: its end is enough, as the pedal sends it with every file. */
const fingerprint = (model: Model) => model.content_hash?.slice(-16) ?? "";

/** Has the pedal get a model from TONE3000, and tells whether it did. */
export async function download(tone: Tone, model: Model, wanted?: () => boolean) {
  const folder = formats[tone.format]?.folder;
  if (!folder) return say(unplayable(tone));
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
      url: tone.url.replace(/\?.*/, ""), // which lets everybody see a private one
      content: fingerprint(model),
      time: time(),
    },
  };
  let done = false;
  await act(async () => {
    done = await obtain(file, model.model_url, wanted);
  }, unreached);
  if (done) await until(library, () => saved(model.id));
  setArriving(arriving().filter((id) => id !== model.id));
  if (done) forgetDownloads();
  if (done && tone.is_favorite) prefer(`${folder}/${tone.id}`);
  return done;
}
/** Puts a model on the board, if a place there still waits for it, or offers to. The pedal gets it first. */
export async function use(tone: Tone, model: Model) {
  const where = waiting();
  const there = saved(model.id);
  if (!there && !(await download(tone, model))) return;
  const file = there ?? saved(model.id);
  if (!file) return;
  if (where && where === waiting()) return play(file);
  say(there ? "It is on the pedal." : "Now on the pedal.", () => place(file), "Add to the board");
}

/** Gets a file that the pedal has once more, such as after its creator changed it. */
export async function again(file: File) {
  const { source } = file;
  if (!source || arriving().includes(source.model)) return;
  if (!wifiState()?.name && !(await new Promise<boolean>((done) => setJoining({ done })))) return;
  setArriving([...arriving(), source.model]);
  await act(async () => {
    const model = await getModel(source.model);
    const now = { ...source, content: fingerprint(model), time: time() };
    if (await obtain({ ...file, source: now }, model.model_url)) say(`“${bare(file.name)}” is up to date.`);
  }, unreached);
  setArriving(arriving().filter((id) => id !== source.model));
}
/** Whether its creator changed a model since the pedal got it. */
export const outdated = (file: File | undefined, model: Model) =>
  !!file?.source?.content && !!model.content_hash && !model.content_hash.endsWith(file.source.content);

type Playable = Parameters<typeof player>[0] & { name: string };

/** Puts a file on the board, in the place that waits for one or where players put such a thing. The board shows it. */
export async function place(file: Playable, where: Where = {}) {
  setWaiting();
  setPicking();
  if (where.replace === undefined) setEditing(false);
  else setChosen(where.replace);
  setTab("board");
  const block = await add(player(file), where, file.name, undefined, shelf(file));
  if (block) seek({ id: block.id });
}
export const play = (file: Playable) => place(file, waiting());
