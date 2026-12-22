import { createEffect, createSignal, For, on, onCleanup, Show } from "solid-js";
import { Asked } from "./controls";
import { Editor } from "./editor";
import { Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Grid } from "./grid";
import { starters } from "./names";
import { Icon, Sheet, setTab, setTuning } from "./parts";
import { Levels } from "./pedal";
import { Picker } from "./picker";
import { save, step } from "./presets";
import { act, kind, presetName, rig, rigState, soundState, throttle, unknown } from "./state";
import { chain, type Hold, knock, limit, said, setAsked, turn, value } from "./turn";
import "./board.css";

const [chosen, setChosen] = createSignal<number>();
const [editing, setEditing] = createSignal(false);
const [feet, setFeet] = createSignal(false); // the blocks are foot switches
const [picking, setPicking] = createSignal<{ place: number; replace?: Block }>();
const [tempo, setTempo] = createSignal(false);
const [levels, setLevels] = createSignal(false);
const place = () => chain.findIndex((block) => block.id === chosen());

// The next block that comes into the chain is the one that the hand just put there.
let welcome: ((block?: Block) => void) | undefined;
async function put(kind: string, where: { place?: number; replace?: number; file?: string }) {
  const coming = new Promise<Block | undefined>((done) => {
    welcome = done;
    setTimeout(done, 3000);
  });
  const block = (await act(() => rig.add({ kind, ...where }))) ? await coming : undefined;
  welcome = undefined;
  return block;
}

async function copy(block: Block) {
  const { kind, file, on } = block;
  const values = block.values.map((_, index) => value(block, index));
  const twin = await put(kind, { place: chain.indexOf(block) + 1, file });
  if (!twin) return;
  values.forEach((to, index) => {
    if (to !== value(twin, index)) turn(twin, index, to);
  });
  if (!on) act(() => rig.switch({ id: twin.id, on }));
}

export function Board() {
  let ids: number[] = [];
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next) => {
        const fresh = chain.find((block) => !ids.includes(block.id));
        if (fresh && welcome) {
          setChosen(fresh.id);
          welcome(fresh);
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
    knock(12);
    act(() => rig.switch({ id: block.id, on: !block.on }));
  };
  return (
    <>
      <section class="page board" classList={{ unlinked: !rigState() }}>
        <Show when={there()} fallback={<NoPedal />}>
          <Head />
          <Show when={chain.length} fallback={<Empty />}>
            <Grid choose={choose} feet={feet()} fresh={chosen()} />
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
            add={(place) => setPicking({ place })}
            copy={() => copy(block())}
          />
        )}
      </Show>
      <Show when={picking()}>
        {(where) => (
          <Picker
            title={where().replace ? "Replace" : "Add"}
            start={kind(where().replace?.kind ?? "")?.group}
            close={() => setPicking()}
            choose={({ name }, file) => {
              const { place, replace } = where();
              setPicking();
              put(name, replace ? { replace: replace.id, file } : { place, file });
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
    const place = rigState()?.preset ?? -1;
    return [place < 0 ? "Not saved yet" : `Preset ${place + 1}`, place >= 0 && rigState()?.changed && "edited"];
  };
  return (
    <header>
      <button type="button" class="preset-name" onClick={() => setTab("presets")}>
        <h1>{presetName()}</h1>
        <small>{state().filter(Boolean).join(", ")}</small>
      </button>
      <button type="button" class="save" classList={{ lit: rigState()?.changed }} onClick={() => save()}>
        Save
      </button>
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
        <span classList={{ danger: rigState()?.late || percent() > 90 }}>
          {rigState()?.late ? "Too much for the pedal" : `Power ${percent()} %`}
        </span>
      </button>
    </Show>
  );
}

/** What the thumb reaches for. */
const Dock = () => (
  <div class="dock">
    <span class="steps-pair">
      <button type="button" aria-label="Previous preset" onClick={() => step(-1)}>
        <Icon name="back" />
      </button>
      <button type="button" aria-label="Next preset" onClick={() => step(1)}>
        <Icon name="next" />
      </button>
    </span>
    <button type="button" class="tempo" aria-label="Tempo" onClick={() => setTempo(true)}>
      <i style={{ "animation-duration": `${60 / (rigState()?.tempo || 120)}s` }} />
      {(rigState()?.tempo ?? 120).toFixed(0)}
    </button>
    <button type="button" aria-label="Tuner" onClick={() => setTuning(true)}>
      <Icon name="tuner" />
    </button>
    <button type="button" aria-label="Foot switches" aria-pressed={feet()} onClick={() => setFeet(!feet())}>
      <Icon name="foot" />
    </button>
    <button type="button" class="add" aria-label="Add" onClick={() => setPicking({ place: chain.length })}>
      <Icon name="plus" />
    </button>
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
        <button type="button" aria-label="Slower" onClick={() => hold.set(hold.value() - 1)}>
          −
        </button>
        <button type="button" class="beats" onClick={() => setAsked(hold)}>
          {hold.value().toFixed(0)}
          <small>BPM</small>
        </button>
        <button type="button" aria-label="Faster" onClick={() => hold.set(hold.value() + 1)}>
          +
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

function NoPedal() {
  return (
    <div class="no-pedal">
      <Icon name="pedal" />
      <Show
        when={unknown()}
        fallback={
          <>
            <h2>Looking for the pedal…</h2>
            <p>Turn StomPi on and keep the phone near it.</p>
          </>
        }
      >
        <h2>This phone is new to the pedal</h2>
        <p>Hold the pedal's button until its light blinks.</p>
      </Show>
    </div>
  );
}
