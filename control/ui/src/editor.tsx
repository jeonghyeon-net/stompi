import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Dynamic } from "solid-js/web";
import { Scene, Shelf, second } from "./cabinet";
import { Bar, Choice, isRow, Knob } from "./controls";
import { light } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, PageOver } from "./layers";
import { called, Look, plays } from "./look";
import { Curve, Faders, Loop, Tone } from "./machines";
import {
  bands,
  foot,
  graphicEqualizer,
  looper,
  ofSecond,
  orders,
  parameters,
  parametricEqualizer,
  response,
  responseReverb,
  speakerCabinet,
  titles,
} from "./names";
import { Files } from "./pack";
import { bare } from "./packs";
import { type Action, Away, ask, forget } from "./parts";
import { Bypassed } from "./pedal";
import { act, kind, library, rig, rigState, say, soundState } from "./state";
import { coming, kept, remove } from "./store";
import { chain, flip, type Hold, knob, stepping, syncing, turn, value } from "./turn";
import "./editor.css";

/** The sizes of knobs: the largest that fit are taken. A page that scrolls anyway does not have to save room. */
const sizes = {
  usual: { fitting: [96, 80, 72, 60, 56, 52], scrolling: 72 },
  wide: { fitting: [156, 140, 126, 112], scrolling: 112 },
};
/** The scene of a cabinet gives way to what sets it: how high it is, for each size of the knobs. */
const scenes = {
  usual: { most: 400, least: 190, knobs: [56, 48], scrolling: "clamp(196px, 38vh, 260px)" },
  wide: { most: 560, least: 400, knobs: [120, 80], scrolling: "44vh" },
};
/** On its side a page has the scene beside its controls, as high as itself. */
const beside = matchMedia("(width >= 700px) and (orientation: landscape)");
const upright = matchMedia("(width >= 700px) and (orientation: portrait)");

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
  onCleanup(forget); // a question about a block that is gone
  const about = () => kind(properties.block.kind);
  const silent = () => !!about()?.files && !!library() && !plays(properties.block);
  /** Its name replaces nothing: an empty one has a larger button below, and a cabinet all the others. */
  const fixed = () => silent() || cabinet();
  const place = () => chain.findIndex((block) => block.id === properties.block.id);
  let page!: HTMLElement;
  let strip!: HTMLDivElement;
  const cabinet = () => properties.block.kind === speakerCabinet;
  /** Knobs as large as there is room for. */
  const fit = () =>
    requestAnimationFrame(() => {
      const fits = (size: number, scene = "") => {
        page.style.setProperty("--knob", `${size}px`);
        page.style.setProperty("--scene", scene);
        return page.scrollHeight <= page.clientHeight;
      };
      const wide = innerWidth >= 700 ? "wide" : "usual";
      const { fitting, scrolling } = sizes[wide];
      if (!cabinet()) return void (fitting.some((size) => fits(size)) || fits(scrolling));
      const { most, least, knobs, scrolling: high } = scenes[wide];
      page.style.setProperty("--page", `${page.clientHeight}px`);
      const whole = knobs.some((size) => {
        // what is missing at the most is what the scene gives away
        if (fits(size, `${most}px`)) return true;
        if (beside.matches) return false;
        const left = most - (page.scrollHeight - page.clientHeight);
        return left >= least && fits(size, `${left}px`);
      });
      if (!whole) fits(beside.matches ? sizes.usual.scrolling : knobs[0], high);
      page.classList.toggle("whole", whole);
    });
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
  const reset = () => {
    const { block } = properties;
    const { values } = kept(block);
    about()?.params.forEach(({ defaultValue }, index) => void turn(block, index, defaultValue));
    say(`${called(block)} is back to its first settings.`, () =>
      values.forEach((value, index) => void turn(block, index, value)),
    );
  };
  const more = () => {
    const other = { [response]: responseReverb, [responseReverb]: response }[properties.block.kind];
    const actions: Action[] = [
      // the cabinets themselves are on the page
      ...(cabinet() ? [{ label: "Replace with other gear", icon: "swap", run: properties.swap }] : []),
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
      { label: "Back to the first settings", icon: "undo", run: reset },
    ];
    ask(called(properties.block), actions, about()?.about);
  };
  return (
    <>
      <PageOver
        class={`editor ${properties.block.on ? "" : "off"} ${cabinet() ? "stand" : ""}`}
        style={{ "--light": light(properties.block.kind) }}
        title={called(properties.block)}
        back={() => properties.close()}
        to="the board"
        end={
          <button type="button" class="tool" aria-label="More" onClick={more}>
            <Icon name="more" />
          </button>
        }
        page={(main) => {
          page = main;
        }}
        foot={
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
        }
      >
        <Show when={rigState()} fallback={<Away />}>
          <div class="portrait" classList={{ coming: coming()?.replace === properties.block.id }}>
            <Show when={cabinet() && about()} fallback={<Look block={properties.block} />} keyed>
              {(kind) => (
                <Show when={properties.block.id} keyed>
                  <Scene block={properties.block} kind={kind} />
                </Show>
              )}
            </Show>
            <div class="named">
              <button
                type="button"
                class="pill stomp"
                aria-label="On"
                aria-pressed={properties.block.on}
                onClick={() => flip(properties.block)}
              >
                <i class="lamp" classList={{ out: !properties.block.on }} />
                {properties.block.on ? "On" : "Off"}
              </button>
              <Dynamic
                component={fixed() ? "div" : "button"}
                type={fixed() ? undefined : "button"}
                class="name"
                aria-label={fixed() ? undefined : `Replace ${called(properties.block)}`}
                onClick={() => fixed() || properties.swap()}
              >
                <Title text={called(properties.block)} />
                <Show when={!fixed()}>
                  <Icon name="swap" />
                </Show>
              </Dynamic>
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
            <Show when={soundState()?.bypass}>
              <Bypassed />
            </Show>
          </div>
          <Show when={silent()}>
            <div class="toneless">
              <p>
                {properties.block.file && `“${bare(properties.block.file)}” is not on the pedal any more. `}
                Without a tone it changes nothing.
              </p>
              <button type="button" class="wide strong" onClick={() => properties.swap()}>
                Choose a tone
              </button>
            </div>
          </Show>
          <Show when={!silent() && about()} keyed>
            {(kind) => (
              <Show when={properties.block.id} keyed>
                <Controls block={properties.block} kind={kind} list={() => setListing(true)} />
              </Show>
            )}
          </Show>
        </Show>
      </PageOver>
      <Show when={listing() && plays(properties.block)?.pack}>
        {(pack) => (
          <Files
            pack={pack()}
            playing={properties.block.file}
            close={() => setListing(false)}
            choose={(file) => {
              setListing(false);
              act(() => rig.choose({ id: properties.block.id, file: file.name }));
            }}
          />
        )}
      </Show>
    </>
  );
}

