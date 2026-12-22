import { createEffect, createMemo, createSignal, For, on, Show } from "solid-js";
import { Bar, Choice, Knob } from "./controls";
import { light } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { called, Look, plays, remove } from "./grid";
import { Curve, Faders, Loop, Microphone, Tone } from "./machines";
import {
  bands,
  foot,
  graphicEqualizer,
  looper,
  parameters,
  parametricEqualizer,
  response,
  responseReverb,
  speakerCabinet,
} from "./names";
import { Files } from "./pack";
import { type Action, Away, ask, farewell, Icon, layer } from "./parts";
import { act, kind, rig, rigState } from "./state";
import { chain, flip, type Hold, turn, value } from "./turn";
import "./editor.css";

/** One block, on the whole page: its sound in large controls, and the rest of the chain at the thumb. */
export function Editor(properties: {
  block: Block;
  close: () => void;
  choose: (id: number) => void;
  swap: () => void;
  copy: () => void;
  become: (kind: string) => void;
}) {
  const [listing, setListing] = createSignal(false);
  layer(() => properties.close());
  farewell(() => whole);
  const about = () => kind(properties.block.kind);
  const place = () => chain.findIndex((block) => block.id === properties.block.id);
  let whole!: HTMLElement;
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
    const other = { [response]: responseReverb, [responseReverb]: response }[properties.block.kind];
    const actions: Action[] = [
      ...(other && properties.block.file
        ? [
            {
              label: other === response ? "Play it as a cabinet" : "Play it as a reverb",
              icon: "swap",
              run: () => properties.become(other),
            },
          ]
        : []),
      { label: "Duplicate", icon: "copy", run: properties.copy },
      {
        label: "Back to the first settings",
        icon: "update",
        run: () =>
          about()?.params.forEach(({ defaultValue }, index) => void turn(properties.block, index, defaultValue)),
      },
    ];
    ask(called(properties.block), actions, about()?.about);
  };
  return (
    <section
      class="page over editor"
      ref={whole}
      classList={{ off: !properties.block.on }}
      style={{ "--light": light(properties.block.kind) }}
      aria-label={called(properties.block)}
    >
      <header>
        <button type="button" class="tool" aria-label="Back to the board" onClick={() => properties.close()}>
          <Icon name="back" />
        </button>
        <h1>{called(properties.block)}</h1>
        <button type="button" class="tool" aria-label="Replace" onClick={() => properties.swap()}>
          <Icon name="swap" />
        </button>
        <button
          type="button"
          class="tool"
          aria-label="Remove"
          onClick={() => {
            const { id } = properties.block;
            properties.close();
            remove(id);
          }}
        >
          <Icon name="trash" />
        </button>
        <button type="button" class="tool" aria-label="More" onClick={more}>
          <Icon name="more" />
        </button>
      </header>
      <main ref={page}>
        <Show when={rigState()} fallback={<Away />}>
          <div class="portrait" classList={{ low: properties.block.kind === speakerCabinet }}>
            <Look block={properties.block} />
          </div>
          <Show when={about()} keyed>
            {(kind) => (
              <Show when={properties.block.id} keyed>
                <Controls block={properties.block} kind={kind} list={() => setListing(true)} />
              </Show>
            )}
          </Show>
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
          disabled={!rigState()}
          onClick={() => flip(properties.block)}
        >
          <Icon name="power" />
          {properties.block.on ? "On" : "Off"}
        </button>
      </footer>
      <Show when={listing() && plays(properties.block)?.pack}>
        {(pack) => (
          <Files
            pack={pack()}
            playing={properties.block.file}
            close={() => setListing(false)}
            choose={(file) => act(() => rig.choose({ id: properties.block.id, file: file.name }))}
          />
        )}
      </Show>
    </section>
  );
}

const bass = /15|8x10|bass|tweeter/i; // cabinets whose speakers have a dome
const placed = [parameters.speakers, parameters.microphone, parameters.position, parameters.distance];

/** Everything of a block that changes its sound now. What does nothing is not there. */
function Controls(properties: { block: Block; kind: Kind; list: () => void }) {
  const { kind } = properties;
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const has = (...names: string[]) => names.every((name) => index(name) >= 0);
  let last = ""; // what was turned
  const hold = (name: string): Hold => ({
    range: kind.params[index(name)],
    value: () => value(properties.block, index(name)),
    set: (to) => {
      last = name;
      turn(properties.block, index(name), to);
    },
  });
  const [band, setBand] = createSignal(1);
  const choose = (band: number) => {
    last = "";
    setBand(band);
  };
  const curve = kind.name === parametricEqualizer && has(...bands.map((band) => band.frequency));
  const faders = kind.name === graphicEqualizer ? kind.params.filter(({ name }) => name.startsWith("band")) : [];
  const loop = kind.name === looper && has(parameters.loop, parameters.speed);
  const microphone =
    kind.name === speakerCabinet &&
    has(parameters.speakers, parameters.microphone, parameters.position, parameters.distance);
  const apart = [...faders.map(({ name }) => name), ...(loop ? [parameters.loop] : []), ...(microphone ? placed : [])];
  const inBand = (name: string) => bands.findIndex((band) => [band.frequency, band.gain, band.width].includes(name));
  const works = createMemo(
    () =>
      kind.params
        .filter(({ name }, index) => !properties.block.idle.includes(index) && !apart.includes(name))
        .filter(({ name }) => !curve || inBand(name) < 0 || inBand(name) === band())
        .map(({ name }) => name)
        .sort((one, other) => +(other === foot[kind.name]) - +(one === foot[kind.name])),
    [],
    { equals: (before, after) => before.join() === after.join() },
  );
  // Nothing moves under the finger: what stops to work leaves its place empty, and what begins to comes after what
  // was turned.
  const shown = createMemo<string[]>((before) => {
    const here = before.filter((name) => !curve || inBand(name) < 0 || inBand(name) === band());
    const fresh = works().filter((name) => !here.includes(name));
    const at = here.indexOf(last) + 1;
    if (!at) return fresh.length ? works() : here;
    return [...here.slice(0, at), ...fresh, ...here.slice(at)];
  }, []);
  const Control = ({ name }: { name: string }) => {
    if (hold(name).range.choices.length) return <Choice hold={hold(name)} />;
    return name === foot[kind.name] ? <Bar hold={hold(name)} tall /> : <Knob hold={hold(name)} />;
  };
  return (
    <div class="controls">
      <Show when={kind.files}>
        <Tone block={properties.block} list={() => properties.list()} />
      </Show>
      <Show when={microphone}>
        <Microphone hold={hold} dome={bass.test(called(properties.block))} />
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
        <Curve hold={hold} band={band()} choose={choose} />
        <div class="bands">
          <For each={bands}>
            {({ frequency }, index) => (
              <button type="button" aria-pressed={band() === index()} onClick={() => choose(index())}>
                {hold(frequency).range.title}
              </button>
            )}
          </For>
        </div>
      </Show>
      <For each={shown()}>
        {(name) => (
          <div class="slot" classList={{ idle: !works().includes(name) }}>
            <Control name={name} />
          </div>
        )}
      </For>
    </div>
  );
}
