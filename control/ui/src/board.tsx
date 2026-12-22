import { create } from "@bufbuild/protobuf";
import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { firstBox } from "./boxes";
import { Stepper } from "./controls";
import { Editor } from "./editor";
import { Strip } from "./gear";
import { type Block, BlockSchema } from "./gen/rig_pb";
import { Grid } from "./grid";
import { Icon } from "./icons";
import { layer, live, setLive, setTab, setTuning, stayAwake } from "./layers";
import { cased } from "./look";
import { starters } from "./names";
import { Away, PedalSheet } from "./parts";
import { Bypassed, Levels, levels } from "./pedal";
import { Picker } from "./picker";
import { power, tooMuch } from "./power";
import { near, playing, save, step } from "./presets";
import { find } from "./search";
import { act, presetName, rig, rigState, soundState, throttle } from "./state";
import { add, coming, kept, put } from "./store";
import { chain, describe, flip, type Hold, limit } from "./turn";
import "./board.css";

const [chosen, setChosen] = createSignal<number>();
const [editing, setEditing] = createSignal(false);
const [picking, setPicking] = createSignal<{ replace?: Block }>();
const [open, setOpen] = createSignal<"tempo" | "levels">();
const place = () => chain.findIndex((block) => block.id === chosen());

/** The board as it is without anything over it. */
export function clearBoard() {
  setEditing(false);
  setPicking();
  setOpen();
  setLive(false);
}

async function copy(block: Block) {
  const twin = await put(kept(block), chain.indexOf(block) + 1);
  if (twin) setChosen(twin.id);
}

const sorted = "sorted the board";
export function Board() {
  const [known, setKnown] = createSignal(!!localStorage.getItem(sorted)); // how to move a block
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next, before = []) => {
        if (place() >= 0) return;
        const was = before.indexOf(chosen() ?? -1);
        // a block that got another file is a new one in the same place
        const same =
          was >= 0 && next.length === before.length && next.filter((id) => !before.includes(id)).length === 1;
        if (!same) setEditing(false);
        setChosen(next[limit(was, 0, next.length - 1)]);
      },
    ),
  );
  // the last one stays while its page leaves
  const block = createMemo<Block>((last) => chain[place()] ?? last, create(BlockSchema));

  const choose = (block: Block) => {
    if (live()) return flip(block);
    setChosen(block.id);
    setEditing(true);
  };
  return (
    <>
      <section class="page board" classList={{ crowded: chain.length > 20 }}>
        <Show when={live()}>
          <Playing />
        </Show>
        <Show
          when={rigState()}
          fallback={
            <>
              <Away />
              <Show when={live()}>
                <Dock />
              </Show>
            </>
          }
        >
          <Show when={live()} fallback={<Head />}>
            <Live />
          </Show>
          <Show when={chain.length || coming()} fallback={<Empty />}>
            <Grid
              choose={choose}
              moved={() => {
                localStorage.setItem(sorted, "yes");
                setKnown(true);
              }}
            />
          </Show>
          <Show when={live() || (chain.length > 0 && chain.length < 25)}>
            <p class="hint">{!live() && !known() && chain.length > 1 && "Hold a block to move it"}</p>
          </Show>
          <Dock />
        </Show>
      </section>
      <Show when={editing() && place() >= 0}>
        <Editor
          block={block()}
          close={() => setEditing(false)}
          choose={setChosen}
          swap={() => setPicking({ replace: block() })}
          copy={() => copy(block())}
          become={(kind) => add(kind, { replace: block().id }, block().file)}
        />
      </Show>
      <Show when={picking()} keyed>
        {({ replace }) => (
          <Picker
            replace={replace}
            close={() => setPicking()}
            choose={(kind, file, box) => {
              setPicking();
              add(kind, { replace: replace?.id }, file, box);
            }}
            explore={(gears, query) => {
              setPicking();
              find({ replace: replace?.id }, gears, query);
            }}
          />
        )}
      </Show>
      <Show when={open() === "tempo"}>
        <Tempo />
      </Show>
      <Show when={open() === "levels"}>
        <PedalSheet title="Levels" close={() => setOpen()}>
          <Levels />
        </PedalSheet>
      </Show>
    </>
  );
}

