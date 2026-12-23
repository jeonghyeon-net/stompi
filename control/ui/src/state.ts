import { create, fromJson, fromJsonString, toJson, toJsonString } from "@bufbuild/protobuf";
import { Code, ConnectError, createClient, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createEffect, createMemo, createRoot, createSignal, on, onCleanup, untrack } from "solid-js";
import { Controllers } from "./gen/controllers_pb";
import { Debug } from "./gen/debug_pb";
import { Identity, IdentityStateSchema } from "./gen/identity_pb";
import { type Block, type Catalog, CatalogSchema, LibrarySchema, type Param, Rig, type RigState } from "./gen/rig_pb";
import { Sound } from "./gen/sound_pb";
import { Tuner } from "./gen/tuner_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";
import { busy, lastStep, type Step, stepBack } from "./history";
import { call, discard, memorize, mocked, recall } from "./pedals";

const transport: Transport = mocked
  ? (await import("./mock")).transport
  : createConnectTransport({ baseUrl: location.origin, useBinaryFormat: true, fetch: call });

export const identity = createClient(Identity, transport);
export const rig = createClient(Rig, transport);
export const controllers = createClient(Controllers, transport);
export const tuner = createClient(Tuner, transport);
export const sound = createClient(Sound, transport);
export const wifi = createClient(Wifi, transport);
export const update = createClient(Update, transport);
export const debug = createClient(Debug, transport);

export const [unknown, setUnknown] = createSignal(false);
export const [catalog, setCatalog] = createSignal<Catalog>();
/** With what it is about: once that is another, there is nothing to offer any more. */
type Toast = { text: string; run?: () => void; label: string; of?: () => unknown };
export const [toast, setToast] = createSignal<Toast>();

const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));

/**
 * The state of a service, while the pedal is there. A browser keeps at most six
 * connections to the pedal open and a stream holds one, so the streams that only
 * a page needs are open only while it shows: hold() keeps one open until the
 * component that called it goes. All keep their state through a short break in the
 * connection.
 */
function watch<State>(open: (signal: AbortSignal) => AsyncIterable<State>, always = false) {
  const [state, setState] = createSignal<State>();
  let holders = 0;
  let stop: AbortController | undefined;
  let breaking: ReturnType<typeof setTimeout> | undefined;
  const clear = () => {
    clearTimeout(breaking);
    breaking = undefined;
    setState(undefined);
  };
  const start = () => {
    const mine = new AbortController();
    stop = mine;
    (async () => {
      while (!mine.signal.aborted) {
        try {
          for await (const next of open(mine.signal)) {
            clearTimeout(breaking);
            breaking = undefined;
            setUnknown(false);
            setState(() => next);
          }
        } catch (problem) {
          if (!mine.signal.aborted) setUnknown(ConnectError.from(problem).code === Code.Unauthenticated);
        }
        if (mine.signal.aborted) return; // what it told is still the best guess
        if (state() && !unknown()) breaking ??= setTimeout(clear, 4000);
        else clear();
        await sleep(1000);
      }
    })();
  };
  if (always) start();
  const hold = () => {
    if (holders++ === 0 && !always) start();
    onCleanup(() => {
      if (--holders === 0 && !always) stop?.abort();
    });
  };
  return Object.assign(state, { hold });
}

// The kinds change only with the pedal's program, and are long for Bluetooth.
async function learn(version: string, signal: AbortSignal) {
  if (catalog() && version === learned) return;
  const [known, kept] = JSON.parse(recall("kinds") ?? "[]");
  if (known === version) setCatalog(fromJson(CatalogSchema, kept));
  else {
    const kinds = await rig.kinds({}, { signal });
    memorize("kinds", JSON.stringify([version, toJson(CatalogSchema, kinds)]));
    setCatalog(kinds);
  }
  learned = version;
}
let learned = "";

/** What changed, or everything each time from a pedal of before it told only that. */
async function* either<State>(changes: AsyncIterable<State>, everything: () => AsyncIterable<State>) {
  try {
    yield* changes;
  } catch (problem) {
    if (ConnectError.from(problem).code !== Code.Unimplemented) throw problem;
    yield* everything();
  }
}

async function* followRig(signal: AbortSignal): AsyncIterable<RigState> {
  let blocks = new Map<number, Block>();
  let before: RigState | undefined;
  for await (const state of rig.follow({}, { signal })) {
    state.chain = state.chain.map((block) => (block.kind ? block : (blocks.get(block.id) ?? block)));
    blocks = new Map(state.chain.map((block) => [block.id, block]));
    state.stage ??= before?.stage;
    state.bindings ??= before?.bindings;
    state.controls ??= before?.controls;
    before = state;
    yield state;
  }
}

