import { createEffect, createSignal, For, on, onCleanup, Show } from "solid-js";
import { boxPlace } from "./boxes";
import { tooMuch } from "./capacity";
import { Asked } from "./controls";
import { Editor } from "./editor";
import { Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Grid, plays } from "./grid";
import { starters } from "./names";
import { away, Icon, Sheet, setTab, setTuning, stayAwake } from "./parts";
import { Levels } from "./pedal";
import { Picker } from "./picker";
import { arrived, near, playing, save, step } from "./presets";
import { find } from "./search";
import { act, kind, presetName, rig, rigState, soundState, throttle } from "./state";
import { put, type Where } from "./store";
import { chain, flip, type Hold, limit, said, setAsked, turn, value } from "./turn";
import "./board.css";

const [chosen, setChosen] = createSignal<number>();
const [fresh, setFresh] = createSignal<number>(); // the one that lands now
const [editing, setEditing] = createSignal(false);
const [feet, setFeet] = createSignal(false); // the blocks are foot switches
const [picking, setPicking] = createSignal<{ place: number; replace?: Block }>();
const [tempo, setTempo] = createSignal(false);
const [levels, setLevels] = createSignal(false);
const target = ({ place, replace }: { place: number; replace?: Block }): Where =>
  replace ? { replace: replace.id } : { place };
const place = () => chain.findIndex((block) => block.id === chosen());

// The next block that comes into the chain is the one that the hand just put there.
let welcome: ((block?: Block) => void) | undefined;
async function add(kind: string, where: Where, file?: string) {
  const coming = new Promise<Block | undefined>((done) => {
    welcome = done;
    setTimeout(done, 3000);
  });
  const block = (await act(() => put(kind, where, file))) ? await coming : undefined;
  welcome = undefined;
  return block;
}

async function copy(block: Block) {
  const { kind, file, on } = block;
  const values = block.values.map((_, index) => value(block, index));
  const twin = await add(kind, { place: chain.indexOf(block) + 1 }, file);
  if (!twin) return;
  values.forEach((to, index) => {
    if (to !== value(twin, index)) turn(twin, index, to);
  });
  if (!on) act(() => rig.switch({ id: twin.id, on }));
}

export function Board() {
  let ids: number[] = [];
  createEffect(on(rigState, arrived));
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next) => {
        const newest = chain.find((block) => !ids.includes(block.id));
        if (newest && welcome) {
          setChosen(newest.id);
          setFresh(newest.id);
          setTimeout(setFresh, 500);
          welcome(newest);
        } else if (place() < 0) {
          const was = ids.indexOf(chosen() ?? -1);
          // a block that got another file is a new one in the same place
          if (was < 0 || next.length !== ids.length) setEditing(false);
          setChosen(next[Math.min(Math.max(0, was), next.length - 1)]);
        }
        ids = next;
      },
    ),
  );

  // A short break in the connection leaves the board where it is.
  const [there, setThere] = createSignal(!!rigState());
  createEffect(() => {
    if (rigState()) return setThere(true);
    const gone = setTimeout(() => setThere(false), 4000);
    onCleanup(() => clearTimeout(gone));
  });
  const choose = (block: Block) => {
    if (!feet()) {
      setChosen(block.id);
      return setEditing(true);
    }
    flip(block);
  };
  return (
    <>
      <section class="page board" classList={{ unlinked: !rigState() }}>
        <Show when={there()} fallback={<NoPedal />}>
          <Show when={feet()} fallback={<Head />}>
            <Live />
          </Show>
          <Show when={chain.length} fallback={<Empty />}>
            <Grid choose={choose} feet={feet()} fresh={fresh()} />
          </Show>
          <Facts />
          <Dock />
        </Show>
      </section>
      <Show when={editing() && chain[place()]}>
        {(block) => (
          <Editor
            block={block()}
            close={() => setEditing(false)}
            choose={setChosen}
            swap={() => setPicking({ place: place(), replace: block() })}
            copy={() => copy(block())}
            become={(kind) => add(kind, { replace: block().id }, block().file)}
          />
        )}
      </Show>
      <Show when={picking()}>
        {(where) => (
          <Picker
            title={where().replace ? "Replace" : "Add"}
            start={plays(where().replace)?.pack.group ?? kind(where().replace?.kind ?? "")?.group}
            close={() => setPicking()}
            choose={async (kind, file, wanted) => {
              const to = target(where());
              const now = where().replace;
              setPicking();
              // another cabinet keeps its microphone
              const block = wanted !== undefined && now?.kind === kind ? now : await add(kind, to, file);
              if (block && wanted !== undefined) turn(block, boxPlace(), wanted);
            }}
            explore={(gears, query) => {
              const to = target(where());
              setPicking();
              find(to, gears, query);
            }}
          />
        )}
      </Show>
      <Show when={tempo()}>
        <Tempo />
      </Show>
      <Show when={levels()}>
        <Sheet title="Levels" close={() => setLevels(false)}>
          <Levels />
        </Sheet>
      </Show>
      <Asked />
    </>
  );
}

