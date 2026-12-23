import { createEffect, createRoot, createSignal, For, on, onCleanup, Show } from "solid-js";
import { everySwitch, footed, mostScenes, restore, said, scenes, severalScenes, slotName, stage, tread } from "./feet";
import { createRank, Fitted } from "./fitted";
import { Target_Action } from "./gen/controllers_pb";
import { doing, lastStep, note, over } from "./history";
import { Icon } from "./icons";
import { lying, sideways } from "./layers";
import { type Action, askOf, Chip, name } from "./parts";
import { type Held, holding, until } from "./sorting";
import { act, controllers, linger, rigState, say, toast, told } from "./state";
import { differs, handled, limit, part } from "./turn";
import "./scenes.css";

type From = { from: number; name: string };
const now = (): From[] => scenes().map((name, from) => ({ from, name }));
async function arrange(list: From[]) {
  if (!(await act(() => controllers.setScenes({ scenes: list })))) return false;
  await until(rigState, () => scenes().join() === list.map(({ name }) => name).join()); // it may come after the answer
  return true;
}

/** Which one a finger wants, until the pedal has it. */
const [wanted, setWanted] = createSignal<number>();
export const playing = () => wanted() ?? stage()?.scene ?? 0;
export async function choose(number: number) {
  setWanted(number);
  const done = await tread({ action: Target_Action.CHOOSE_SCENE, number });
  if (stage()?.scene === number) setWanted();
  else setTimeout(() => setWanted((now) => (now === number ? undefined : now)), 1000);
  return done;
}

/** The change of a place, if the scenes are still those that it was made for. */
const still = (names: string[], go: () => unknown) => () => (names.join() === scenes().join() ? go() : over);

function rename(place: number) {
  const was = scenes()[place];
  const to = (text: string) => () => arrange(now().with(place, { from: place, name: text }));
  name("Rename the scene", was, "Rename", async (text) => {
    const before = scenes();
    const done = await to(text)();
    if (done && text !== was) note(still(before.with(place, text), to(was)), still(before, to(text)));
    return done;
  });
}

async function move(from: number, to: number) {
  const go = (from: number, to: number) => {
    const list = now();
    return arrange(list.toSpliced(from, 1).toSpliced(to, 0, list[from]));
  };
  const before = scenes();
  if (!(await go(from, to))) return;
  const after = before.toSpliced(from, 1).toSpliced(to, 0, before[from]);
  note(
    still(after, () => go(to, from)),
    still(before, () => go(from, to)),
  );
}

/** A copy of a scene, which plays then. Without it, the one that played before does so again. */
async function copy(from: number, place: number, title: string) {
  const [before, was] = [scenes(), playing()];
  const after = before.toSpliced(place, 0, title);
  const go = async () => (await arrange(now().toSpliced(place, 0, { from, name: title }))) && (await choose(place));
  const back = async () => (await choose(was < place ? was : was + 1)) && (await arrange(now().toSpliced(place, 1)));
  const { done } = doing(async () => (await go()) && { back: still(after, back), again: still(before, go) });
  if (!(await done)) return;
  const all = () => [rigState()?.preset, ...scenes()].join();
  say(`“${title}” is a copy of “${before[from]}”.`, () => rename(place), "Name it", all);
}
export const room = () => !!stage() && scenes().length < mostScenes;
/** That is where the player is: the new scene begins like the one that plays. It is called by its place. */
export function add() {
  let number = scenes().length + 1;
  while (scenes().includes(`Scene ${number}`)) number++;
  copy(playing(), scenes().length, `Scene ${number}`);
}

/** The pedal keeps what was in it, and has it back for whoever takes this back. */
async function remove(place: number) {
  const [before, was] = [scenes(), playing()];
  const [title, after] = [before[place], before.toSpliced(place, 1)];
  const bound = everySwitch
    .map((slot) => ({ slot, what: said(slot) }))
    .filter(({ what }) =>
      what.here?.targets.some(({ action, number }) => action === Target_Action.CHOOSE_SCENE && number === place),
    );
  const go = () => arrange(now().toSpliced(place, 1));
  const back = async () => {
    if (!(await arrange(now().toSpliced(place, 0, { from: mostScenes, name: title })))) return false;
    for (const { slot, what } of bound) await restore(slot, what);
    return was !== place || choose(place);
  };
  const step = doing(async () => (await go()) && { back: still(after, back), again: still(before, go) });
  if (!(await step.done)) return;
  const played = bound.length ? ` ${bound.map(({ slot }) => slotName(slot)).join(", ")} played it.` : "";
  // a switch that was changed since keeps what it does then
  told(`“${title}” is deleted.${played}`, step, () =>
    [rigState()?.preset, ...scenes(), bound.length && lastStep()?.time].join(),
  );
}

