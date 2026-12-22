import { createEffect, createSignal, Index, Show } from "solid-js";
import { Editor } from "./editor";
import type { Block, Kind } from "./gen/rig_pb";
import { color, Dial, Icon, Sheet, setTab, setTuning } from "./parts";
import { Levels } from "./pedal";
import { Picker } from "./picker";
import { load, save } from "./presets";
import { act, group, kind, library, presetName, rig, rigState, throttle } from "./state";
import { find } from "./store";

const across = 5;

const [place, setPlace] = createSignal(0);
const [adding, setAdding] = createSignal<number>();
const [sheet, setSheet] = createSignal<"tempo" | "levels">();
const [drag, setDrag] = createSignal<{ id: number; from: number; to: number; x: number; y: number }>();
const setTempo = throttle((tempo) => rig.setTempo({ tempo }));

function step(by: number) {
  const names = library()?.presets ?? [];
  const now = rigState()?.preset ?? -1;
  for (let i = 1; i <= names.length; i++) {
    const next = (((now + by * i) % names.length) + names.length) % names.length;
    if (names[next]) return load(next);
  }
}

export function Rig() {
  const chain = () => rigState()?.chain ?? [];
  createEffect(() => place() >= chain().length && setPlace(Math.max(0, chain().length - 1)));
  const add = (k: Kind, file: string) => {
    const at = adding() ?? 0;
    setAdding();
    act(() => rig.add({ kind: k.name, file, place: at })).then((done) => {
      if (!done) return;
      setPlace(at);
      const block = chain()[at];
      if (k.files && !file && block?.kind === k.name) find(block.id, k.files);
    });
  };
  return (
    <>
      <header class="rig-head">
        <button type="button" class="tool" aria-label="Previous preset" onClick={() => step(-1)}>
          <Icon name="back" />
        </button>
        <button type="button" class="name" onClick={() => setTab("presets")}>
          {presetName()}
          <Show when={rigState()?.changed}>
            <i class="dot" title="Unsaved changes" />
          </Show>
        </button>
        <button type="button" class="tool" aria-label="Next preset" onClick={() => step(1)}>
          <Icon name="next" />
        </button>
        <button
          type="button"
          class="tool"
          classList={{ lit: rigState()?.changed }}
          aria-label="Save"
          onClick={() => save()}
        >
          <Icon name="save" />
        </button>
      </header>
      <Show
        when={rigState()}
        fallback={
          <main>
            <Missing />
          </main>
        }
      >
        {(state) => (
          <main class="rig">
            <div class="grid-box">
              <div class="tempo">
                <button type="button" onClick={() => setSheet("tempo")}>
                  <i class="beat" style={{ "animation-duration": `${60 / (state().tempo || 120)}s` }} />
                  {state().tempo.toFixed(1)} <small>BPM</small>
                </button>
                <button type="button" class="tap" onClick={() => act(() => rig.tap({}))}>
                  TAP
                </button>
                <span class="space" />
                <button type="button" class="tool" aria-label="Levels" onClick={() => setSheet("levels")}>
                  <Icon name="levels" />
                </button>
                <button type="button" class="tool" aria-label="Tuner" onClick={() => setTuning(true)}>
                  <Icon name="tuner" />
                </button>
              </div>
              <div class="grid">
                <Index each={chain()}>{(block, i) => <Tile block={block()} place={i} />}</Index>
                <button type="button" class="tile plus" aria-label="Add" onClick={() => setAdding(chain().length)}>
                  <span>
                    <Icon name="plus" />
                  </span>
                  <small>Add</small>
                </button>
              </div>
            </div>
            <Show
              when={chain()[place()]}
              fallback={<p class="dim center">The chain is empty: the guitar passes through dry.</p>}
            >
              {(block) => <Editor block={block()} place={place()} />}
            </Show>
          </main>
        )}
      </Show>
      <Show when={adding() !== undefined}>
        <Picker title="Add a block" close={() => setAdding()} choose={add} />
      </Show>
      <Show when={sheet() === "tempo"}>
        <Sheet title="Tempo" close={() => setSheet()}>
          <Dial
            look="slider"
            range={{ title: "Tempo", unit: "BPM", min: 40, max: 300, defaultValue: 120, log: false, choices: [] }}
            value={rigState()?.tempo ?? 120}
            set={(tempo) => setTempo(Math.round(tempo * 10) / 10)}
          />
        </Sheet>
      </Show>
      <Show when={sheet() === "levels"}>
        <Sheet title="Pedal" close={() => setSheet()}>
          <Levels />
        </Sheet>
      </Show>
    </>
  );
}

export const Missing = () => (
  <div class="missing">
    <Icon name="pedal" />
    <h2>Looking for the pedal…</h2>
    <p class="dim">Turn StomPi on and keep the phone near it. The first time, hold the pedal's button for a second.</p>
  </div>
);

/** A block in the chain: tap to see its knobs, hold to move it. */
function Tile(props: { block: Block; place: number }) {
  const k = () => kind(props.block.kind);
  let tile!: HTMLButtonElement;
  let timer = 0;
  let start = { x: 0, y: 0 };
  let moved = false;
  const down = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    const at = e.currentTarget;
    start = { x: e.clientX, y: e.clientY };
    moved = false;
    timer = setTimeout(() => {
      at.setPointerCapture(e.pointerId);
      setDrag({ id: props.block.id, from: props.place, to: props.place, x: 0, y: 0 });
    }, 300);
  };
  const move = (e: PointerEvent) => {
    const d = drag();
    const [x, y] = [e.clientX - start.x, e.clientY - start.y];
    if (!d) {
      if (Math.hypot(x, y) < 8) return;
      moved = true;
      return clearTimeout(timer);
    }
    const [width, height] = [tile.offsetWidth, tile.offsetHeight];
    const column = Math.min(across - 1, Math.max(0, Math.round((d.from % across) + x / width)));
    const row = Math.max(0, Math.round(Math.floor(d.from / across) + y / height));
    setDrag({ ...d, x, y, to: Math.min((rigState()?.chain.length ?? 1) - 1, row * across + column) });
  };
  const up = () => {
    clearTimeout(timer);
    const d = drag();
    setDrag();
    if (!d) return moved || setPlace(props.place);
    if (d.to !== d.from) act(() => rig.move({ id: d.id, place: d.to })).then((done) => done && setPlace(d.to));
  };
  const cancel = () => {
    clearTimeout(timer);
    setDrag();
  };
  const lifted = () => drag()?.id === props.block.id;
  const shift = () => {
    const d = drag();
    if (!d) return "";
    if (lifted()) return `translate(${d.x}px, ${d.y}px)`;
    const by = d.from < props.place && props.place <= d.to ? -1 : d.to <= props.place && props.place < d.from ? 1 : 0;
    const to = props.place + by;
    const cell = (at: number) => [at % across, Math.floor(at / across)];
    const [[x0, y0], [x1, y1]] = [cell(props.place), cell(to)];
    return by ? `translate(${(x1 - x0) * 100}%, ${(y1 - y0) * 100}%)` : "";
  };
  return (
    <button
      ref={tile}
      type="button"
      class="tile"
      classList={{ off: !props.block.on, chosen: props.place === place(), lifted: lifted() }}
      style={{ ...color(k()?.group ?? ""), transform: shift() }}
      aria-label={k()?.title}
      aria-pressed={props.place === place()}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={cancel}
      onContextMenu={(e) => e.preventDefault()}
    >
      <span>
        <Icon name={group(k()?.group ?? "")} />
      </span>
      <small>{k()?.title ?? props.block.kind}</small>
    </button>
  );
}