/** A name on as many lines as it needs, and smaller where its longest word has no room. */
function Title(properties: { text: string }) {
  const [fit, setFit] = createSignal(1);
  let name!: HTMLElement;
  const pen = document.createElement("canvas").getContext("2d");
  const measure = () => {
    if (!pen) return;
    pen.font = getComputedStyle(name).font;
    const longest = Math.max(...properties.text.split(" ").map((word) => pen.measureText(word).width));
    setFit(Math.min(1, name.getBoundingClientRect().width / (longest + 2)));
  };
  onMount(() => {
    const watch = new ResizeObserver(() => requestAnimationFrame(measure));
    watch.observe(name);
    onCleanup(() => watch.disconnect());
    createEffect(on(() => properties.text, measure));
  });
  return (
    <b class="short headline" ref={name} style={{ zoom: fit() }}>
      {bound(properties.text)}
    </b>
  );
}

/** Everything of a block that changes its sound now. */
function Controls(properties: { block: Block; kind: Kind; list: () => void }) {
  const { kind } = properties;
  const { id } = properties.block;
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const has = (...names: string[]) => names.every((name) => index(name) >= 0);
  const [band, setBand] = createSignal(1);
  let last = ""; // what was turned
  const hold = (name: string): Hold => {
    const range = kind.params[index(name)];
    const all = knob(id, index(name), { ...range, title: titles[name] ?? range.title });
    const set = (to: number) => {
      last = name;
      all.set(to);
    };
    return { ...all, set };
  };
  const curve = kind.name === parametricEqualizer && has(...bands.map((band) => band.frequency));
  const faders = kind.params.filter(({ name }) => /^band\d$/.test(name));
  const Sliders = () => <Faders holds={faders.map(({ name }) => hold(name))} />;
  const loop = kind.name === looper && has(parameters.loop, parameters.speed);
  const cabinet = kind.name === speakerCabinet;
  const { speakers, microphone, position, distance } = parameters;
  const placed = [speakers, microphone, position, distance, parameters.second, ofSecond(position), ofSecond(distance)];
  const other = () =>
    cabinet && second() && has(parameters.second) && value(properties.block, index(parameters.second)) > 0.5;
  const apart = [
    ...faders.map(({ name }) => name),
    ...(loop ? [parameters.loop] : []),
    ...(cabinet ? placed : []),
    ...(curve ? bands.flatMap((band) => [band.frequency, band.gain, band.width]) : []),
  ];
  // what chooses the others comes before them
  const first = isRow(kind.params[0]) ? [kind.params[0].name] : [];
  const order = [...first, ...(orders[kind.name] ?? []), foot[kind.name]];
  const rank = (name: string) => (order.includes(name) ? order.indexOf(name) : order.length);

  const idle = (name: string) => properties.block.idle.includes(index(name));
  const synced = (name: string) => syncing(properties.block, kind.params, index(name));
  const works = createMemo(
    () =>
      kind.params
        .map(({ name }) => name)
        .filter((name) => !apart.includes(name) && (!idle(name) || synced(name)))
        .filter((name) => name !== (other() ? parameters.angle : ofSecond(parameters.angle)))
        .sort((one, other) => rank(one) - rank(other)),
    [],
    { equals: (before, after) => before.join() === after.join() },
  );
  const wide = (name: string) => name === foot[kind.name] || isRow(kind.params[index(name)]);
  let all!: HTMLDivElement;
  /**
   * The controls, in groups. A row may change everything below it when only rows that stay are above it. When another
   * control does, nothing moves under the finger: what stops to work leaves its place to what begins to, and the rest
   * of that comes after.
   */
  const groups = createMemo<string[][]>((before) => {
    const [here, next] = [before.flat(), works()];
    // a page that is scrolled does not jump
    if (all?.closest("main")?.scrollTop) all.style.minHeight = `${all.offsetHeight}px`;
    const above = here.slice(0, here.indexOf(last) + 1);
    if (!last || cabinet || (above.length && above.every((name, place) => wide(name) && next[place] === name)))
      return [next];
    const fresh = next.filter((name) => !here.includes(name));
    const knobs = fresh.filter((name) => !wide(name));
    const filled = before.map((group) =>
      group.map((name) => (next.includes(name) || wide(name) ? name : (knobs.shift() ?? name))),
    );
    const rest = fresh.filter((name) => wide(name) || knobs.includes(name));
    return rest.length ? [...filled, rest] : filled;
  }, []);

  const [broad, setBroad] = createSignal(upright.matches);
  const measure = () => setBroad(upright.matches);
  upright.addEventListener("change", measure);
  onCleanup(() => upright.removeEventListener("change", measure));
  /** Where each stands: how much of a row it takes, in twelfths, and whether it has no other beside it. */
  const spots = createMemo(
    () =>
      new Map(
        groups().flatMap((names) => {
          const first = names.findIndex((name) => !wide(name));
          const cells = names.filter((name) => !wide(name));
          const rows = names.filter(wide);
          const top = rows.filter((name) => names.indexOf(name) < first);
          // the lines are as full as each other, so that no place is empty
          const lines = Math.ceil(cells.length / (broad() || (cabinet && innerWidth >= 360) ? 4 : 3));
          const [least, more] = [Math.floor(cells.length / lines), cells.length % lines];
          const across = (place: number) => 12 / (place < more * (least + 1) ? least + 1 : least);
          const alone = cells.length === 1;
          const row = (name: string) => [name, { span: 12, alone: true }] as const;
          return [
            ...top.map(row),
            ...cells.map((name, place) => [name, { span: across(place), alone }] as const),
            ...rows.filter((name) => !top.includes(name)).map(row),
          ];
        }),
      ),
  );
  /** What a band of the parametric equalizer has. */
  const ofBand = createMemo(() => {
    const { frequency, gain, width } = bands[band()];
    return Object.entries({ Frequency: frequency, Gain: gain, Width: width }).flatMap(([title, name]) =>
      name ? [{ title, name }] : [],
    );
  });
  const Control = ({ name }: { name: string }) => {
    const mine = hold(name);
    if (mine.range.choices.length) return <Choice hold={mine} />;
    const by = createMemo(() => synced(name));
    return (
      <Show when={!spots().get(name)?.alone} fallback={<Bar hold={mine} tall={name === foot[kind.name]} />}>
        <Show when={by()} keyed fallback={<Knob hold={mine} />}>
          {(sync) => <Knob hold={stepping(mine, hold(kind.params[sync].name))} />}
        </Show>
      </Show>
    );
  };
  return (
    <div class="controls" ref={all}>
      <Show when={kind.files}>
        <Tone block={properties.block} list={() => properties.list()} />
      </Show>
      <Show when={cabinet}>
        <Shelf block={properties.block} kind={kind} />
      </Show>
      <Show when={loop}>
        <Loop hold={hold(parameters.loop)} block={id} slow={value(properties.block, index(parameters.speed)) > 0.5} />
      </Show>
      <Show when={kind.name === graphicEqualizer}>
        <Sliders />
      </Show>
      <Show when={curve}>
        <Curve hold={hold} band={band()} choose={setBand} />
        <div class="bands">
          <For each={bands}>
            {({ frequency }, index) => (
              <button type="button" class="option" aria-pressed={band() === index()} onClick={() => setBand(index())}>
                {hold(frequency).range.title}
              </button>
            )}
          </For>
        </div>
        <For each={ofBand()}>
          {({ title, name }) => (
            <div class="slot" style={{ "grid-column": `span ${12 / ofBand().length}` }}>
              <Knob hold={hold(name)} title={title} />
            </div>
          )}
        </For>
      </Show>
      <For each={[...spots().keys()]}>
        {(name) => (
          <div
            class="slot"
            classList={{ idle: !works().includes(name) }}
            style={{ "grid-column": `span ${spots().get(name)?.span}` }}
          >
            <Control name={name} />
          </div>
        )}
      </For>
      <Show when={faders.length && kind.name !== graphicEqualizer}>
        <Sliders />
      </Show>
    </div>
  );
}
