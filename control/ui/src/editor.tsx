import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Dynamic } from "solid-js/web";
import { Scene, Shelf, second } from "./cabinet";
import { Bar, Choice, isRow, Knob } from "./controls";
import { afoot, type Slot, severalScenes, slotName, treadle } from "./feet";
import { gears } from "./filters";
import { fitting, light } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, PageOver, wide as roomy, sideways } from "./layers";
import { called, face, Look, plays, silent } from "./look";
import { Curve, Faders, Loop, Tone } from "./machines";
import { blockMenu, moreMenu } from "./menu";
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
  speakerCabinet,
  titles,
} from "./names";
import { Files } from "./pack";
import { bare } from "./packs";
import { Away, ask, forget, Undo } from "./parts";
import { Bypassed } from "./pedal";
import { Scenes } from "./scenes";
import { Second } from "./second";
import { holding } from "./sorting";
import { kind, rigState, soundState } from "./state";
import { choose, coming, duplicate, going, remove, setPicking } from "./store";
import { chain, flip, type Hold, knob, stepping, syncing, value } from "./turn";
import "./editor.css";

/** The sizes of knobs: the largest that fit are taken. A page that scrolls anyway does not have to save room. */
const sizes = {
  page: { fitting: [96, 80, 72, 60, 56, 52], scrolling: 72 },
  panel: { fitting: [240, 220, 200, 184, 168, 154, 140, 126, 112, 98, 84, 76, 68, 60, 52, 44, 40], scrolling: 52 },
};
/** On a phone the scene of a cabinet gives way to what sets it: how high it is, for each size of the knobs. */
const scenes = { most: 400, least: 190, knobs: [56, 48], scrolling: "clamp(196px, 38vh, 260px)" };
const housed = (block: Block) => block.kind === speakerCabinet;

const about = (block: Block) => kind(block.kind);
/** What a block is, or the tone that it plays. */
const told = (block: Block) => {
  const source = plays(block)?.pack.source;
  return source ? `${gears[source.gear] ?? "Tone"} by ${source.creator}` : about(block)?.about;
};

/** Makes the knobs as large as there is room for, and then the ground of each. */
function fit(page: HTMLElement) {
  const all = page.querySelector<HTMLElement>(".controls");
  const { paddingTop, paddingBottom } = getComputedStyle(page);
  const free = page.clientHeight - Number.parseFloat(paddingTop) - Number.parseFloat(paddingBottom);
  const fits = (name: string) => (size: number) => {
    page.style.setProperty(name, `${size}px`);
    return page.scrollHeight <= page.clientHeight && !(roomy() && all && all.scrollHeight > free + 1);
  };
  if (page.closest(".stand")) return fitScene(page);
  const { fitting, scrolling } = sizes[roomy() ? "panel" : "page"];
  page.style.removeProperty("--pad");
  const fitted = () => fitting.some(fits("--knob"));
  /** Grounds that are a little lower */
  const low = () => {
    page.style.setProperty("--pad", "5px");
    return fitted();
  };
  if (!fitted() && !(roomy() && low())) {
    page.style.removeProperty("--pad");
    fits("--knob")(scrolling);
  }
  // no higher than wide, so that it stays right under its value
  const widths = [...page.querySelectorAll(".knob > svg")].map((knob) => knob.clientWidth || Number.POSITIVE_INFINITY);
  const knob = Number.parseFloat(page.style.getPropertyValue("--knob"));
  page.style.setProperty("--knob", `${Math.min(knob, ...widths)}px`);
  // the scene of a cabinet takes what is left, and not the grounds
  const grounds = page.querySelector(".housed") ? [10] : [44, 36, 28, 22, 16, 10];
  if (roomy() && page.style.getPropertyValue("--pad") !== "5px") grounds.some(fits("--pad"));
  const [scene, beside] = [".split > .machine > .scene", ".housed.split > .knobs"].map((part) =>
    page.querySelector<HTMLElement>(part),
  );
  if (all && roomy() && !all.matches(".split, .filled")) reach(page, free - all.offsetHeight);
  else if (scene && beside) reach(page, scene.offsetHeight - beside.offsetHeight);
  hint(page);
}
/** What is left below the last knobs goes to the grounds of all, so that they end where the panel does. */
function reach(page: HTMLElement, left: number) {
  const cells = [...page.querySelectorAll(".cell")];
  const lines = new Set(cells.map((cell) => Math.round(cell.getBoundingClientRect().top))).size;
  if (left < 1 || !lines) return;
  page.style.setProperty("--pad", `${Number.parseFloat(getComputedStyle(cells[0]).paddingTop) + left / lines / 2}px`);
}
function fitScene(page: HTMLElement) {
  const { most, least, knobs, scrolling } = scenes;
  const fits = (size: number, scene: string) => {
    page.style.setProperty("--knob", `${size}px`);
    page.style.setProperty("--scene", scene);
    return page.scrollHeight <= page.clientHeight;
  };
  const whole = knobs.some((size) => {
    // what is missing at the most is what the scene gives away
    if (fits(size, `${most}px`)) return true;
    const left = most - (page.scrollHeight - page.clientHeight);
    return left >= least && fits(size, `${left}px`);
  });
  if (!whole) fits(knobs[0], scrolling);
  page.classList.toggle("whole", whole);
}
const widest = 1560; // points of the controls
/** Shows whether there is more below. */
const hint = (page: HTMLElement) =>
  void page.classList.toggle("more", page.scrollHeight - page.clientHeight - page.scrollTop > 4);

