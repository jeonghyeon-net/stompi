import { mode, sleep, states } from "./mock-states";

type State = { known: boolean; here: boolean; taken: boolean; strength: number | null };
const pedal = (id: string, name: string, state: Partial<State> = {}) => ({
  ...{ id, name, known: true, here: true, taken: false, strength: -52 as number | null },
  ...state,
});
export const me = pedal("7f3a90c1", mode("long") ? "거실에 있는 큰 페달" : "StomPi 7F3A");
let pedals = mode("several")
  ? [
      me,
      pedal("b20e4d17", "연습실", { strength: -71 }),
      pedal("19c8aa02", "Stage", { here: false, strength: null }),
      pedal("e5510f3b", "StomPi E551", { known: false, strength: -84 }),
      pedal("03d7be46", "StomPi 03D7", { known: false, taken: true, strength: -66 }),
    ]
  : [me];
let connected: string | null = states.has("offline") ? null : me.id;

/** What control/lib/pedals.dart answers. */
export async function answer(path: string, id?: string) {
  await sleep(20);
  const one = pedals.find((pedal) => pedal.id === id);
  if (path === "/pedals/choose") {
    if (!one?.here || one.taken) throw new Error("This pedal is not there any more.");
    connected = null;
    setTimeout(() => {
      connected = one.id;
      states.clear("offline");
    }, 1500);
  }
  if (path === "/pedals/forget") {
    if (one?.here) one.known = false;
    else pedals = pedals.filter((pedal) => pedal !== one);
  }
  if (states.has("offline")) connected = null;
  const choose = !connected && pedals.length > 1 && path !== "/pedals/choose";
  return { connected, wanted: choose ? null : me.id, choose, bluetooth: !mode("mute"), pedals: [...pedals] };
}
