import { Code, ConnectError, createClient, type Transport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createSignal } from "solid-js";
import { Debug } from "./gen/debug_pb";
import { type Catalog, type Param, Rig } from "./gen/rig_pb";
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
export const [progress, setProgress] = createSignal<{ name: string; done: number }>();

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** The state of a service, while the pedal is there. */
function watch<T>(open: () => AsyncIterable<T>) {
  const [state, setState] = createSignal<T>();
  (async () => {
    for (;;) {
      try {
        for await (const next of open()) {
          setUnknown(false);
          setState(() => next);
        }
      } catch (e) {
        setUnknown(ConnectError.from(e).code === Code.Unauthenticated);
      }
      setState(undefined);
      await sleep(1000);
    }
  })();
  return state;
}

export const rigState = watch(async function* () {
  setCatalog(await rig.kinds({}));
  yield* rig.watch({});
});
export const library = watch(() => rig.watchLibrary({}));
export const soundState = watch(() => sound.watch({}));
export const wifiState = watch(() => wifi.watch({}));
export const updateState = watch(() => update.watch({}));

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
  } catch (e) {
    say(ConnectError.from(e).rawMessage);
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

const piece = 16 * 1024;

/** Sends a file in pieces, showing how far it is. */
export async function send(
  file: Blob,
  name: string,
  call: (offset: number, data: Uint8Array, last: boolean) => Promise<unknown>,
) {
  const data = new Uint8Array(await file.arrayBuffer());
  const done = await act(async () => {
    for (let offset = 0; offset < data.length || offset === 0; offset += piece) {
      setProgress({ name, done: offset / Math.max(data.length, 1) });
      await call(offset, data.subarray(offset, offset + piece), offset + piece >= data.length);
    }
  });
  setProgress(undefined);
  return done;
}

export type Range = Pick<Param, "title" | "unit" | "min" | "max" | "defaultValue" | "log" | "choices">;

export const position = (r: Range, value: number) =>
  r.log && r.min > 0 ? Math.log(value / r.min) / Math.log(r.max / r.min) : (value - r.min) / (r.max - r.min || 1);

export const valueAt = (r: Range, at: number) => {
  const p = Math.min(1, Math.max(0, at));
  return r.log && r.min > 0 ? r.min * (r.max / r.min) ** p : r.min + (r.max - r.min) * p;
};

export function format(r: Range, value: number) {
  if (r.choices.length) return r.choices[Math.round(value - r.min)] ?? "";
  const size = Math.abs(value);
  const text =
    size >= 1000
      ? `${+(value / 1000).toFixed(size >= 10000 ? 1 : 2)}k`
      : value.toFixed(size >= 100 ? 0 : size >= 10 ? 1 : 2);
  return r.unit ? `${text} ${r.unit}` : text;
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

export const kind = (name: string) => catalog()?.kinds.find((k) => k.name === name);

export const presetName = (place = rigState()?.preset ?? -1) =>
  place < 0 ? "New rig" : library()?.presets[place] || `Preset ${place + 1}`;