/** How many each line has, when none has more than there is room for: all are about as full as each other. */
function lines(count: number, most: number) {
  const all = Math.ceil(count / Math.max(1, most));
  return Array.from({ length: all }, (_, line) => Math.floor(count / all) + +(line < count % all));
}

/** The name of a block, and what can be done with it. Where there is room, words say what the signs mean. */
function Named(properties: { block: Block; removed?: () => void }) {
  const quiet = () => silent(properties.block);
  const more = () => ask(called(properties.block), moreMenu(properties.block), told(properties.block));
  const Do = (properties: { icon: string; title: string; run: () => void }) => (
    <button
      type="button"
      class={roomy() ? "pill" : "tool"}
      aria-label={roomy() ? undefined : properties.title}
      onClick={() => properties.run()}
    >
      <Icon name={properties.icon} />
      <Show when={roomy()}>
        <span>{properties.title}</span>
      </Show>
    </button>
  );
  return (
    <div class="named">
      <Show
        when={!quiet()}
        fallback={
          <span class="pill stomp">
            <i class="lamp out" />
            No tone
          </span>
        }
      >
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
      </Show>
      <Dynamic
        component={roomy() ? "div" : "button"}
        type={roomy() ? undefined : "button"}
        class="name"
        classList={{ silent: quiet() }}
        aria-label={roomy() ? undefined : `Replace ${called(properties.block)}`}
        onClick={() => roomy() || setPicking({ replace: properties.block })}
      >
        <Title text={called(properties.block)} />
        <Show when={!roomy()}>
          <Icon name="swap" />
        </Show>
      </Dynamic>
      <Show when={roomy()}>
        <Do icon="swap" title="Replace" run={() => setPicking({ replace: properties.block })} />
        <Do icon="copy" title="Duplicate" run={() => duplicate(properties.block)} />
      </Show>
      <Do
        icon="trash"
        title="Remove"
        run={() => {
          properties.removed?.();
          remove(properties.block);
        }}
      />
      <Show when={roomy()}>
        <button type="button" class="tool" aria-label="More" onClick={more}>
          <Icon name="more" />
        </button>
      </Show>
    </div>
  );
}