function Head() {
  const state = () => {
    if (rigState()?.late && chain.length) return tooMuch;
    const place = playing();
    const saved = place < 0 ? "Not saved yet" : `Preset ${place + 1}`;
    return [
      saved,
      place >= 0 && rigState()?.changed && "edited",
      power() > 0.7 && `power ${Math.round(100 * power())}%`,
    ]
      .filter(Boolean)
      .join(", ");
  };
  return (
    <header>
      <button type="button" class="preset-name" onClick={() => setTab("presets")}>
        <h1 class="short" classList={{ long: presetName(playing()).length > 20 }}>
          {presetName(playing())}
        </h1>
        <small class="short" classList={{ late: rigState()?.late && !!chain.length }}>
          {state()}
        </small>
      </button>
      <button
        type="button"
        class="pill save"
        classList={{ lit: rigState()?.changed && !!chain.length }}
        disabled={!chain.length}
        onClick={() => save()}
      >
        Save
      </button>
    </header>
  );
}

/** What holds while the feet play, also when the pedal is away. */
function Playing() {
  stayAwake();
  layer(() => setLive(false));
  return null;
}

/** The preset, to read from afar while the feet play. */
function Live() {
  const tooLate = () => rigState()?.late && chain.length > 0;
  const [fit, setFit] = createSignal(1);
  /** As large as the room allows, on one line. */
  const Name = () => {
    let name!: HTMLHeadingElement;
    let sample!: HTMLSpanElement;
    onMount(() => {
      const measure = () => setFit(Math.min(1, name.clientWidth / (sample.offsetWidth + 1)));
      const watch = new ResizeObserver(() => requestAnimationFrame(measure));
      watch.observe(name);
      watch.observe(sample);
      onCleanup(() => watch.disconnect());
    });
    return (
      <>
        <h1 class="short" ref={name}>
          {presetName(playing())}
        </h1>
        <span class="whole" ref={sample} aria-hidden="true">
          {presetName(playing())}
        </span>
      </>
    );
  };
  return (
    // always as high, so that nothing moves under the foot
    <header class="live" aria-live="polite">
      <div class="playing" style={{ "--fit": fit() }}>
        <Show
          when={playing() >= 0}
          fallback={
            <div class="unsaved">
              <Name />
              <small>{chain.length ? "Not saved yet" : ""}</small>
            </div>
          }
        >
          <div>
            <b>{playing() + 1}</b>
            <small classList={{ saved: !rigState()?.changed }}>Edited</small>
          </div>
          <Name />
        </Show>
      </div>
      <Show
        when={soundState()?.bypass}
        fallback={
          <Show when={tooLate()}>
            <p class="pill late">
              <span>Too much.</span> <span>Turn one off</span>
            </p>
          </Show>
        }
      >
        <Bypassed />
      </Show>
    </header>
  );
}

const Steps = () => (
  <span class="steps">
    <For each={[-1, 1] as const}>
      {(by) => (
        <button
          type="button"
          aria-label={by < 0 ? "Previous preset" : "Next preset"}
          disabled={near(by) === undefined}
          onClick={() => step(by, live())}
        >
          <Icon name={by < 0 ? "back" : "next"} />
          <Show when={live()}>
            <small class="short">{presetName(near(by))}</small>
          </Show>
        </button>
      )}
    </For>
    <Show when={!live()}>
      <small aria-hidden="true">Preset</small>
    </Show>
  </span>
);

const beat = (tempo: number) => ({ "animation-duration": `${60 / tempo}s` });

