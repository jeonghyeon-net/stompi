import { createEffect, createSignal, For, Show } from "solid-js";
import type { Block, Kind, RigState } from "./gen/rig_pb";
import { Upload } from "./library";
import { ask, Chips, Dial, Icon, Sheet, setTab, setTuning } from "./parts";
import { save } from "./presets";
import { act, catalog, format, group, groups, kind, library, presetName, rig, rigState, throttle } from "./state";

const [editing, setEditing] = createSignal<number>();
const [adding, setAdding] = createSignal<string>();
const [tempoSheet, setTempoSheet] = createSignal(false);
const [turned, setTurned] = createSignal<{ state?: RigState; values: Record<string, number> }>({ values: {} });
const [drag, setDrag] = createSignal<{ id: number; from: number; to: number; offset: number; size: number }>();

const value = (block: Block, param: number) => {
  const t = turned();
  return (t.state === rigState() ? t.values[`${block.id}:${param}`] : undefined) ?? block.values[param] ?? 0;
};
const senders = new Map<string, (value: number) => void>();
function turn(block: Block, param: number, to: number) {
  const key = `${block.id}:${param}`;
  const t = turned();
  setTurned({ state: rigState(), values: { ...(t.state === rigState() ? t.values : {}), [key]: to } });
  if (!senders.has(key))
    senders.set(
      key,
      throttle((value) => rig.set({ id: block.id, param, value })),
    );
  senders.get(key)?.(to);
}

export const color = (name: string) => ({ "--color": `var(--${group(name)})` });
const setTempo = throttle((tempo) => rig.setTempo({ tempo }));

export function Rig() {
  return (
    <Show when={editing() === undefined} fallback={<Editor />}>
      <header>
        <button type="button" class="name" onClick={() => setTab("presets")}>
          {presetName()}
          <Show when={rigState()?.changed}>
            <i class="dot" title="Unsaved changes" />
          </Show>
        </button>
        <button type="button" class="tool" aria-label="Tuner" onClick={() => setTuning(true)}>
          <Icon name="tuner" />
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
      <main>
        <Show when={rigState()} fallback={<Missing />}>
          {(state) => (
            <>
              <div class="tempo">
                <button type="button" onClick={() => setTempoSheet(true)}>
                  <i class="beat" style={{ "animation-duration": `${60 / (state().tempo || 120)}s` }} />
                  {state().tempo.toFixed(1)} <small>BPM</small>
                </button>
                <button type="button" class="tap" onClick={() => act(() => rig.tap({}))}>
                  TAP
                </button>
              </div>
              <div class="chain">
                <For each={state().chain}>{(block, i) => <Card block={block} place={i()} />}</For>
                <button type="button" class="add" onClick={() => setAdding("")}>
                  <Icon name="plus" /> Add block
                </button>
              </div>
              <Show when={!state().chain.length}>
                <p class="dim center">The chain is empty: the guitar passes through dry.</p>
              </Show>
            </>
          )}
        </Show>
      </main>
      <Show when={adding() !== undefined}>
        <Adding />
      </Show>
      <Show when={tempoSheet()}>
        <Sheet title="Tempo" close={() => setTempoSheet(false)}>
          <Dial
            look="slider"
            range={{ title: "Tempo", unit: "BPM", min: 40, max: 300, defaultValue: 120, log: false, choices: [] }}
            value={rigState()?.tempo ?? 120}
            set={(tempo) => setTempo(Math.round(tempo * 10) / 10)}
          />
        </Sheet>
      </Show>
    </Show>
  );
}

export const Missing = () => (
  <div class="missing">
    <Icon name="pedal" />
    <h2>Looking for the pedal…</h2>
    <p class="dim">Turn StomPi on and keep the phone near it. The first time, hold the pedal's button for a second.</p>
  </div>
);

function Card(props: { block: Block; place: number }) {
  const kindOf = () => kind(props.block.kind);
  const detail = () => {
    const k = kindOf();
    if (props.block.file) return props.block.file;
    const param = k?.params[0];
    return param ? `${param.title} ${format(param, value(props.block, 0))}` : "";
  };
  const shift = () => {
    const d = drag();
    if (!d || d.id === props.block.id) return 0;
    if (d.from < props.place && props.place <= d.to) return -d.size;
    if (d.to <= props.place && props.place < d.from) return d.size;
    return 0;
  };
  let card!: HTMLDivElement;
  let timer = 0;
  let start = 0;
  let moved = false;
  const down = (e: PointerEvent & { currentTarget: HTMLElement }) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    start = e.clientY;
    moved = false;
    timer = setTimeout(() => {
      const size = card.offsetHeight + 10;
      setDrag({ id: props.block.id, from: props.place, to: props.place, offset: 0, size });
    }, 400);
  };
  const move = (e: PointerEvent) => {
    const d = drag();
    if (!d) {
      if (Math.abs(e.clientY - start) > 8) {
        moved = true;
        clearTimeout(timer);
      }
      return;
    }
    const offset = e.clientY - start;
    const count = rigState()?.chain.length ?? 1;
    const to = Math.min(count - 1, Math.max(0, d.from + Math.round(offset / d.size)));
    setDrag({ ...d, offset, to });
  };
  const up = () => {
    clearTimeout(timer);
    const d = drag();
    setDrag();
    if (!d) return moved || setEditing(props.block.id);
    if (d.to !== d.from) act(() => rig.move({ id: d.id, place: d.to }));
  };
  return (
    <div
      ref={card}
      class="card"
      classList={{ off: !props.block.on, lifted: drag()?.id === props.block.id }}
      style={{
        ...color(kindOf()?.group ?? ""),
        transform: `translateY(${drag()?.id === props.block.id ? (drag()?.offset ?? 0) : shift()}px)`,
      }}
    >
      <div class="grip" onPointerDown={down} onPointerMove={move} onPointerUp={up} onPointerCancel={() => setDrag()}>
        <Icon name={group(kindOf()?.group ?? "")} />
      </div>
      <button type="button" class="middle" onClick={() => setEditing(props.block.id)}>
        <b>{group(kindOf()?.group ?? "")}</b>
        <span>{kindOf()?.title ?? props.block.kind}</span>
        <small>{detail()}</small>
      </button>
      <button
        type="button"
        class="power"
        aria-label="On"
        aria-pressed={props.block.on}
        onClick={() => act(() => rig.switch({ id: props.block.id, on: !props.block.on }))}
      >
        <Icon name="power" />
      </button>
    </div>
  );
}