function Head() {
  const state = () => {
    const place = playing();
    return [place < 0 ? "Not saved yet" : `Preset ${place + 1}`, place >= 0 && rigState()?.changed && "edited"];
  };
  return (
    <header>
      <button type="button" class="preset-name" onClick={() => setTab("presets")}>
        <h1>{presetName(playing())}</h1>
        <small>{state().filter(Boolean).join(", ")}</small>
      </button>
      <button type="button" class="save" classList={{ lit: rigState()?.changed }} onClick={() => save()}>
        Save
      </button>
    </header>
  );
}

/** The preset, to read from afar while the feet play. */
function Live() {
  stayAwake();
  return (
    <header class="live" aria-live="polite">
      <b>{playing() < 0 ? "–" : playing() + 1}</b>
      <h1>{presetName(playing())}</h1>
    </header>
  );
}

const decibels = { unit: "dB", min: -24, max: 24, choices: [], title: "", defaultValue: 0, log: false };

/** What there is to know at a glance, and the way to the levels. */
function Facts() {
  soundState.hold();
  const percent = () => Math.round(100 * (rigState()?.full ?? 0));
  return (
    <Show when={!feet()} fallback={<p class="facts-line">Tap a block to turn it on or off</p>}>
      <button type="button" class="facts-line" onClick={() => setLevels(true)}>
        <span>In {said(decibels, soundState()?.settings?.input ?? 0)}</span>
        <span>Out {said(decibels, soundState()?.settings?.output ?? 0)}</span>
        <Show when={soundState()?.bypass}>
          <span class="danger">Bypassed</span>
        </Show>
        <span classList={{ danger: rigState()?.late || percent() > 85 }}>
          {rigState()?.late ? tooMuch : `Power ${percent()}%`}
        </span>
      </button>
    </Show>
  );
}

/** What the thumb reaches for. */
const Dock = () => (
  <div class="dock" classList={{ feet: feet() }}>
    <span class="steps-pair">
      <For each={[-1, 1] as const}>
        {(by) => (
          <button
            type="button"
            aria-label={by < 0 ? "Previous preset" : "Next preset"}
            disabled={near(by) === undefined}
            onClick={() => step(by, feet())}
          >
            <Icon name={by < 0 ? "back" : "next"} />
            <Show when={feet()}>
              <small>{presetName(near(by))}</small>
            </Show>
          </button>
        )}
      </For>
    </span>
    <button type="button" class="tempo" aria-label="Tempo" onClick={() => setTempo(true)}>
      <i style={{ "animation-duration": `${60 / (rigState()?.tempo || 120)}s` }} />
      {(rigState()?.tempo ?? 120).toFixed(0)}
    </button>
    <button type="button" aria-label="Tuner" onClick={() => setTuning(true)}>
      <Icon name="tuner" />
    </button>
    <button type="button" aria-label="Play live" aria-pressed={feet()} onClick={() => setFeet(!feet())}>
      <Icon name="foot" />
    </button>
    <Show when={!feet()}>
      <button type="button" class="add" aria-label="Add" onClick={() => setPicking({ place: chain.length })}>
        <Icon name="plus" />
      </button>
    </Show>
  </div>
);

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
  const send = throttle((tempo) => rig.setTempo({ tempo }));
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
    <Sheet title="Tempo" close={() => setTempo(false)}>
      <div class="tempo-sheet">
        <button type="button" class="round" aria-label="Slower" onClick={() => hold.set(hold.value() - 1)}>
          <Icon name="minus" />
        </button>
        <button type="button" class="beats" onClick={() => setAsked(hold)}>
          {hold.value().toFixed(0)}
          <small>BPM</small>
        </button>
        <button type="button" class="round" aria-label="Faster" onClick={() => hold.set(hold.value() + 1)}>
          <Icon name="plus" />
        </button>
        <button type="button" class="beat-pad" onPointerDown={() => act(() => rig.tap({}))}>
          <i style={{ "animation-duration": `${60 / hold.value()}s` }} />
          Tap
        </button>
      </div>
    </Sheet>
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
      <p>The guitar goes straight through. Tap + to add a pedal or an amp, or start with one of these.</p>
      <div class="starters">
        <For each={starters}>
          {({ title, kinds }) => (
            <button type="button" disabled={busy()} onClick={() => start(kinds)}>
              <span>
                <For each={kinds}>{(kind) => <Gear kind={kind} />}</For>
              </span>
              <b>{title}</b>
            </button>
          )}
        </For>
      </div>
    </div>
  );
}

const NoPedal = () => (
  <div class="no-pedal">
    <Icon name="pedal" />
    <h2>{away().title}</h2>
    <p>{away().text}</p>
  </div>
);