/** What sets the sound of a block, or gives it one. */
function Sound(properties: { block: Block }) {
  const [listing, setListing] = createSignal(false);
  onCleanup(forget); // a question about a block that is gone
  return (
    <>
      <Show when={silent(properties.block)}>
        <div class="toneless">
          <p>
            {properties.block.file && `“${bare(properties.block.file)}” is not on the pedal any more. `}
            Without a tone it changes nothing.
          </p>
          <button type="button" class="wide strong" onClick={() => setPicking({ replace: properties.block })}>
            Choose a tone
          </button>
        </div>
      </Show>
      <Show when={!silent(properties.block) && about(properties.block)} keyed>
        {(kind) => (
          <Show when={properties.block.id} keyed>
            <Controls block={properties.block} kind={kind} list={() => setListing(true)} />
          </Show>
        )}
      </Show>
      <Show when={listing() && plays(properties.block)?.pack}>
        {(pack) => (
          <Files
            pack={pack()}
            playing={properties.block.file}
            close={() => setListing(false)}
            clear=".tile[aria-current=true]"
            choose={(file) => {
              if (!roomy()) setListing(false); // where it lies beside the board it stays, to try one after the other
              choose(properties.block, file.name);
            }}
          />
        )}
      </Show>
    </>
  );
}

/** Whether it is about to go, or something else to come in its place. */
const leaving = ({ id }: Block) => coming()?.replace === id || going().includes(id);

/** The controls of the chosen block, under the board, which shows its picture. */
export function Panel(properties: { block: Block; still: boolean; there: (panel: HTMLElement) => void }) {
  let whole!: HTMLElement;
  onMount(() => properties.there(whole));
  return (
    <section
      ref={whole}
      class="panel"
      inert={properties.still || leaving(properties.block)}
      classList={{ off: !properties.block.on, coming: leaving(properties.block) }}
      style={{ "--light": light(properties.block.kind) }}
      aria-label={called(properties.block)}
    >
      <Named block={properties.block} />
      <div class="sound" onScroll={(event) => hint(event.currentTarget)}>
        <Sound block={properties.block} />
      </div>
    </section>
  );
}

/** Tells the styles how high the foot of the page is: a message lies above it. */
function above(foot: HTMLElement) {
  const watch = new ResizeObserver(() => document.body.style.setProperty("--foot", `${foot.offsetHeight + 1}px`));
  watch.observe(foot);
  onCleanup(() => watch.disconnect());
}

