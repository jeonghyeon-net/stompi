import { createEffect, createRoot, createSignal, Show } from "solid-js";
import { Icon } from "./icons";
import { tab } from "./layers";
import { Around, ask, name, PedalSheet } from "./parts";
import { createPedals, forget, missed, type Pedal } from "./pedals";
import { act, identity, identityState, say, setToast, toast } from "./state";
import "./several.css";

const [open, setOpen] = createSignal(false);
export const others = () => setOpen(true);
const most = 29; // bytes that the radio of the pedal can send of a name
/** What the pedal is called. One with an older program has no name of its own. */
export const title = () => identityState()?.name || "StomPi";

const rename = () => {
  const { id = "", name: now = "" } = identityState() ?? {};
  name("Name the pedal", now, "Keep", (text) => act(() => identity.rename({ name: text })), {
    without: `StomPi ${id.slice(0, 4).toUpperCase()}`,
    wrong: (text) =>
      new TextEncoder().encode(text).length > most ? "This name is too long for the pedal." : undefined,
  });
};

/** The name of the pedal, with the way to another one. */
export const Name = () => (
  <h2 class="called">
    {title()}
    <Show when={identityState()?.id}>
      <button type="button" class="tool" aria-label="Rename the pedal" onClick={rename}>
        <Icon name="edit" />
      </button>
    </Show>
  </h2>
);

const lost = missed();
/** Another pedal answers than the one that this player chose last. */
export const Strayed = () => (
  <Show when={lost}>
    <p class="strayed">Another pedal than last time: “{lost}” is off or far away.</p>
  </Show>
);
if (lost) {
  say(`“${lost}” is off or far away. This is another pedal.`, others, "Pedals");
  const news = toast();
  // the page of the pedal has a line for that
  createRoot(() => createEffect(() => tab() === "pedal" && toast() === news && setToast()));
}

/** The pedals of the player and those around, to go to another one or to forget one. */
export const Others = () => (
  <Show when={open()}>
    <Choosing />
  </Show>
);
function Choosing() {
  const pedals = createPedals();
  const alone = () => (pedals()?.pedals.filter(({ here, known }) => here || known).length ?? 0) < 2;
  const drop = (pedal: Pedal) =>
    ask(
      `Forget “${pedal.name}”?`,
      [{ label: "Forget", danger: true, run: () => act(() => forget(pedal.id)) }],
      "To play with it again, hold its button until its light blinks.",
      { here: true },
    );
  return (
    <PedalSheet title="StomPi pedals" close={() => setOpen(false)} side here>
      <p class="dim">
        {alone() ? "No other pedal is here. Turn it on, near this device." : "Tap the one to play with."}
      </p>
      <Around pedals={pedals()} forget={drop} all />
    </PedalSheet>
  );
}
