import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Bar, Choice, isRow, Knob } from "./controls";
import { light } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { Icon } from "./icons";
import { farewell, layer } from "./layers";
import { called, Look, plays } from "./look";
import { Curve, Faders, Loop, Microphone, Tone } from "./machines";
import {
  bands,
  foot,
  graphicEqualizer,
  looper,
  orders,
  parameters,
  parametricEqualizer,
  response,
  responseReverb,
  speakerCabinet,
} from "./names";
import { Files } from "./pack";
import { type Action, Away, ask, forget } from "./parts";
import { act, format, kind, rig, rigState } from "./state";
import { remove } from "./store";
import { chain, flip, type Hold, knob, lasting, turn, value } from "./turn";
import "./editor.css";

const sizes = [112, 96, 80, 60]; // of knobs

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
  const [past, setPast] = createSignal(false); // the name
  const [tall, setTall] = createSignal<number>();
  layer(
    () => properties.close(),
    () => whole,
  );
  farewell(() => whole);
  onCleanup(forget); // a question about a block that is gone
  const about = () => kind(properties.block.kind);
  const title = () => (about()?.files && !properties.block.file ? "Choose a tone" : called(properties.block));
  const place = () => chain.findIndex((block) => block.id === properties.block.id);
  let whole!: HTMLElement;
  let page!: HTMLElement;
  let strip!: HTMLDivElement;
  let portrait: HTMLDivElement | undefined;
  /** Knobs as large as there is room for. The gear takes the rest, and keeps it when they get more or fewer. */
  const fit = () => {
    setTall();
    requestAnimationFrame(() => {
      const beside = innerWidth >= 700;
      portrait?.style.removeProperty("min-height");
      for (const size of sizes) {
        page.style.setProperty("--knob", `${size}px`);
        const large = beside || (portrait?.offsetHeight ?? 0) > page.clientHeight * 0.4;
        if (large && page.scrollHeight <= page.clientHeight) break;
      }
      if (beside) return;
      // what scrolls anyway does not have to save room
      if (page.scrollHeight > page.clientHeight) portrait?.style.setProperty("min-height", "32vh");
      setTall(portrait?.offsetHeight);
    });
  };
  onMount(() => {
    const watch = new ResizeObserver(fit);
    watch.observe(page);
    onCleanup(() => watch.disconnect());
  });
  createEffect(
    on(
      () => properties.block.id,
      (_, before) => {
        page.scrollTop = 0;
        fit();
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
        icon: "undo",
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
      role="dialog"
      aria-label={called(properties.block)}
      tabindex="-1"
    >
      <header classList={{ past: past() }}>
        <button type="button" class="tool" aria-label="Back to the board" onClick={() => properties.close()}>
          <Icon name="back" />
        </button>
        <span class="title short">{title()}</span>
        <button type="button" class="tool" aria-label="More" onClick={more}>
          <Icon name="more" />
        </button>
      </header>
      <main ref={page} onScroll={() => setPast(page.scrollTop > (portrait?.offsetHeight ?? 0) - 108)}>
        <Show when={rigState()} fallback={<Away />}>
          <div
            ref={portrait}
            class="portrait"
            classList={{ low: properties.block.kind === speakerCabinet }}
            style={tall() ? { flex: "none", height: `${tall()}px` } : {}}
          >
            <button type="button" class="swap" tabindex="-1" aria-hidden="true" onClick={() => properties.swap()}>
              <Look block={properties.block} />
            </button>
            <div class="named">
              <button
                type="button"
                class="stomp"
                aria-label="On"
                aria-pressed={properties.block.on}
                onClick={() => flip(properties.block)}
              >
                <i class="lamp" classList={{ out: !properties.block.on }} />
                {properties.block.on ? "On" : "Off"}
              </button>
              <button
                type="button"
                class="name"
                aria-label={`Replace ${called(properties.block)}`}
                onClick={() => properties.swap()}
              >
                <b class="short">{title()}</b>
                <Icon name="swap" />
              </button>
              <button
                type="button"
                class="tool"
                aria-label="Remove"
                onClick={() => {
                  properties.close();
                  remove(properties.block);
                }}
              >
                <Icon name="trash" />
              </button>
            </div>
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
                class="outlined"
                aria-label={called(block)}
                aria-current={block.id === properties.block.id}
                onClick={() => properties.choose(block.id)}
              >
                <Look block={block} />
              </button>
            )}
          </For>
        </div>
      </footer>
      <Show when={listing() && plays(properties.block)?.pack} keyed>
        {(pack) => (
          <Files
            pack={pack}
            playing={properties.block.file}
            close={() => setListing(false)}
            choose={(file) => {
              setListing(false);
              act(() => rig.choose({ id: properties.block.id, file: file.name }));
            }}
          />
        )}
      </Show>
    </section>
  );
}

const domed = [4, 5, 14, 15, 16, 17]; // the cabinets whose speakers have a dome: those for a bass