/** One block, on the whole page: its sound in large controls, and the rest of the chain at the thumb. */
export function Editor(properties: { block: Block; close: () => void; choose: (id: number) => void }) {
  let strip!: HTMLDivElement;
  onMount(() => sideways(strip));
  createEffect(
    on(
      () => properties.block.id,
      (id, before) => {
        const mine = strip.children[chain.findIndex((block) => block.id === id)] as HTMLElement | undefined;
        const left = (mine?.offsetLeft ?? 0) - strip.offsetLeft + ((mine?.offsetWidth ?? 0) - strip.clientWidth) / 2;
        strip.scrollTo({ left, behavior: before ? "smooth" : "instant" });
      },
    ),
  );
  const line = createMemo(() => fitting(chain.map(face), 42, 46, 48));
  return (
    <PageOver
      class={`editor ${properties.block.on ? "" : "off"} ${housed(properties.block) ? "stand" : ""}`}
      style={{ "--light": light(properties.block.kind) }}
      title={called(properties.block)}
      back={() => properties.close()}
      to="the board"
      end={
        <>
          <Undo />
          <button
            type="button"
            class="tool"
            aria-label="More"
            onClick={() =>
              ask(
                called(properties.block),
                [
                  { label: "Duplicate", icon: "copy", run: () => duplicate(properties.block) },
                  ...moreMenu(properties.block),
                ],
                told(properties.block),
              )
            }
          >
            <Icon name="more" />
          </button>
        </>
      }
      foot={
        <footer ref={above}>
          <Show when={severalScenes()}>
            <Scenes />
          </Show>
          <div class="neighbors" ref={strip} style={{ "--cable": `${line().cable}px`, "--high": `${line().high}px` }}>
            <For each={chain}>
              {(block, place) => {
                const { held, ...hand } = holding((at) => ask(called(block), blockMenu(block), undefined, { at }));
                return (
                  <button
                    type="button"
                    class="outlined"
                    aria-label={called(block)}
                    aria-current={block.id === properties.block.id}
                    style={{
                      "--down": `${line().pieces[place()]?.down ?? 0}px`,
                      "--tall": `${line().pieces[place()]?.high ?? 0}px`,
                    }}
                    {...hand}
                    onClick={() => held() || properties.choose(block.id)}
                  >
                    <Look block={block} />
                  </button>
                );
              }}
            </For>
          </div>
        </footer>
      }
    >
      <Show when={rigState()} fallback={<Away />}>
        <div class="portrait" classList={{ coming: leaving(properties.block) }}>
          <Show
            when={housed(properties.block) && about(properties.block)}
            fallback={<Look block={properties.block} />}
            keyed
          >
            {(kind) => (
              <Show when={properties.block.id} keyed>
                <Scene block={properties.block} kind={kind} />
              </Show>
            )}
          </Show>
          <Named block={properties.block} removed={properties.close} />
          <Show when={soundState()?.bypass}>
            <Bypassed />
          </Show>
        </div>
        <Sound block={properties.block} />
      </Show>
    </PageOver>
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
    const watch = new ResizeObserver(measure);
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
  /** The knobs of a cabinet with two microphones: with one the places of the others stay free, so nothing moves. */
  const places = cabinet
    ? kind.params.filter(({ name }) => !apart.includes(name) && name !== ofSecond(parameters.angle)).length
    : 0;
  // what chooses the others comes before them
  const first = isRow(kind.params[0]) ? [kind.params[0].name] : [];
  const order = [...first, ...(orders[kind.name] ?? []), foot[kind.name]];
  const rank = (name: string) => (order.includes(name) ? order.indexOf(name) : order.length);

  const idle = (name: string) => properties.block.idle.includes(index(name));
  /** What only a second microphone has shows where it will be, and rests until there is one. */
  const rests = (name: string) =>
    cabinet && roomy() && idle(name) && [parameters.balance, ofSecond("delay")].includes(name);
  const synced = (name: string) => syncing(properties.block, kind.params, index(name));
  const works = createMemo(
    () =>
      kind.params
        .map(({ name }) => name)
        .filter((name) => !apart.includes(name) && (!idle(name) || synced(name) || rests(name)))
        .filter((name) => name !== (other() ? parameters.angle : ofSecond(parameters.angle)))
        .sort((one, other) => rank(one) - rank(other)),
    [],
    { equals: (before, after) => before.join() === after.join() },
  );
  const words = (name: string) => isRow(kind.params[index(name)]);
  const wide = (name: string) => name === foot[kind.name] || words(name);
  let all!: HTMLDivElement;
  /**
   * The controls, in groups. A row may change everything below it when only rows that stay are above it. When another
   * control does, nothing moves under the finger: what stops to work leaves its place to what begins to, and the rest
   * of that comes after.
   */
  const groups = createMemo<string[][]>((before) => {
    const [here, next] = [before.flat(), works()];
    // a page that is scrolled does not jump: see release
    if (all?.closest("main")?.scrollTop) all.style.minHeight = `${all.offsetHeight}px`;
    const above = here.slice(0, here.indexOf(last) + 1);
    if (
      !last ||
      cabinet ||
      (roomy() && !here.includes(last)) ||
      (above.length && above.every((name, place) => wide(name) && next[place] === name))
    )
      return [next];
    const fresh = next.filter((name) => !here.includes(name));
    const knobs = fresh.filter((name) => !wide(name));
    const filled = before.map((group) =>
      group.map((name) => (next.includes(name) || wide(name) ? name : (knobs.shift() ?? name))),
    );
    const rest = fresh.filter((name) => wide(name) || knobs.includes(name));
    return rest.length ? [...filled, rest] : filled;
  }, []);

  const machine = cabinet || loop || curve || faders.length > 0;
  const [room, setRoom] = createSignal({ width: 0, height: 0 });
  onMount(() => {
    const page = all.parentElement as HTMLElement;
    page.scrollTop = 0;
    const measure = () => {
      const { paddingLeft, paddingBottom } = getComputedStyle(page);
      const [side, under] = [paddingLeft, paddingBottom].map(Number.parseFloat);
      setRoom({ width: Math.min(page.clientWidth - 2 * side, widest), height: page.clientHeight - under });
      queueMicrotask(() => all.isConnected && fit(page)); // once all in it has its size, and before it shows
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(page);
    onCleanup(() => watch.disconnect());
    /** Takes the room at the end back once the page is so far up that nothing would jump. */
    const release = () => {
      const { minHeight } = all.style;
      if (!minHeight) return;
      const at = page.scrollTop;
      all.style.minHeight = "";
      if (page.scrollHeight - page.clientHeight >= at) return;
      all.style.minHeight = minHeight;
      page.scrollTop = at;
    };
    page.addEventListener("scroll", release, { passive: true });
    onCleanup(() => page.removeEventListener("scroll", release));
    createEffect(on(spots, () => roomy() && fit(page), { defer: true }));
  });
  /** Whether what it has besides knobs stands beside them. */
  const split = () => roomy() && machine && (curve || works().length > 1) && room().width > 700;
  /** The part that is left for knobs. In a low window those of a cabinet stand in one line. */
  const part = () => {
    if (cabinet && room().height < 330) return room().height < 300 ? 0.68 : 0.62;
    return loop ? 0.62 : 0.5;
  };
  const across = () => (split() ? (room().width - 16) * part() : room().width) + 8;
  /** What stands in the first lines: the tone, and what is chosen from a few words. */
  const firsts = (names: string[]) =>
    roomy() ? lines(names.filter(words).length + +!!kind.files, Math.floor(across() / (loop ? 150 : 225))) : [];
  /** How many knobs a line has room for: where the page does not scroll, as many as make them largest. */
  const most = () => {
    if (!roomy()) return cabinet && innerWidth >= 360 ? 4 : 3;
    if (cabinet && !split()) return places; // the scene has the rest
    const count = Math.max(...groups().map((names) => names.filter((name) => !wide(name)).length), curve ? 3 : places);
    const taken = groups().reduce(
      (sum, names) => sum + 76 * firsts(names).length,
      cabinet ? 80 : machine && !split() ? 200 : 0,
    );
    const size = (line: number) =>
      Math.min(across() / line - 28, (room().height - taken) / Math.ceil(count / line) - 76, 220);
    const tries = Array.from({ length: count }, (_, index) => count - index).filter(
      (line) => across() / line > (cabinet ? 60 : 76),
    );
    return tries.reduce((best, line) => (size(line) > 1.05 * size(best) ? line : best), tries[0] ?? 3);
  };
  /** How many knobs stand beside each other: all lines have the same places, and the last one may have fewer. */
  const abreast = createMemo(() => {
    const counts = [...groups().map((names) => names.filter((name) => !wide(name)).length), curve ? 3 : places];
    return Math.max(1, ...counts.map((count) => lines(count, most())[0] ?? 0));
  });
  /** How many columns all lines have in common, whether they have one more or less: few, as each has a gap. */
  const columns = createMemo(() => {
    const common = (one: number, other: number): number => (other ? common(other, one % other) : one);
    return [2 * abreast(), ...groups().flatMap(firsts)].reduce(
      (all, count) => (all * count) / common(all, count),
      cabinet ? 12 : 1,
    );
  });
  /** How many the fullest line has. One that takes a whole line wants some room. */
  const full = () => Math.max(machine ? 5 : kind.files ? 4 : 2, abreast(), ...groups().flatMap(firsts));
  /** Where each stands: its columns, and whether it has no other beside it. */
  const spots = createMemo(() => {
    const spans = (counts: number[]) => counts.flatMap((count) => Array<number>(count).fill(columns() / count));
    return new Map(
      groups().flatMap((names) => {
        const rows = names.filter(wide);
        const knobs = names.filter((name) => !wide(name));
        const alone = knobs.length === 1;
        // those before the first knob choose what the others are. Where there is room, all of them stand above
        const top = rows.filter((name) => (roomy() ? words(name) : names.indexOf(name) < names.indexOf(knobs[0])));
        const above = roomy() ? spans(firsts(names)).slice(+!!kind.files) : [];
        const row = (name: string, place: number) =>
          [name, { column: `span ${above[place] ?? columns()}`, alone: true }] as const;
        const span = alone ? columns() : columns() / abreast();
        // where there is room, the last line stands in the middle when it is not full
        const left = cabinet ? 0 : knobs.length % abreast();
        const middle = roomy() && !alone && left ? 1 + (columns() - left * span) / 2 : 0;
        const knob = (name: string, place: number) => {
          const first = middle && place === knobs.length - left;
          return [name, { column: `${first ? `${middle} / ` : ""}span ${span}`, alone }] as const;
        };
        return [
          ...top.map(row),
          ...knobs.map(knob),
          ...rows.filter((name) => !top.includes(name)).map((name) => row(name, above.length)),
        ];
      }),
    );
  });
  /** What a band of the parametric equalizer has. */
  const ofBand = createMemo(() => {
    const { frequency, gain, width } = bands[band()];
    return Object.entries({ Frequency: frequency, Gain: gain, Width: width }).flatMap(([title, name]) =>
      name ? [{ title, name }] : [],
    );
  });
  /** They stand in the middle, also when a band has only one. */
  const ofPlace = (place: number) => {
    const span = columns() / abreast();
    return `${place ? "" : `${1 + ((abreast() - ofBand().length) * span) / 2} / `}span ${span}`;
  };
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
    <div
      class="controls"
      classList={{ split: split(), filled: machine && !split(), housed: cabinet, curved: curve }}
      style={{
        "--columns": columns(),
        "--full": full(),
        "--beside": `${across() - 8}px`,
        "--level": places > 2 * abreast() ? "start" : "center", // a line may still come below
      }}
      ref={all}
    >
      <Show when={kind.files}>
        <div class="slot" style={{ "grid-column": `span ${columns() / (firsts(works())[0] ?? 1)}` }}>
          <Tone block={properties.block} list={() => properties.list()} />
          <Show when={kind.name === response && has(parameters.balance) && kind.files}>
            {(folder) => <Second block={properties.block} folder={folder()} />}
          </Show>
        </div>
      </Show>
      <div class="machine">
        <Show when={cabinet}>
          <Shelf block={properties.block} kind={kind} />
          <Show when={roomy()}>
            <Scene block={properties.block} kind={kind} />
          </Show>
        </Show>
        <Show when={loop}>
          <Loop
            hold={hold(parameters.loop)}
            tape={properties.block.loop}
            slow={value(properties.block, index(parameters.speed)) > 0.5}
          />
        </Show>
        <Show when={kind.name === graphicEqualizer}>
          <Sliders />
        </Show>
        <Show when={curve}>
          <Curve hold={hold} band={band()} choose={setBand} />
        </Show>
      </div>
      <div class="knobs">
        <Show when={curve}>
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
            {({ title, name }, place) => (
              <div class="slot" style={{ "grid-column": ofPlace(place()) }}>
                <Knob hold={hold(name)} title={title} />
              </div>
            )}
          </For>
        </Show>
        <Show when={afoot() && treadle(properties.block)}>
          {(one) => (
            <p class="footed" classList={{ needed: !!one().choice }}>
              <Icon name="treadle" />
              {one().choice
                ? `Choose ${one().choice?.title} to move it by foot.`
                : one().by
                  ? `${slotName(one().by as Slot)} moves it.`
                  : "No expression pedal moves it."}
            </p>
          )}
        </Show>
        <For each={[...spots().keys()]}>
          {(name) => (
            <div
              class="slot"
              classList={{ idle: !works().includes(name), resting: rests(name) }}
              inert={rests(name)}
              style={{ "grid-column": spots().get(name)?.column }}
            >
              <Control name={name} />
            </div>
          )}
        </For>
      </div>
      <Show when={faders.length && kind.name !== graphicEqualizer}>
        <div class="machine">
          <Sliders />
        </div>
      </Show>
    </div>
  );
}
