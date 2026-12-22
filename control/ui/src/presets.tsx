import { createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { Strip } from "./gear";
import { Icon } from "./icons";
import { Sheet, setTab } from "./layers";
import { face, faces } from "./look";
import { type Action, Away, ask, Missing, name, Search } from "./parts";
import { createSorting, news } from "./sorting";
import { act, library, presetName, rig, rigState, throttle } from "./state";
import { chain, limit } from "./turn";
import "./presets.css";

const names = () => library()?.presets ?? [];
const current = () => rigState()?.preset ?? -1;
/** The places that have a preset. */
const places = () => names().flatMap((text, place) => (text ? [place] : []));

const [wanted, setWanted] = createSignal<number>(); // ahead of the pedal, for fast steps
export const playing = () => wanted() ?? current();
export const arrived = () => void (current() === wanted() && setWanted());

const [saving, setSaving] = createSignal(false);
export const save = () => setSaving(true);

const keep = (place: number, text: string) => act(() => rig.save({ place, name: text }));

const [loading, setLoading] = createSignal<number>(); // when the pedal takes its time
export function load(place: number) {
  const go = async () => {
    const late = setTimeout(() => setLoading(place), 300);
    await act(() => rig.load({ place }));
    clearTimeout(late);
    setLoading();
  };
  if (!rigState()?.changed) return go();
  const actions: Action[] = [{ label: "Load without saving", danger: true, run: go }];
  if (current() >= 0)
    actions.unshift({
      label: `Save “${presetName()}”, then load`,
      run: async () => (await keep(current(), presetName())) && go(),
    });
  ask(`Load “${presetName(place)}”?`, actions, "The board has changes that are not saved.");
}

/** The preset before or after the one that plays, around the end. */
export function near(by: 1 | -1, from = playing()) {
  const all = places();
  const at = all.indexOf(from);
  return at < 0 ? all.at(by < 0 ? -1 : 0) : all[(at + by + all.length) % all.length];
}

const jump = throttle((place) =>
  rig.load({ place }).catch((problem) => {
    setWanted();
    throw problem;
  }),
);

/** While the feet play, changes that were not saved go without a question. */
export function step(by: 1 | -1, live: boolean) {
  const to = near(by);
  if (to === undefined || to === playing()) return;
  if (rigState()?.changed && !live) return load(to);
  setWanted(to);
  jump(to);
}

function menu(place: number) {
  const title = presetName(place);
  const actions: Action[] = [
    {
      label: "Rename",
      icon: "edit",
      run: () => name("Rename", title, "Rename", (text) => act(() => rig.renamePreset({ place, name: text }))),
    },
    {
      label: "Delete",
      icon: "trash",
      danger: true,
      run: () =>
        ask(
          `Delete “${title}”?`,
          [{ label: "Delete", danger: true, run: () => act(() => rig.delete({ place })) }],
          "It cannot be brought back.",
        ),
    },
  ];
  ask(title, actions);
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
      <Sheet title="Save preset" close={() => setSaving(false)}>
        <Strip gear={chain.map(face)} lit />
        <Show when={current() >= 0}>
          <button type="button" class="wide strong" disabled={busy()} onClick={() => done(current(), presetName())}>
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
            maxLength={60}
            enterkeyhint="done"
            value={text()}
            onInput={(event) => setText(event.currentTarget.value)}
          />
          <label class="place">
            <span class="dim">Place</span>
            <select value={place()} onChange={(event) => setPlace(+event.currentTarget.value)}>
              <For each={names()}>
                {(taken, index) => (
                  <option value={index()}>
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
      </Sheet>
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
  const stride = () => (list.firstElementChild?.clientHeight ?? 0) + gap;
  const sorting = createSorting({
    items: shown,
    at: (index) => ({ x: 0, y: index * stride() }),
    nearest: ({ y }) => limit(Math.round(y / stride()), 0, shown().length - 1),
    drop: async (from, to) => {
      const all = shown();
      if (await act(() => rig.movePreset({ from: all[from], to: all[to] }))) await news(library);
    },
    page: () => page,
  });
  onMount(() => page.scrollTo(0, seenTo));
  onCleanup(() => {
    seenTo = page.scrollTop;
  });
  const shift = (place: number, index: number) => {
    if (!sorting.lifted()) return;
    const by = sorting.spot(place).y - index * stride();
    return by ? `translateY(${by}px)` : undefined;
  };
  return (
    <section class="page">
      <header>
        <h1>Presets</h1>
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
                  {...(words() ? {} : sorting.hand(place))}
                  onClick={() => {
                    if (!words() && !sorting.tapped()) return;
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
          <p class="dim center credit">Hold a preset to move it</p>
        </Show>
      </main>
    </section>
  );
}