/** Everything of a block that changes its sound now. */
function Controls(properties: { block: Block; kind: Kind; list: () => void }) {
  const { kind } = properties;
  const { id } = properties.block;
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const has = (...names: string[]) => names.every((name) => index(name) >= 0);
  const [band, setBand] = createSignal(1);
  let last = ""; // what was turned
  const hold = (name: string): Hold => {
    const all = knob(id, index(name), kind.params[index(name)]);
    const set = (to: number) => {
      last = name;
      all.set(to);
    };
    return { ...all, set };
  };
  const curve = kind.name === parametricEqualizer && has(...bands.map((band) => band.frequency));
  const faders = kind.name === graphicEqualizer ? kind.params.filter(({ name }) => name.startsWith("band")) : [];
  const loop = kind.name === looper && has(parameters.loop, parameters.speed);
  const placed = [parameters.speakers, parameters.microphone, parameters.position, parameters.distance];
  const microphone = kind.name === speakerCabinet && has(...placed);
  const apart = [
    ...faders.map(({ name }) => name),
    ...(loop ? [parameters.loop] : []),
    ...(microphone ? placed : []),
    ...(curve ? bands.flatMap((band) => [band.frequency, band.gain, band.width]) : []),
  ];
  // what chooses the others comes before them
  const first = isRow(kind.params[0]) ? [kind.params[0].name] : [];
  const order = [...first, foot[kind.name], ...(orders[kind.name] ?? [])];
  const rank = (name: string) => (order.includes(name) ? order.indexOf(name) : order.length);

  /** The control that sets this one by the tempo, right after it in the pedal. */
  const partner = (name: string) => {
    const next = kind.params[index(name) + 1]?.name ?? "";
    return next.startsWith("sync") ? next : undefined;
  };
  const idle = (name: string) => properties.block.idle.includes(index(name));
  const synced = (name: string) => {
    const by = partner(name);
    return by && idle(name) && !idle(by) ? hold(by) : undefined;
  };
  const works = createMemo(
    () =>
      kind.params
        .map(({ name }) => name)
        .filter((name) => !apart.includes(name) && (!idle(name) || synced(name)))
        .sort((one, other) => rank(one) - rank(other)),
    [],
    { equals: (before, after) => before.join() === after.join() },
  );
  const wide = (name: string) => name === foot[kind.name] || isRow(kind.params[index(name)]);
  /**
   * The controls, in groups. A row on top may change everything below it. When another control does, nothing moves
   * under the finger: what stops to work leaves its place to what begins to, and the rest of that comes after.
   */
  const groups = createMemo<string[][]>((before) => {
    const here = before.flat();
    if (!last || wide(last)) return [works()];
    const fresh = works().filter((name) => !here.includes(name));
    const filled = before.map((group) =>
      group.map((name) => (works().includes(name) || wide(name) ? name : (fresh.shift() ?? name))),
    );
    return fresh.length ? [...filled, fresh] : filled;
  }, []);

  const Control = ({ name, alone }: { name: string; alone?: boolean }) => {
    const mine = hold(name);
    if (mine.range.choices.length) return <Choice hold={mine} />;
    if (alone || wide(name)) return <Bar hold={mine} tall={wide(name)} />;
    return (
      <Show when={synced(name)} keyed fallback={<Knob hold={mine} />}>
        {(sync) => {
          const time = () => lasting(format(sync.range, sync.value()), rigState()?.tempo || 120);
          const value = () => (mine.range.unit === "ms" ? 1000 * time() : 1 / time());
          return (
            <div class="synced" inert>
              <Knob hold={{ ...mine, value }} />
            </div>
          );
        }}
      </Show>
    );
  };
  const Group = ({ names }: { names: string[] }) => {
    const first = names.findIndex((name) => !wide(name));
    const cells = names.filter((name) => !wide(name));
    const rows = names.filter(wide);
    const top = rows.filter((name) => names.indexOf(name) < first);
    // four stand two by two, so that no place is empty
    const across = (place: number) => {
      const rest = cells.length % 3;
      if (cells.length === 1) return 6;
      return (rest === 1 && place >= cells.length - 4) || (rest === 2 && place >= cells.length - 2) ? 3 : 2;
    };
    return (
      <For each={[...top, ...cells, ...rows.filter((name) => !top.includes(name))]}>
        {(name) => (
          <div
            class="slot"
            classList={{ idle: !works().includes(name) }}
            style={{ "grid-column": `span ${wide(name) ? 6 : across(cells.indexOf(name))}` }}
          >
            <Control name={name} alone={cells.length === 1} />
          </div>
        )}
      </For>
    );
  };
  return (
    <div class="controls">
      <Show when={kind.files}>
        <Tone block={properties.block} list={() => properties.list()} />
      </Show>
      <Show when={microphone}>
        <Microphone
          hold={hold}
          dome={domed.includes(Math.round(value(properties.block, index(parameters.speakers))))}
        />
      </Show>
      <Show when={loop}>
        <Loop hold={hold(parameters.loop)} block={id} slow={value(properties.block, index(parameters.speed)) > 0.5} />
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
        {/* Always in the same three places */}
        <For each={["Frequency", "Gain", "Width"] as const}>
          {(title) => (
            <div class="slot third">
              <Show when={bands[band()][title.toLowerCase() as "frequency"]} keyed>
                {(name) => <Knob hold={hold(name)} title={title} />}
              </Show>
            </div>
          )}
        </For>
      </Show>
      <For each={groups()}>{(names) => <Group names={names} />}</For>
    </div>
  );
}
