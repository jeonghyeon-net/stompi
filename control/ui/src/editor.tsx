import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import { Bar, Choice } from "./controls";
import { Gear, light } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { called, Look } from "./grid";
import { Curve, Faders, Loop, Microphone, Tone } from "./machines";
import { bands, foot, graphicEqualizer, looper, parameters, parametricEqualizer, speakerCabinet } from "./names";
import { type Action, ask, Icon, layer } from "./parts";
import { act, kind, rig } from "./state";
import { chain, type Hold, knock, turn, value } from "./turn";
import "./editor.css";

/** One block, on the whole page: its sound in large controls, and the rest of the chain at the thumb. */
export function Editor(properties: {
  block: Block;
  close: () => void;
  choose: (id: number) => void;
  swap: () => void;
  add: (place: number) => void;
  copy: () => void;
}) {
  layer(() => properties.close());
  const about = () => kind(properties.block.kind);
  const place = () => chain.findIndex((block) => block.id === properties.block.id);
  let page!: HTMLElement;
  let strip!: HTMLDivElement;
  createEffect(
    on(
      () => properties.block.id,
      (_, before) => {
        page.scrollTop = 0;
        const mine = strip.children[place()] as HTMLElement | undefined;
        const left = (mine?.offsetLeft ?? 0) - strip.offsetLeft + ((mine?.offsetWidth ?? 0) - strip.clientWidth) / 2;
        strip.scrollTo({ left, behavior: before ? "smooth" : "instant" });
      },
    ),
  );
  const more = () => {
    const { id } = properties.block;
    const actions: Action[] = [
      { label: "Add before it", icon: "plus", run: () => properties.add(place()) },
      { label: "Add after it", icon: "plus", run: () => properties.add(place() + 1) },
      { label: "Duplicate", icon: "copy", run: properties.copy },
      {
        label: "Back to the first settings",
        icon: "update",
        run: () =>
          about()?.params.forEach(({ defaultValue }, index) => void turn(properties.block, index, defaultValue)),
      },
      {
        label: "Remove",
        icon: "trash",
        danger: true,
        run: () => {
          properties.close();
          act(() => rig.remove({ id }));
        },
      },
    ];
    ask(about()?.title ?? properties.block.kind, actions, about()?.about);
  };
  return (
    <section
      class="page over editor"
      classList={{ off: !properties.block.on }}
      style={{ "--light": light(properties.block.kind) }}
      aria-label={about()?.title}
    >
      <header>
        <button type="button" class="tool" aria-label="Back to the board" onClick={() => properties.close()}>
          <Icon name="back" />
        </button>
        <button type="button" class="kind" onClick={() => properties.swap()}>
          <h1>{about()?.title ?? properties.block.kind}</h1>
          <svg viewBox="0 0 10 14" aria-label="Replace">
            <path d="M2 5l3-3 3 3M2 9l3 3 3-3" />
          </svg>
        </button>
        <button type="button" class="tool" aria-label="More" onClick={more}>
          <Icon name="more" />
        </button>
      </header>
      <main ref={page}>
        <div class="portrait">
          <Gear kind={properties.block.kind} on={properties.block.on} />
        </div>
        <Show when={about()} keyed>
          {(kind) => (
            <Show when={properties.block.id} keyed>
              <Controls block={properties.block} kind={kind} />
            </Show>
          )}
        </Show>
      </main>
      <footer>
        <div class="neighbors" ref={strip}>
          <For each={chain}>
            {(block) => (
              <button
                type="button"
                aria-label={called(block)}
                aria-current={block.id === properties.block.id}
                onClick={() => properties.choose(block.id)}
              >
                <Look block={block} />
              </button>
            )}
          </For>
        </div>
        <button
          type="button"
          class="stomp"
          aria-label="On"
          aria-pressed={properties.block.on}
          onClick={() => {
            knock(12);
            act(() => rig.switch({ id: properties.block.id, on: !properties.block.on }));
          }}
        >
          <Icon name="power" />
          {properties.block.on ? "On" : "Off"}
        </button>
      </footer>
    </section>
  );
}

/** Everything of a block that changes its sound now. What does nothing is not there. */
function Controls(properties: { block: Block; kind: Kind }) {
  const { kind } = properties;
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const has = (...names: string[]) => names.every((name) => index(name) >= 0);
  const hold = (name: string): Hold => ({
    range: kind.params[index(name)],
    value: () => value(properties.block, index(name)),
    set: (to) => turn(properties.block, index(name), to),
  });
  const [band, setBand] = createSignal(1);
  const curve = kind.name === parametricEqualizer && has(...bands.map((band) => band.frequency));
  const faders = kind.name === graphicEqualizer ? kind.params.filter(({ name }) => name.startsWith("band")) : [];
  const loop = kind.name === looper && has(parameters.loop, parameters.speed);
  const microphone =
    kind.name === speakerCabinet &&
    has(parameters.speakers, parameters.microphone, parameters.position, parameters.distance, parameters.angle);
  const apart = [...faders.map(({ name }) => name), ...(loop ? [parameters.loop] : [])];
  const inBand = (name: string) => bands.findIndex((band) => [band.frequency, band.gain, band.width].includes(name));
  const shown = createMemo(
    () =>
      kind.params
        .filter(({ name }, index) => !properties.block.idle.includes(index) && !apart.includes(name))
        .filter(({ name }) => !curve || inBand(name) < 0 || inBand(name) === band())
        .map(({ name }) => name)
        .sort((one, other) => +(other === foot[kind.name]) - +(one === foot[kind.name])),
    [],
    { equals: (before, after) => before.join() === after.join() },
  );
  return (
    <div class="controls">
      <Show when={kind.files}>
        <Tone block={properties.block} folder={kind.files} />
      </Show>
      <Show when={microphone}>
        <Microphone hold={hold} />
      </Show>
      <Show when={loop}>
        <Loop
          hold={hold(parameters.loop)}
          block={properties.block.id}
          slow={value(properties.block, index(parameters.speed)) > 0.5}
        />
      </Show>
      <Show when={faders.length}>
        <Faders holds={faders.map(({ name }) => hold(name))} />
      </Show>
      <Show when={curve}>
        <Curve hold={hold} band={band()} choose={setBand} />
        <div class="bands">
          <For each={bands}>
            {({ frequency }, index) => (
              <button type="button" aria-pressed={band() === index()} onClick={() => setBand(index())}>
                {hold(frequency).range.title}
              </button>
            )}
          </For>
        </div>
      </Show>
      <For each={shown()}>
        {(name) =>
          hold(name).range.choices.length ? (
            <Choice hold={hold(name)} />
          ) : (
            <Bar hold={hold(name)} tall={name === foot[kind.name]} />
          )
        }
      </For>
    </div>
  );
}
