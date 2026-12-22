import { createEffect, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Strip } from "./gear";
import { type Action, Away, ask, Icon, Missing, name, Search, Sheet, setTab } from "./parts";
import { act, library, presetName, rig, rigState } from "./state";
import "./presets.css";

const names = () => library()?.presets ?? [];
const current = () => rigState()?.preset ?? -1;
/** The places that have a preset. */
const places = () => names().flatMap((text, place) => (text ? [place] : []));
export const gear = (place: number) => library()?.gear[place]?.kinds ?? [];
const now = () => rigState()?.chain.map((block) => block.kind) ?? [];

export const [stage, setStage] = createSignal(false);
const [saving, setSaving] = createSignal(false);
export const save = () => setSaving(true);

const keep = (place: number, text: string) => act(() => rig.save({ place, name: text }));

export function load(place: number) {
  const go = () => act(() => rig.load({ place }));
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
export function near(by: 1 | -1, from = current()) {
  const all = places();
  const at = all.indexOf(from);
  return at < 0 ? all.at(by < 0 ? -1 : 0) : all[(at + by + all.length) % all.length];
}

export function step(by: 1 | -1) {
  const to = near(by);
  if (to !== undefined && to !== current()) load(to);
}

function menu(place: number) {
  const title = presetName(place);
  const all = places();
  const at = all.indexOf(place);
  const move = (to: number) => act(() => rig.movePreset({ from: place, to }));
  const actions: Action[] = [
    {
      label: "Rename",
      icon: "edit",
      run: () => name("Rename", title, "Rename", (text) => act(() => rig.renamePreset({ place, name: text }))),
    },
    {
      label: "Save the board here",
      icon: "save",
      run: () =>
        ask(
          `Replace “${title}”?`,
          [{ label: "Replace", danger: true, run: () => keep(place, title) }],
          "It gets the board as it is now.",
        ),
    },
  ];
  if (at > 0) actions.push({ label: "Move up", icon: "up", run: () => move(all[at - 1]) });
  if (at < all.length - 1) actions.push({ label: "Move down", icon: "down", run: () => move(all[at + 1]) });
  actions.push({
    label: "Delete",
    icon: "trash",
    danger: true,
    run: () =>
      ask(
        `Delete “${title}”?`,
        [{ label: "Delete", danger: true, run: () => act(() => rig.delete({ place })) }],
        "It cannot be brought back.",
      ),
  });
  ask(title, actions);
}

/** Saves the board: over the preset it came from, or at another place. */
export function Saving() {
  const [text, setText] = createSignal("");
  const [chosen, setPlace] = createSignal<number>();
  const place = () => chosen() ?? Math.max(0, names().indexOf(""));
  const over = () => names()[place()];
  const done = (at: number, called: string) => {
    setSaving(false);
    setText("");
    setPlace();
    return keep(at, called);
  };
  return (
    <Show when={saving()}>
      <Sheet title="Save preset" close={() => setSaving(false)}>
        <Strip kinds={now()} lit />
        <Show when={current() >= 0}>
          <button type="button" class="wide strong" onClick={() => done(current(), presetName())}>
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
            disabled={!text().trim()}
          >
            {over() ? `Replace “${over()}”` : "Save as new"}
          </button>
        </form>
      </Sheet>
    </Show>
  );
}

const [drag, setDrag] = createSignal<{ from: number; to: number; y: number }>(); // in the order shown
const [dropped, setDropped] = createSignal(false);
let seenTo = 0; // how far the list was scrolled

export function Presets() {
  const [words, setWords] = createSignal("");
  let list!: HTMLElement;
  const shown = () => places().filter((place) => names()[place].toLowerCase().includes(words().toLowerCase().trim()));
  // The cards stay where they were dropped until the pedal has them there.
  const settle = () => {
    setDropped(false);
    setDrag();
  };
  createEffect(on(library, () => dropped() && settle(), { defer: true }));
  onCleanup(() => {
    settle();
    seenTo = list.scrollTop;
  });
  onMount(() => list.scrollTo(0, seenTo));
  const drop = async () => {
    const moved = drag();
    if (!moved || dropped()) return;
    setDropped(true);
    if (moved.to === moved.from) return setTimeout(settle, 150);
    const all = shown();
    if (!(await act(() => rig.movePreset({ from: all[moved.from], to: all[moved.to] })))) settle();
  };
  return (
    <section class="page">
      <header>
        <h1>Presets</h1>
        <button type="button" class="tool" aria-label="Stage view" disabled={!library()} onClick={() => setStage(true)}>
          <Icon name="stage" />
        </button>
        <button type="button" class="tool" aria-label="Save as new" disabled={!library()} onClick={save}>
          <Icon name="plus" />
        </button>
      </header>
      <main ref={list}>
        <Search title="Search presets" value={words()} input={setWords} />
        <div class="presets" classList={{ sorting: !!drag() }}>
          <For
            each={shown()}
            fallback={
              <Show when={library()} fallback={<Away />}>
                <Missing
                  icon="presets"
                  title={words() ? "No preset has that name" : "No presets yet"}
                  text={words() ? undefined : "Build a sound on the board, then keep it here."}
                />
              </Show>
            }
          >
            {(place, at) => (
              <Card
                place={place}
                at={at()}
                count={shown().length}
                list={list}
                sortable={!words()}
                drop={drop}
                cancel={settle}
              />
            )}
          </For>
        </div>
      </main>
    </section>
  );
}

/** A preset: tap to load it, hold to move it. */
function Card(properties: {
  place: number;
  at: number;
  count: number;
  list: HTMLElement;
  sortable: boolean;
  drop: () => void;
  cancel: () => void;
}) {
  let card!: HTMLDivElement;
  let timer = 0;
  let start = { x: 0, y: 0, scroll: 0 };
  let finger = 0;
  let held = false; // the click that ends it is none
  const playing = () => properties.place === current();
  const lifted = () => drag()?.from === properties.at;
  const stride = () => card.offsetHeight + 12;
  const follow = () => {
    const y = finger - start.y + properties.list.scrollTop - start.scroll;
    const to = Math.min(properties.count - 1, Math.max(0, properties.at + Math.round(y / stride())));
    setDrag({ from: properties.at, to, y });
  };
  // A card held at an end of the list scrolls it.
  const scroll = () => {
    if (!held || dropped() || !lifted()) return;
    const box = properties.list.getBoundingClientRect();
    const [above, below] = [finger - box.top - 70, finger - box.bottom + 70];
    const by = Math.min(0, above) || Math.max(0, below);
    if (by) {
      properties.list.scrollTop += by / 6;
      follow();
    }
    requestAnimationFrame(scroll);
  };
  const down = (event: PointerEvent) => {
    held = false;
    if (!properties.sortable || drag() || (event.target as Element).closest(".tool")) return;
    start = { x: event.clientX, y: event.clientY, scroll: properties.list.scrollTop };
    finger = event.clientY;
    timer = setTimeout(() => {
      held = true;
      card.setPointerCapture(event.pointerId);
      navigator.vibrate?.(12);
      follow();
      requestAnimationFrame(scroll);
    }, 350);
  };
  const move = (event: PointerEvent) => {
    finger = event.clientY;
    if (held && lifted()) follow();
    else if (Math.hypot(event.clientX - start.x, event.clientY - start.y) > 8) clearTimeout(timer);
  };
  const up = () => {
    clearTimeout(timer);
    if (held) properties.drop();
  };
  const cancel = () => {
    clearTimeout(timer);
    if (held) properties.cancel();
  };
  onCleanup(() => clearTimeout(timer));
  const shift = () => {
    const moved = drag();
    if (!moved) return;
    if (lifted()) return `translateY(${dropped() ? (moved.to - moved.from) * stride() : moved.y}px) scale(1.02)`;
    const by =
      moved.from < properties.at && properties.at <= moved.to
        ? -1
        : moved.to <= properties.at && properties.at < moved.from
          ? 1
          : 0;
    return by ? `translateY(${by * stride()}px)` : undefined;
  };
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: holding is a shortcut, the menu moves it too
    <div
      ref={card}
      class="preset"
      classList={{ playing: playing(), lifted: lifted(), landing: dropped() }}
      style={{ transform: shift() }}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={cancel}
      onContextMenu={(event) => event.preventDefault()}
      on:touchmove={{ passive: false, handleEvent: (event) => held && event.preventDefault() }}
    >
      <button
        type="button"
        class="open"
        aria-current={playing()}
        onClick={() => {
          if (held) return;
          if (playing()) setTab("board");
          else load(properties.place);
        }}
      >
        <span class="line">
          <b>{properties.place + 1}</b>
          <span>{names()[properties.place]}</span>
          <Show when={playing() && rigState()?.changed}>
            <small>Edited</small>
          </Show>
        </span>
        <Strip kinds={gear(properties.place)} lit={playing()} />
      </button>
      <button
        type="button"
        class="tool"
        aria-label={`More for ${names()[properties.place]}`}
        onClick={() => menu(properties.place)}
      >
        <Icon name="more" />
      </button>
    </div>
  );
}