const menu =
  (place: number): Held =>
  (at, held) => {
    const last = scenes().length - 1;
    const actions: Action[] = [
      { label: "Rename", icon: "edit", run: () => rename(place) },
      ...(room()
        ? [{ label: "Duplicate", icon: "copy", run: () => copy(place, place + 1, `${scenes()[place]} copy`) }]
        : []),
      ...(place > 0 ? [{ label: "Move left", icon: "back", run: () => move(place, place - 1) }] : []),
      ...(place < last ? [{ label: "Move right", icon: "next", run: () => move(place, place + 1) }] : []),
      ...(last > 0 ? [{ label: "Delete", icon: "trash", danger: true, run: () => remove(place) }] : []),
    ];
    return askOf(() => scenes().join(), scenes()[place], actions, undefined, { at, held });
  };

/** The scenes of the preset, where one edits the board. With one there is nothing to choose. */
export function Scenes(properties: { plain?: boolean }) {
  let row!: HTMLDivElement;
  /** The one that plays is in sight, wherever the row was. */
  const show = () => {
    const one = row?.querySelector<HTMLElement>("[aria-pressed=true]");
    if (!one) return;
    const left = one.offsetLeft - row.offsetLeft;
    const [least, most] = [left + one.offsetWidth + 24 - row.clientWidth, left - 24];
    row.scrollLeft = limit(row.scrollLeft, least, most);
  };
  createEffect(on([playing, scenes], () => queueMicrotask(show)));
  /** On the stage all of them are in sight: in one row, or in two where the screen stands. */
  const across = () => (lying() || scenes().length <= 4 ? scenes().length : Math.ceil(scenes().length / 2));
  const rank = createRank(0.8);
  const One = (one: { title: string; place: number }) => {
    const { held, ...hand } = holding((at, still) => menu(one.place)(at, still));
    return (
      <button
        type="button"
        class="chip option"
        aria-pressed={one.place === playing()}
        {...(properties.plain ? {} : hand)}
        onClick={() => {
          if ((properties.plain || !held()) && one.place !== playing()) choose(one.place);
        }}
      >
        <Show when={properties.plain} fallback={<span class="short">{one.title}</span>}>
          <Fitted text={one.title} rank={rank} sizes={[38, 34, 30, 27, 24, 21, 19, 17, 15, 14, 13, 12, 11]} />
        </Show>
      </button>
    );
  };
  return (
    <div
      class="scenes"
      classList={{ stage: properties.plain }}
      style={{ "--across": across() }}
      role="toolbar"
      aria-label="Scenes"
    >
      <Show when={severalScenes()}>
        <div
          class="names"
          ref={(element) => {
            row = element;
            sideways(element);
            const watch = new ResizeObserver(show);
            watch.observe(element);
            onCleanup(() => watch.disconnect());
          }}
        >
          <For each={scenes()}>{(title, place) => <One title={title} place={place()} />}</For>
        </div>
      </Show>
      <Show when={room() && !properties.plain}>
        <Chip label="Add a scene" choose={add}>
          <Icon name="plus" />
          <Show when={!severalScenes()}>Add a scene</Show>
        </Chip>
      </Show>
      {/* of its own, so that no scene is wider than another while it plays */}
      <Show when={severalScenes() && !properties.plain}>
        <button
          type="button"
          class="chip"
          aria-label={`More for ${scenes()[playing()]}`}
          onClick={(event) => menu(playing())(event.currentTarget.getBoundingClientRect(), () => false)}
        >
          <Icon name="more" />
        </button>
      </Show>
    </div>
  );
}

let shared: { message: ReturnType<typeof toast>; key: string; time: number } | undefined;
createRoot(() => {
  // once for each preset
  createEffect(
    on(
      () => rigState()?.preset,
      () => {
        shared = undefined;
      },
    ),
  );
  // or again, if another scene came before anybody could read it
  createEffect(
    on(playing, () => {
      if (shared && performance.now() - shared.time < 4000) shared = undefined;
    }),
  );
  /** Somebody who turns a knob while the chorus plays may think that it is only for the chorus. */
  createEffect(
    on(handled, (now) => {
      if (!now || !severalScenes() || !footed(now.hold)) return;
      const key = `${now.hold.block} ${now.hold.parameter}`;
      if (shared) return shared.key === key && shared.message === toast() ? linger() : undefined;
      if (differs(now.hold)) return;
      // it is about the scene in which the knob was turned, and goes with that
      const here = () => [rigState()?.preset, playing(), ...scenes()].join();
      say("Changed in all scenes.", () => part(now.hold, now.was), "Only in this scene", here);
      shared = { message: toast(), key, time: performance.now() };
    }),
  );
});
