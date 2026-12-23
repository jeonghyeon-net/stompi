import { Code, ConnectError } from "@connectrpc/connect";
import { createSignal, onCleanup } from "solid-js";
import { Problem } from "./problems";

/** Whether a pedal and a TONE3000 of the app's own answer, and in which state: see mock.ts. */
export const mocked = import.meta.env.DEV && new URLSearchParams(location.search).has("mock");

/** A pedal that is near, or that knows this phone. */
export type Pedal = {
  id: string;
  name: string;
  known: boolean; // it knows this phone
  here: boolean;
  taken: boolean; // another phone uses it
  strength: number | null; // dBm, from -40 beside the phone to -90 far away
};
export type Pedals = {
  connected: string | null;
  wanted: string | null; // the one used last, which is taken as soon as it is there
  choose: boolean; // several are there, and the user has to say which one
  bluetooth: boolean; // on, and allowed
  pedals: Pedal[];
};

/** Asks the app around the page, control/lib/pedals.dart, about the pedals. */
async function ask(path: string, id?: string): Promise<Pedals> {
  if (mocked) return (await import("./mock-pedals")).answer(path, id);
  const answer = await fetch(
    path,
    id === undefined
      ? {}
      : { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ id }) },
  );
  if (!answer.ok) throw new Problem("This pedal is not there any more.");
  return answer.json();
}

const first = await ask("/pedals").catch(() => undefined);
/** The pedal that the page shows. The page starts anew for another one, so nothing of the last one stays. */
let shown = first?.connected ?? first?.wanted ?? undefined;

/** Calls the pedal, and says which one is meant: a call for the last one never reaches the next. */
export async function call(...[input, init]: Parameters<typeof fetch>) {
  shown ??= (await ask("/pedals")).connected ?? undefined;
  if (!shown) throw new ConnectError("no pedal", Code.Unavailable);
  const headers = new Headers(init?.headers);
  headers.set("stompi-pedal", shown);
  const answer = await fetch(input, { ...init, headers });
  if (answer.status === 409) location.reload();
  return answer;
}

const of = (id?: string) => ` of ${id ?? shown}`;
/** What the phone keeps of the pedal that the page shows. */
export const recall = (name: string) => localStorage.getItem(name + of());
export const discard = (name: string) => localStorage.removeItem(name + of());
/** Keeps it, unless there is no room even without what is kept of other pedals. */
export function memorize(name: string, value: string) {
  try {
    localStorage.setItem(name + of(), value);
  } catch {
    for (const key of Object.keys(localStorage)) if (ours(key) && !key.endsWith(of())) localStorage.removeItem(key);
    try {
      localStorage.setItem(name + of(), value);
    } catch {
      return false;
    }
  }
  return true;
}
const names = ["kinds", "library", "library version", "new board", "switches from below"];
const ours = (key: string) => names.some((name) => key.startsWith(`${name} of `));
// from when the app knew only one pedal
for (const key of Object.keys(localStorage))
  if (names.includes(key) || (key.startsWith("kinds ") && !ours(key))) localStorage.removeItem(key);

/** The pedals around, always up to date until the component that called this goes. */
export function createPedals() {
  const [pedals, setPedals] = createSignal(first);
  const look = () => ask("/pedals/look").then(setPedals, () => {});
  look();
  const timer = setInterval(look, 1000);
  onCleanup(() => clearInterval(timer));
  return pedals;
}

const favorite = "my pedal";
/** The pedal that this player chose last, or the first one. */
const mine = (): Pick<Pedal, "id" | "name"> | undefined =>
  JSON.parse(localStorage.getItem(favorite) ?? "null") ?? undefined;
const prefer = ({ id, name }: Pick<Pedal, "id" | "name">) =>
  localStorage.setItem(favorite, JSON.stringify({ id, name }));
/** That one, if another pedal answers in its place. The name of the one that answers is kept up to date. */
export function missed(pedals = first): string | undefined {
  const [now, wanted] = [pedals?.pedals.find(({ id }) => id === pedals.connected), mine()];
  if (now?.name && (!wanted || wanted.id === now.id)) prefer(now);
  return now && wanted && wanted.id !== now.id ? wanted.name : undefined;
}

/** Goes to another pedal. The page starts anew as soon as that answers. */
export async function choose({ id, name }: Pick<Pedal, "id" | "name">) {
  await ask("/pedals/choose", id);
  prefer({ id, name });
}

/** Forgets a pedal and what is kept of it. It needs pairing the next time. */
export async function forget(id: string) {
  await ask("/pedals/forget", id);
  for (const name of names) localStorage.removeItem(name + of(id));
}