async function* followLibrary(signal: AbortSignal) {
  const kept = recall("library");
  let all = kept ? fromJsonString(LibrarySchema, kept) : create(LibrarySchema);
  const version = (kept && recall("library version")) || "";
  for await (const change of rig.followLibrary({ version }, { signal })) {
    const path = (file: { folder: string; name: string }) => `${file.folder}/${file.name}`;
    const files = new Map((change.whole ? [] : all.files).map((file) => [path(file), file]));
    for (const file of change.gone) files.delete(path(file));
    for (const file of change.files) files.set(path(file), file);
    const presets = Array.from({ length: 128 }, (_, place) => {
      const before = change.whole ? undefined : { name: all.presets[place], gear: all.gear[place] };
      return change.presets[place] ?? before;
    });
    all = create(LibrarySchema, {
      presets: presets.map((preset) => preset?.name ?? ""),
      gear: presets.map((preset) => preset?.gear ?? {}),
      files: [...files.keys()].sort().flatMap((name) => files.get(name) ?? []),
      free: change.total ? change.free : all.free,
      total: change.total || all.total,
    });
    discard("library version"); // until both fit together
    // thousands of files are too many to keep: the pedal sends them again next time
    if (memorize("library", toJsonString(LibrarySchema, all))) memorize("library version", change.version);
    yield all;
  }
}

export const rigState = watch(async function* (signal) {
  for await (const state of either(followRig(signal), () => rig.watch({}, { signal }))) {
    await learn(state.catalog, signal);
    yield state;
  }
}, true);
/** Whether another board took the place of the last one: it may have blocks with the same numbers. */
export function renewed(now: RigState, before: RigState) {
  const [count, last] = [now, before].map(({ stage }) => stage?.boards?.count);
  if (count !== undefined && last !== undefined) return count !== last;
  // an older pedal does not tell: the same blocks at another place were saved there, or the presets were sorted
  return now.preset !== before.preset && !now.chain.some(({ id }) => before.chain.some((block) => block.id === id));
}
export const library = watch((signal) => either(followLibrary(signal), () => rig.watchLibrary({}, { signal })), true);
/** Who the pedal is. One from before pedals had names does not tell. */
export const identityState = watch((signal) =>
  either(identity.watch({}, { signal }), async function* () {
    yield create(IdentityStateSchema);
    await new Promise((resolve) => signal.addEventListener("abort", resolve));
  }),
);
export const soundState = watch((signal) => sound.watch({}, { signal }));
export const wifiState = watch((signal) => wifi.watch({}, { signal }));
export const tunerState = watch((signal) => tuner.watch({}, { signal }));
export const updateState = watch((signal) => update.watch({}, { signal }));

/** Waits for the next news of the pedal, or a second. */
export const news = (state: () => unknown) =>
  createRoot((forget) =>
    new Promise<void>((done) => {
      createEffect(on(state, () => done(), { defer: true }));
      setTimeout(done, 1000);
    }).finally(forget),
  );

/** Waits for the news that something is so, for some seconds at most. */
export async function until(state: () => unknown, so: () => unknown) {
  const end = performance.now() + 5000;
  while (!so() && performance.now() < end) await news(state);
}

const undo = "Undo";
let leaving: ReturnType<typeof setTimeout>;
/** Leaves the message that shows for as long as if it were new. */
export function linger() {
  clearTimeout(leaving);
  leaving = setTimeout(() => setToast(), toast()?.run ? 7000 : 4000);
}
/** The start of a long name is enough in a message, which has only a line of its own. */
const cut = (text: string) => text.replace(/“([^”]{30})[^”]{3,}”/g, (_, start: string) => `“${start.trim()}…”`);
/** Says something, with a button for what can be done about it. */
export function say(text: string, run?: () => void, label = undo, of?: () => unknown) {
  setToast({ text: cut(text), run, label, of });
  linger();
}
/** Says what was done to the board, with a button to take it back while nothing was done after it. */
export const told = (text: string, step?: Step, of?: () => unknown) =>
  say(text, step && step === lastStep() && !busy() ? stepBack : undefined, undo, of);
const undoes = (toast?: Toast) => !!toast?.run && toast.label === undo;
createRoot(() =>
  createEffect(() => {
    const now = toast();
    if (!now) return;
    // only what was done last can be taken back
    const about = [...(now.of ? [now.of] : []), ...(undoes(now) ? [lastStep, busy] : [])];
    for (const one of about)
      createEffect(
        on(createMemo<unknown>(one), () => setToast((last) => (last === now ? undefined : last)), { defer: true }),
      );
  }),
);
/** What could be undone belongs to a board that is about to go. */
export const settle = () => setToast((last) => (undoes(last) ? undefined : last));
/** Something opens where messages lie: only what can be undone stays. */
export const hush = () => setToast((last) => (undoes(last) ? last : undefined));