/** What the thumb reaches for. */
function Dock() {
  soundState.hold();
  const level = (of: "input" | "output") => describe(levels[of], soundState()?.settings?.[of] ?? 0)[0];
  const Word = (properties: { icon: string; title: string; class?: string; off?: boolean; press: () => void }) => (
    <button
      type="button"
      class={`word ${properties.class ?? ""}`}
      disabled={properties.off}
      onClick={() => properties.press()}
    >
      <Icon name={properties.icon} />
      <small>{properties.title}</small>
    </button>
  );
  const Tune = () => <Word icon="tuner" title="Tuner" off={!rigState()} press={() => setTuning(true)} />;
  /** While the feet play a finger taps the tempo at once, and holds it for the number. */
  let held = 0;
  const hand = () =>
    live()
      ? {
          onPointerDown: () => {
            act(() => rig.tap({}));
            held = setTimeout(() => setOpen("tempo"), 500);
          },
          onPointerUp: () => clearTimeout(held),
          onPointerCancel: () => clearTimeout(held),
          onContextMenu: (event: Event) => event.preventDefault(),
          onKeyDown: (event: KeyboardEvent) => event.key === "Enter" && act(() => rig.tap({})),
        }
      : { onClick: () => setOpen("tempo") };
  let dock!: HTMLDivElement;
  // a message lies right above it
  onMount(() => {
    const watch = new ResizeObserver(() =>
      document.body.style.setProperty("--dock", `${innerHeight - dock.getBoundingClientRect().top}px`),
    );
    watch.observe(dock);
    onCleanup(() => watch.disconnect());
  });
  return (
    <div class="dock" classList={{ live: live() }} ref={dock}>
      <Show when={live() && near(1) !== undefined}>
        <Steps />
      </Show>
      <Show when={!live()}>
        <button
          type="button"
          class="pill level"
          classList={{ alarm: soundState()?.bypass }}
          aria-label="Levels"
          onClick={() => setOpen("levels")}
        >
          <Icon name="levels" />
          <Show when={!soundState()?.bypass} fallback="Bypassed">
            <span>In {level("input")}</span>
            <span>Out {level("output")}</span>
          </Show>
        </button>
      </Show>
      <button
        type="button"
        class="pill tempo"
        aria-label={live() ? "Tap the tempo" : "Tempo"}
        disabled={!rigState()}
        {...hand()}
      >
        <i style={beat(rigState()?.tempo || 120)} />
        {(rigState()?.tempo ?? 120).toFixed(0)}
        <small>{live() ? "Tap" : "BPM"}</small>
      </button>
      <Show
        when={!live()}
        fallback={
          <>
            <Tune />
            <Word icon="check" title="Done" class="done" press={() => setLive(false)} />
          </>
        }
      >
        <Steps />
        <Tune />
        <Word icon="live" title="Live" press={() => setLive(true)} />
        <Word icon="plus" title="Add" class="add" press={() => setPicking({})} />
      </Show>
    </div>
  );
}

const beats = {
  title: "Tempo",
  unit: "BPM",
  min: 40,
  max: 300,
  defaultValue: 120,
  log: false,
  choices: [],
};

function Tempo() {
  const [mine, setMine] = createSignal<number>();
  createEffect(on(rigState, () => setMine(), { defer: true }));
  const send = throttle(
    (tempo) => rig.setTempo({ tempo }),
    () => setMine(),
  );
  const hold: Hold = {
    range: beats,
    value: () => mine() ?? rigState()?.tempo ?? 120,
    set: (to) => {
      const tempo = limit(Math.round(to), beats.min, beats.max);
      setMine(tempo);
      send(tempo);
    },
  };
  return (
    <PedalSheet title="Tempo" close={() => setOpen()}>
      <Stepper hold={hold} />
      <button type="button" class="beat-pad" onPointerDown={() => act(() => rig.tap({}))}>
        <i style={beat(hold.value())} />
        Tap
      </button>
    </PedalSheet>
  );
}

function Empty() {
  const [busy, setBusy] = createSignal(false);
  const start = async (kinds: string[]) => {
    setBusy(true);
    for (const [place, kind] of kinds.entries()) if (!(await act(() => rig.add({ kind, place })))) break;
    setBusy(false);
  };
  return (
    <div class="empty">
      <h2>Nothing on the board</h2>
      <p>The guitar goes straight through.{live() ? "" : " Add something, or start with one of these."}</p>
      <Show when={!live()}>
        <div class="starters">
          <For each={starters}>
            {({ title, kinds }) => (
              <button type="button" disabled={busy()} onClick={() => start(kinds)}>
                <b>{title}</b>
                <Strip gear={kinds.map((kind) => ({ kind, look: cased(kind, firstBox()) }))} />
              </button>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
