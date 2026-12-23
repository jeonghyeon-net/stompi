import { createEffect, createMemo, createRoot, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { severalScenes, stage } from "./feet";
import { Strip } from "./gear";
import type { RigState } from "./gen/rig_pb";
import { forgetSteps } from "./history";
import { Icon } from "./icons";
import { broad, byFinger, farewell, mouse, point, setTab, wide } from "./layers";
import { face, faces } from "./look";
import { type Action, Away, askOf, Missing, name, PedalSheet, Search } from "./parts";
import { memorize, recall } from "./pedals";
import { add } from "./scenes";
import { createSorting, news, until } from "./sorting";
import {
  act,
  library,
  linger,
  parting,
  partNow,
  partWith,
  presetName,
  renewed,
  rig,
  rigState,
  say,
  settle,
  toast,
} from "./state";
import { drop } from "./store";
import { chain, limit } from "./turn";
import "./presets.css";

const parted = (place: number) => `preset ${place}`;
const names = createRoot(() =>
  createMemo(() => (library()?.presets ?? []).map((name, place) => (parting().includes(parted(place)) ? "" : name))),
);
const begun = "new board";
let emptied = false; // since then
let ended: RigState | undefined; // what came in its place
/** The preset that was left for a new board: the pedal still tells that it plays. */
const [left, setLeft] = createSignal<number | undefined>(JSON.parse(recall(begun) ?? "null") ?? undefined);
const leave = (place?: number) => {
  emptied = false;
  setLeft(place);
  memorize(begun, JSON.stringify(place ?? null));
};
const current = () => (left() === undefined ? (rigState()?.preset ?? -1) : -1);
/** The places that have a preset. */
const places = () => names().flatMap((text, place) => (text ? [place] : []));

/** The preset that is on its way to the board. Until it is there, nothing can be done to the blocks of the last one. */
export const [next, setNext] = createSignal<number>();
/** The same, once the pedal takes its time. */
export const loading = createRoot(() => {
  const [late, setLate] = createSignal(false);
  createEffect(
    on(
      createMemo(() => next() !== undefined),
      (waits) => {
        setLate(false);
        if (!waits) return;
        const timer = setTimeout(() => setLate(true), 300);
        onCleanup(() => clearTimeout(timer));
      },
    ),
  );
  return () => (late() ? next() : undefined);
});
export const playing = () => next() ?? current();
createRoot(() =>
  createEffect(
    on(rigState, (state) => {
      if (state && left() !== undefined) {
        emptied ||= state.changed && !state.chain.length;
        // the news of a save before it was begun may still come: only once it is empty, something else ended it
        if (state.preset !== left() || (emptied && !state.changed)) {
          ended = state;
          leave();
        }
      }
    }),
  ),
);

const [saving, setSaving] = createSignal(false);
export const save = () => setSaving(true);
/** Saves at once, over the preset that the board came from. A new board has to get a name first. */
export async function saveNow() {
  if (!chain.length || next() !== undefined) return;
  const place = current();
  if (place < 0) {
    point(document.querySelector(".save"));
    return save();
  }
  if (await keep(place, presetName(place))) say(`“${presetName(place)}” is saved.`);
}

async function keep(place: number, text: string) {
  await partNow(); // it may be the place of the one that goes
  const kept = await act(() => rig.save({ place, name: text }));
  if (kept) leave();
  return kept;
}

let last: Promise<unknown> = Promise.resolve();
let played = false; // the one on its way was wanted while the feet play, without a question
let lostBoard: ReturnType<typeof toast>; // the message that brings one back
/**
 * Has the pedal put a preset on the board, or the board that was not saved, and tells whether it did. Of several that are
 * wanted fast, only the newest comes.
 */
function bring(place: number, { live = false, back }: { live?: boolean; back?: number } = {}) {
  if (toast() !== lostBoard) settle();
  forgetSteps();
  played = live;
  setNext(place);
  const mine = last.then(async () => {
    if (next() !== place) return;
    const before = rigState();
    const there = () => {
      const now = rigState();
      if (!now || !before || now === before) return false;
      return renewed(now, before) || (back === undefined && now.preset === place && !now.changed);
    };
    const done = await act(() => (back === undefined ? rig.load({ place }) : rig.recover({})));
    if (done) {
      await until(rigState, () => next() !== place || there()); // it may come after the answer
      leave(place < 0 ? back : undefined);
    }
    if (next() === place) setNext();
    return done;
  });
  last = mine;
  return mine;
}
export const load = (place: number) => instead("Load", `“${presetName(place)}”`, () => bring(place));

/** Takes everything off the board, for a sound of its own. */
async function clear() {
  await last; // it would only empty the board of before
  settle();
  forgetSteps();
  leave(rigState()?.preset ?? -1);
  for (const { id } of [...chain].reverse())
    if (!(await drop(id))) {
      leave();
      return false;
    }
  return true;
}
const begin = () =>
  instead("Begin", "a new board", () => {
    setTab("board");
    clear();
  });

/** Does something that takes the place of the board, and asks first when that would lose changes. */
function instead(what: string, of: string, go: () => unknown) {
  if (next() !== undefined || !rigState()?.changed || !chain.length) return go();
  const [place, title] = [current(), presetName(current())];
  const actions: Action[] = [{ label: `${what} without saving`, danger: true, run: go }];
  if (place >= 0)
    actions.unshift({
      label: `Save “${title}”, then ${what.toLowerCase()}`,
      run: async () => (await keep(place, title)) && go(),
    });
  const board = () => [current(), presetName(current()), rigState()?.changed, ...chain.map(({ id }) => id)].join();
  askOf(board, `${what} ${of}?`, actions, "The board has changes that are not saved.");
}

/** The preset before or after the one that plays, around the end. */
export function near(by: 1 | -1, from = playing()) {
  const all = places();
  const at = all.indexOf(from);
  return at < 0 ? all.at(by < 0 ? -1 : 0) : all[(at + by + all.length) % all.length];
}

/** While the feet play, changes that were not saved go without a question, and can come back. */
export function step(by: 1 | -1, live: boolean) {
  const to = near(by);
  if (to === undefined || to === playing()) return;
  if (live) leap(to);
  else load(to);
}
/** Goes to a preset at once, also to the one that plays, as it was saved. An older pedal brings nothing back. */
export const leap = (to: number) => (stage()?.boards ? bring(to, { live: true }) : load(to));

function offerBack(place: number, back: number) {
  const text = place < 0 ? "New board was not saved." : `Changes to “${presetName(place)}” were not saved.`;
  const run = async () => (await bring(place, { live: true, back })) ?? offerBack(place, back);
  // what is changed now is another board, which the one before must not take away
  say(text, run, undefined, () => !!rigState()?.changed);
  lostBoard = toast();
}
let known: RigState | undefined;
/** A foot that loads another preset asks nobody: the pedal keeps what it left unsaved. */
createRoot(() =>
  createEffect(
    on(rigState, (state) => {
      const before = known;
      known = state ?? known;
      if (!state || !before || !renewed(state, before)) return;
      forgetSteps();
      const [now, last] = [state.stage?.boards, before.stage?.boards];
      if (now && last && now.unsaved > last.unsaved && (next() === undefined || played))
        offerBack(ended === state ? -1 : now.preset, now.preset);
      else if (lostBoard && lostBoard === toast()) linger();
    }),
  ),
);

/** Loads a preset and keeps it at the next free place too, to make another of it. */
function copy(place: number) {
  const free = names().indexOf("");
  const title = presetName(place);
  if (free < 0) return say("Every place is taken. Delete a preset first.");
  instead("Duplicate", `“${title}”`, async () => {
    if (!(await bring(place))) return;
    if (await keep(free, `${title.slice(0, 55)} copy`)) say(`“${title} copy” is preset ${free + 1}, and on the board.`);
  });
}

function remove(place: number) {
  const known = library()?.presets[place];
  partWith([parted(place)], `“${presetName(place)}” is deleted.`, async () => {
    if (await act(() => rig.delete({ place }))) await until(library, () => library()?.presets[place] !== known);
  });
}

async function move(from: number, to: number) {
  await partNow();
  if (await act(() => rig.movePreset({ from, to }))) await news(library);
}

function menu(place: number, at?: DOMRect, held?: () => boolean) {
  const title = presetName(place);
  const same = () => names()[place];
  const mine = places().indexOf(place);
  const [before, after] = [places()[mine - 1], places()[mine + 1]];
  const over = () => {
    const text = "The board takes its place, and it cannot be brought back.";
    askOf(same, `Replace “${title}”?`, [{ label: "Replace", danger: true, run: () => keep(place, title) }], text);
  };
  const actions: Action[] = [
    {
      label: "Rename",
      icon: "edit",
      run: () => name("Rename", title, "Rename", (text) => act(() => rig.renamePreset({ place, name: text }))),
    },
    { label: "Duplicate", icon: "copy", run: () => copy(place) },
    ...(place === current() && stage() && !severalScenes() ? [{ label: "Add a scene", icon: "scene", run: add }] : []),
    ...(chain.length && place !== current() ? [{ label: "Save the board here", icon: "download", run: over }] : []),
    ...(before === undefined ? [] : [{ label: "Move up", icon: "up", run: () => move(place, before) }]),
    ...(after === undefined ? [] : [{ label: "Move down", icon: "list", run: () => move(place, after) }]),
    {
      label: "Delete",
      icon: "trash",
      danger: true,
      run: () => remove(place),
    },
  ];
  return askOf(same, title, actions, undefined, { at, held });
}

/** Saves the board: over the preset it came from, or at another place. */
export function Saving() {
  const [text, setText] = createSignal("");
  const [chosen, setPlace] = createSignal<number>();
  const [busy, setBusy] = createSignal(false);
  const place = () => chosen() ?? Math.max(0, names().indexOf(""));
  const over = () => names()[place()];
  const done = async (at: number, called: string) => {
    setBusy(true);
    const kept = await keep(at, called);
    setBusy(false);
    if (!kept) return;
    setSaving(false);
    setText("");
    setPlace();
  };
  return (
    <Show when={saving()}>
      <PedalSheet title="Save preset" close={() => setSaving(false)}>
        <Strip gear={chain.map(face)} lit />
        <Show when={current() >= 0}>
          <button
            type="button"
            class="wide strong"
            data-first={!byFinger()}
            disabled={busy()}
            onClick={() => done(current(), presetName())}
          >
            Save “{presetName()}”
          </button>
          <p class="or">or keep it as another one</p>
        </Show>
        <form
          class="ask"
          onSubmit={(event) => {
            event.preventDefault();
            done(place(), text().trim());
          }}
        >
          <input
            placeholder="Name"
            aria-label="Name"
            data-first={current() < 0 && !byFinger()}
            maxLength={60}
            enterkeyhint="done"
            value={text()}
            onInput={(event) => setText(event.currentTarget.value)}
          />
          <label class="place">
            <span class="dim">Place</span>
            <select onChange={(event) => setPlace(+event.currentTarget.value)}>
              <For each={names()}>
                {(taken, index) => (
                  <option value={index()} selected={index() === place()}>
                    {index() + 1} – {taken || "empty"}
                  </option>
                )}
              </For>
            </select>
          </label>
          <button
            type="submit"
            class="wide"
            classList={{ strong: current() < 0, danger: !!over() }}
            disabled={busy() || !text().trim()}
          >
            {over() ? `Replace “${over()}”` : "Save as new"}
          </button>
        </form>
      </PedalSheet>
    </Show>
  );
}

let seenTo = 0; // how far the list was scrolled
const gap = 8;

export function Presets() {
  const [words, setWords] = createSignal("");
  let page!: HTMLElement;
  let list!: HTMLDivElement;
  const shown = () => places().filter((place) => names()[place].toLowerCase().includes(words().toLowerCase().trim()));
  const across = () => 1;
  const width = () => (list.firstElementChild?.clientWidth ?? 0) + gap;
  const high = () => (list.firstElementChild?.clientHeight ?? 0) + gap;
  const at = (index: number) => ({ x: (index % across()) * width(), y: Math.floor(index / across()) * high() });
  const sorting = createSorting({
    items: shown,
    at,
    nearest: ({ x, y }) => {
      const column = limit(Math.round(x / width()), 0, across() - 1);
      return limit(Math.round(y / high()) * across() + column, 0, shown().length - 1);
    },
    drop: async (from, to) => {
      const all = shown();
      await move(all[from], all[to]);
    },
    page: () => page,
    fixed: () => !!words(),
    menu,
  });
  let whole!: HTMLElement;
  if (wide() && !broad()) farewell(() => whole);
  onMount(() => page.scrollTo(0, seenTo));
  onCleanup(() => {
    seenTo = page.scrollTop;
  });
  const shift = (place: number, index: number) => {
    if (!sorting.lifted()) return;
    const [now, home] = [sorting.spot(place), at(index)];
    return `translate(${now.x - home.x}px, ${now.y - home.y}px)`;
  };
  return (
    <section class="page listing" ref={whole}>
      <header>
        <h1>Presets</h1>
        <Show when={rigState()}>
          <button type="button" class="pill new" onClick={begin}>
            <Icon name="plus" /> New
          </button>
        </Show>
      </header>
      <main ref={page}>
        <Search title="Search presets" value={words()} input={setWords} />
        <div class="presets" classList={{ sorting: !!sorting.lifted() }} ref={list}>
          <For
            each={shown()}
            fallback={
              <Show when={library()} fallback={<Away />}>
                <Missing
                  icon={words() ? "search" : "presets"}
                  title={words() ? "No preset has that name" : "No presets yet"}
                  text={words() ? undefined : "Build a sound on the board, then keep it here."}
                />
              </Show>
            }
          >
            {(place, index) => (
              <div
                class="preset"
                classList={{
                  playing: place === current(),
                  loading: place === loading(),
                  loose: sorting.lifted()?.item === place && sorting.lifted()?.loose,
                }}
                style={{ transform: shift(place, index()) }}
              >
                <button
                  type="button"
                  class="open"
                  aria-current={place === current()}
                  on:touchmove={{ passive: false, handleEvent: sorting.guard }}
                  {...sorting.hand(place)}
                  onClick={() => {
                    if (!sorting.tapped()) return;
                    if (place === current()) setTab("board");
                    else load(place);
                  }}
                >
                  <span class="line">
                    <b>{place + 1}</b>
                    <span class="short">{names()[place]}</span>
                    <Show when={place === current() && rigState()?.changed}>
                      <small>Edited</small>
                    </Show>
                    <Show when={place === loading()}>
                      <small role="status">Loading…</small>
                    </Show>
                  </span>
                  <Strip gear={faces(library()?.gear[place])} lit={place === current()} />
                </button>
                <button
                  type="button"
                  class="tool"
                  aria-label={`More for ${names()[place]}`}
                  onClick={() => menu(place)}
                >
                  <Icon name="more" />
                </button>
              </div>
            )}
          </For>
        </div>
        <Show when={places().length > 1 && !words()}>
          <p class="dim center credit">
            {mouse() ? "Drag a preset to move it, right click for more" : "Hold a preset to move it, or for more"}
          </p>
        </Show>
      </main>
    </section>
  );
}
