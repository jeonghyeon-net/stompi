import { fromJsonString, toJsonString } from "@bufbuild/protobuf";
import { Code, ConnectError, createClient, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createSignal, onCleanup } from "solid-js";
import { Debug } from "./gen/debug_pb";
import { type Catalog, CatalogSchema, type Param, Rig } from "./gen/rig_pb";
import { Sound } from "./gen/sound_pb";
import { Tuner } from "./gen/tuner_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";

const transport: Transport =
  import.meta.env.DEV && location.search === "?mock"
    ? (await import("./mock")).transport
    : createConnectTransport({ baseUrl: location.origin, useBinaryFormat: true });

export const rig = createClient(Rig, transport);
export const tuner = createClient(Tuner, transport);
export const sound = createClient(Sound, transport);
export const wifi = createClient(Wifi, transport);
export const update = createClient(Update, transport);
export const debug = createClient(Debug, transport);

export const [unknown, setUnknown] = createSignal(false);
export const [catalog, setCatalog] = createSignal<Catalog>();
export const [toast, setToast] = createSignal("");

const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));

/**
 * The state of a service, while the pedal is there. A browser keeps at most six
 * connections to the pedal open and a stream holds one, so the streams that only
 * a page needs are open only while it shows: hold() keeps one open until the
 * component that called it goes.
 */
function watch<State>(open: (signal: AbortSignal) => AsyncIterable<State>, always = false) {
  const [state, setState] = createSignal<State>();
  let holders = 0;
  let stop: AbortController | undefined;
  const start = () => {
    const mine = new AbortController();
    stop = mine;
    (async () => {
      while (!mine.signal.aborted) {
        try {
          for await (const next of open(mine.signal)) {
            setUnknown(false);
            setState(() => next);
          }
        } catch (problem) {
          if (!mine.signal.aborted) setUnknown(ConnectError.from(problem).code === Code.Unauthenticated);
        }
        setState(undefined);
        if (!mine.signal.aborted) await sleep(1000);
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
  const kept = localStorage.getItem(`kinds ${version}`);
  if (kept) setCatalog(fromJsonString(CatalogSchema, kept));
  else {
    const kinds = await rig.kinds({}, { signal });
    for (const key of Object.keys(localStorage)) if (key.startsWith("kinds ")) localStorage.removeItem(key);
    localStorage.setItem(`kinds ${version}`, toJsonString(CatalogSchema, kinds));
    setCatalog(kinds);
  }
  learned = version;
}
let learned = "";

export const rigState = watch(async function* (signal) {
  for await (const state of rig.watch({}, { signal })) {
    await learn(state.catalog, signal);
    yield state;
  }
}, true);
export const library = watch((signal) => rig.watchLibrary({}, { signal }), true);
export const soundState = watch((signal) => sound.watch({}, { signal }));
export const wifiState = watch((signal) => wifi.watch({}, { signal }));
export const tunerState = watch((signal) => tuner.watch({}, { signal }));
export const updateState = watch((signal) => update.watch({}, { signal }));

let shown = 0;
export function say(text: string) {
  setToast(text);
  const mine = ++shown;
  setTimeout(() => mine === shown && setToast(""), 4000);
}

export async function act(call: () => Promise<unknown>) {
  try {
    await call();
    return true;
  } catch (problem) {
    say(
      problem instanceof Error && !(problem instanceof ConnectError)
        ? problem.message
        : ConnectError.from(problem).rawMessage,
    );
    return false;
  }
}

/** Sends the newest value at most about 30 times a second, and the last one always. */
export function throttle(send: (value: number) => Promise<unknown>) {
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
        await Promise.all([act(() => send(value)), sleep(33)]);
      }
      busy = false;
    })();
  };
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
  "amp",
  "cabinet",
  "eq",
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
