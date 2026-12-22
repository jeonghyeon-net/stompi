import { createMemo, createSignal, For, Show } from "solid-js";
import type { Block, Param, RigState } from "./gen/rig_pb";
import { type Action, ask, Chips, color, Dial, Icon, Picture, Switch } from "./parts";
import { Picker } from "./picker";
import { act, kind, library, rig, rigState, throttle } from "./state";
import { find } from "./store";

const [turned, setTurned] = createSignal<{ state?: RigState; values: Record<string, number> }>({ values: {} });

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

const isSwitch = (p: Param) => p.choices.length === 2 && p.choices[0].toLowerCase() === "off";

/** The knobs of a block, under the chain. */
export function Editor(props: { block: Block; place: number }) {
  const [swapping, setSwapping] = createSignal(false);
  const b = () => props.block;
  const k = createMemo(() => kind(b().kind));
  const params = createMemo(() => (k()?.params ?? []).map((param, index) => ({ param, index })));
  const knobs = createMemo(() => params().filter((p) => !p.param.choices.length));
  const choices = createMemo(() => params().filter((p) => p.param.choices.length));
  const move = (to: number) => act(() => rig.move({ id: b().id, place: to }));
  const menu = () => {
    const count = rigState()?.chain.length ?? 0;
    const actions: Action[] = [
      { label: "Reset the knobs", run: () => params().forEach((p) => void turn(b(), p.index, p.param.defaultValue)) },
      { label: "Remove", danger: true, run: () => act(() => rig.remove({ id: b().id })) },
    ];
    if (props.place < count - 1) actions.unshift({ label: "Move later", run: () => move(props.place + 1) });
    if (props.place > 0) actions.unshift({ label: "Move earlier", run: () => move(props.place - 1) });
    ask(k()?.title ?? b().kind, actions);
  };
  return (
    <section class="editor" style={color(k()?.group ?? "")}>
      <div class="head">
        <Switch on={b().on} title="On" set={(on) => act(() => rig.switch({ id: b().id, on }))} />
        <button type="button" class="kind-name" onClick={() => setSwapping(true)}>
          <b>{k()?.title ?? b().kind}</b>
          <small>{k()?.about || k()?.group}</small>
        </button>
        <button type="button" class="tool" aria-label="Swap" onClick={() => setSwapping(true)}>
          <Icon name="swap" />
        </button>
        <button type="button" class="tool" aria-label="More" onClick={menu}>
          <Icon name="more" />
        </button>
      </div>
      <Show when={k()?.files}>{(folder) => <Playing block={b()} folder={folder()} />}</Show>
      <div classList={{ knobs: k()?.name !== "eq", faders: k()?.name === "eq" }}>
        <For each={knobs()}>
          {(p) => (
            <Dial
              look={k()?.name === "eq" ? "fader" : "knob"}
              range={p.param}
              value={value(b(), p.index)}
              set={(to) => turn(b(), p.index, to)}
            />
          )}
        </For>
      </div>
      <For each={choices()}>
        {(p) => (
          <div class="choice" classList={{ line: isSwitch(p.param) }}>
            <h3>{p.param.title}</h3>
            <Show
              when={!isSwitch(p.param)}
              fallback={
                <Switch
                  on={value(b(), p.index) > 0.5}
                  title={p.param.title}
                  set={(on) => turn(b(), p.index, on ? 1 : 0)}
                />
              }
            >
              <Chips
                choices={p.param.choices}
                chosen={Math.round(value(b(), p.index) - p.param.min)}
                choose={(i) => turn(b(), p.index, p.param.min + i)}
              />
            </Show>
          </div>
        )}
      </For>
      <Show when={swapping()}>
        <Picker
          title="Swap for"
          start={k()?.group}
          close={() => setSwapping(false)}
          choose={(next, file) => {
            setSwapping(false);
            act(() => rig.add({ kind: next.name, file, replace: b().id }));
          }}
        />
      </Show>
    </section>
  );
}

/** The file that a block plays, and the ways to another one. */
function Playing(props: { block: Block; folder: string }) {
  const files = () => library()?.files.filter((f) => f.folder === props.folder) ?? [];
  const file = () => files().find((f) => f.name === props.block.file);
  const step = (by: number) => {
    const all = files();
    const at = all.findIndex((f) => f.name === props.block.file);
    const next = all[at < 0 ? 0 : (at + by + all.length) % all.length];
    if (next) act(() => rig.choose({ id: props.block.id, file: next.name }));
  };
  const what = () => (props.folder === "impulses" ? "impulse response" : "model");
  return (
    <div class="playing">
      <button type="button" class="tone" onClick={() => find(props.block.id, props.folder)}>
        <Picture class="cover" of={file()?.source?.image} icon={props.folder === "impulses" ? "cabinet" : "amp"} />
        <span class="text">
          <b>{props.block.file.replace(/\.(nam|wav)$/i, "") || `Choose a${what()[0] === "i" ? "n" : ""} ${what()}`}</b>
          <small>
            {props.block.file && !file()
              ? "Not on the pedal any more"
              : file()?.source?.creator || "From TONE3000 or the pedal"}
          </small>
        </span>
        <Icon name="next" />
      </button>
      <Show when={files().length > 1}>
        <button type="button" class="tool" aria-label="Previous" onClick={() => step(-1)}>
          ▲
        </button>
        <button type="button" class="tool" aria-label="Next" onClick={() => step(1)}>
          ▼
        </button>
      </Show>
    </div>
  );
}