/** Takes back what the message on the screen offers to take back, or else what was done last to the board. */
export function takeBack() {
  const now = toast();
  if (!undoes(now)) return void stepBack();
  setToast();
  now?.run?.();
}

/** What is about to go, by its name. It is out of sight, and still there until its message has gone. */
export const [parting, setParting] = createSignal<string[]>([]);
let part: { message?: Toast; go: () => unknown } | undefined;
/** Lets what is about to go do so now. */
export async function partNow() {
  const now = part;
  part = undefined;
  if (!now) return;
  await now.go();
  setParting([]);
}
/** Takes something away that the pedal cannot bring back: for as long as the message shows, it can be kept. */
export async function partWith(names: string[], text: string, go: () => unknown) {
  await partNow();
  setParting(names);
  say(text, () => {
    part = undefined;
    setParting([]);
  });
  part = { message: toast(), go };
}
createRoot(() =>
  createEffect(
    on(toast, () => queueMicrotask(() => part && untrack(toast) !== part.message && partNow()), { defer: true }),
  ),
);
addEventListener("pagehide", () => void partNow());

/** The time for a pedal that cannot find it out, as TLS needs it. */
export const time = () => Math.floor(Date.now() / 1000);

/** What went wrong, for somebody who plays the guitar. */
export function reason(problem: unknown) {
  if (problem instanceof Error && !(problem instanceof ConnectError)) return problem.message;
  const { code, rawMessage } = ConnectError.from(problem);
  if (code === Code.Unavailable) return "The pedal does not answer.";
  if (code !== Code.FailedPrecondition) return "The pedal could not do that."; // it refused nothing in words
  return `${rawMessage.charAt(0).toUpperCase()}${rawMessage.slice(1)}.`.replace(/\.\.$/, ".");
}

/** What came too late for a block: it is off the board, so there is nothing to say about it. */
const gone = (problem: unknown) => ConnectError.from(problem).rawMessage === "no such block";

export async function act(call: () => Promise<unknown>) {
  try {
    await call();
    return true;
  } catch (problem) {
    if (!gone(problem)) say(reason(problem));
    return false;
  }
}

/** Sends the newest value at most about 30 times a second, and the last one always, or takes it back. */
export function throttle(send: (value: number) => Promise<unknown>, undo?: () => void) {
  let next: number | undefined;
  let busy = false;
  return (value: number) => {
    next = value;
    if (busy) return;
    busy = true;
    (async () => {
      while (next !== undefined) {
        const value = next;
        next = undefined;
        const [done] = await Promise.all([act(() => send(value)), sleep(33)]);
        if (!done && next === undefined) undo?.();
      }
      busy = false;
    })();
  };
}

/** Settings that a hand turns ahead of the pedal, and that go back when it refuses them. */
export function ahead<Settings extends object>(known: () => Settings, send: (settings: Settings) => Promise<unknown>) {
  const [turned, setTurned] = createSignal<Settings>();
  const now = () => turned() ?? known();
  const sender = throttle(
    () => send(now()),
    () => setTurned(),
  );
  const set = (next: Partial<Settings>) => {
    setTurned(() => ({ ...now(), ...next }));
    sender(0);
  };
  return { now, set };
}

export type Range = Pick<Param, "title" | "unit" | "min" | "max" | "defaultValue" | "log" | "choices">;

export const position = (range: Range, value: number) =>
  range.log && range.min > 0
    ? Math.log(value / range.min) / Math.log(range.max / range.min)
    : (value - range.min) / (range.max - range.min || 1);

export const valueAt = (range: Range, at: number) => {
  const share = Math.min(1, Math.max(0, at));
  return range.log && range.min > 0
    ? range.min * (range.max / range.min) ** share
    : range.min + (range.max - range.min) * share;
};

export function format(range: Range, value: number) {
  if (range.choices.length) return range.choices[Math.round(value - range.min)] ?? "";
  const size = Math.abs(value);
  const text =
    size >= 1000
      ? `${+(value / 1000).toFixed(size >= 10000 ? 1 : 2)}k`
      : value.toFixed(size >= 100 ? 0 : size >= 10 ? 1 : 2);
  return range.unit ? `${text} ${range.unit}` : text;
}

export const groups = [
  "dynamics",
  "drive",
  "amplifier",
  "cabinet",
  "equalizer",
  "filter",
  "modulation",
  "pitch",
  "delay",
  "reverb",
  "utility",
];

export const group = (name: string) => (groups.includes(name) ? name : "utility");

export const kind = (name: string) => catalog()?.kinds.find((one) => one.name === name);

export const presetName = (place = rigState()?.preset ?? -1) =>
  place < 0 ? "New board" : library()?.presets[place] || `Preset ${place + 1}`;