function Adding() {
  const kinds = (name: string) => catalog()?.kinds.filter((k) => group(k.group) === name) ?? [];
  const add = (k: Kind) => {
    setAdding();
    act(() => rig.add({ kind: k.name, place: rigState()?.chain.length ?? 0 }));
  };
  return (
    <Sheet title={adding() || "Add block"} close={() => setAdding()}>
      <div class="groups">
        <Show
          when={adding()}
          fallback={
            <For each={groups.filter((name) => kinds(name).length)}>
              {(name) => (
                <button type="button" class="group" style={color(name)} onClick={() => setAdding(name)}>
                  <Icon name={name} />
                  {name}
                </button>
              )}
            </For>
          }
        >
          {(name) => (
            <For each={kinds(name())}>
              {(k) => (
                <button type="button" class="group" style={color(name())} onClick={() => add(k)}>
                  <Icon name={name()} />
                  {k.title}
                </button>
              )}
            </For>
          )}
        </Show>
      </div>
    </Sheet>
  );
}

function Editor() {
  const block = () => rigState()?.chain.find((b) => b.id === editing());
  createEffect(() => rigState() && !block() && setEditing());
  return (
    <Show when={block()}>
      {(b) => {
        const k = () => kind(b().kind);
        const files = () => library()?.files.filter((f) => f.folder === k()?.files) ?? [];
        const step = (by: number) => {
          const all = files();
          const next = all[(all.findIndex((f) => f.name === b().file) + by + all.length) % all.length];
          if (next) act(() => rig.choose({ id: b().id, file: next.name }));
        };
        const choose = () =>
          ask(
            "Choose a file",
            files().map((f) => ({ label: f.name, run: () => act(() => rig.choose({ id: b().id, file: f.name })) })),
            files().length ? undefined : "No files yet: upload one below or in the Library.",
          );
        return (
          <>
            <header style={color(k()?.group ?? "")}>
              <button type="button" class="tool" aria-label="Back" onClick={() => setEditing()}>
                <Icon name="back" />
              </button>
              <div class="name">
                <small>{group(k()?.group ?? "")}</small>
                {k()?.title ?? b().kind}
              </div>
              <button
                type="button"
                class="pill"
                aria-pressed={b().on}
                onClick={() => act(() => rig.switch({ id: b().id, on: !b().on }))}
              >
                <Icon name="power" /> {b().on ? "On" : "Off"}
              </button>
            </header>
            <main class="editor" style={color(k()?.group ?? "")}>
              <Show when={k()?.files}>
                {(folder) => (
                  <>
                    <div class="file">
                      <button type="button" onClick={choose}>
                        <small>{folder()}</small>
                        {b().file || "None chosen"}
                        <Icon name="next" />
                      </button>
                      <button type="button" class="tool" aria-label="Previous" onClick={() => step(-1)}>
                        ▲
                      </button>
                      <button type="button" class="tool" aria-label="Next" onClick={() => step(1)}>
                        ▼
                      </button>
                    </div>
                    <Upload folder={folder()} />
                  </>
                )}
              </Show>
              <div classList={{ knobs: k()?.group !== "eq", faders: k()?.group === "eq" }}>
                <For each={k()?.params.filter((p) => !p.choices.length)}>
                  {(param) => {
                    const index = () => k()?.params.indexOf(param) ?? 0;
                    return (
                      <Dial
                        look={k()?.group === "eq" ? "fader" : "knob"}
                        range={param}
                        value={value(b(), index())}
                        set={(to) => turn(b(), index(), to)}
                      />
                    );
                  }}
                </For>
              </div>
              <For each={k()?.params.filter((p) => p.choices.length)}>
                {(param) => {
                  const index = () => k()?.params.indexOf(param) ?? 0;
                  return (
                    <section>
                      <h3>{param.title}</h3>
                      <Chips
                        choices={param.choices}
                        chosen={Math.round(value(b(), index()) - param.min)}
                        choose={(i) => turn(b(), index(), param.min + i)}
                      />
                    </section>
                  );
                }}
              </For>
              <div class="row">
                <button
                  type="button"
                  class="pill"
                  onClick={() => {
                    for (const [i, p] of k()?.params.entries() ?? []) turn(b(), i, p.defaultValue);
                  }}
                >
                  Reset block
                </button>
                <button
                  type="button"
                  class="pill danger"
                  onClick={() =>
                    ask("Remove this block?", [
                      { label: "Remove", danger: true, run: () => act(() => rig.remove({ id: b().id })) },
                    ])
                  }
                >
                  Remove
                </button>
              </div>
            </main>
          </>
        );
      }}
    </Show>
  );
}
