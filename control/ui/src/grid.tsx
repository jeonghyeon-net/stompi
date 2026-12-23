import { createEffect, createMemo, createSignal, For, type JSX, on, onCleanup, onMount, Show } from "solid-js";
import { type Face, fitting, front, Gear, ready } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, live, wide } from "./layers";
import { appearance, called, face, Look, silent, titled } from "./look";
import { brief } from "./names";
import { type Action, ask } from "./parts";
import { next } from "./presets";
import { board, clear, type Level, levels, none, over, side } from "./sizes";
import { createSorting } from "./sorting";
import { chosen, coming, going, move, remove, setChosen, setKnown, setPicking, sought } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const margin = 8; // around the chain
/** The part of the page for the chain, at most, where the controls of a block are below it. They need some height. */
const part = (width: number, height: number) =>
  height > width ? limit(1 - 580 / height, 0.34, 0.4) : height < 660 ? 0.4 : limit(1 - 524 / height, 0.44, 0.5);
const beneath = 40; // points under it, for a message
const near = 40; // points beside the board that still belong to it for a block in the hand
const small = { wide: 32, tall: 28 }; // the gear of the whole chain at most
const message = 320; // points beside the whole chain, where there is room for both

/** Where a piece of gear hangs on the cable by its jacks, whatever hangs beside it. */
function hung(face: Face, { broad, tall, room }: Level) {
  const { width, height, jack = height / 2 } = front(face);
  const [cable, at] = [over * room, jack / height];
  const high = Math.min(tall, (broad * height) / width, cable / at, (room - cable) / (1 - at));
  return { high, wide: (high * width) / height, down: cable - high * at };
}

/**
 * The chain, in rows as people read: from left to right, and on in the next row once one is full. Every block has a
 * place of the same size, however many there are. Tap a block, or hold it: to move it, to drop it where it goes away,
 * or for what else can be done with it.
 */
export function Grid(properties: {
  choose: (block: Block) => void;
  menu: (block: Block) => Action[];
  hint?: JSX.Element; // below the chain
  feet?: JSX.Element; // instead of it, or below it on a phone and below the whole of a long chain
}) {
  /** Whether the page has the controls of a block below the chain. */
  const shared = () => wide() && !live();
  /** Whether both lines below it are there for good, so that no gear changes its size when one of them is needed. */
  const lined = () => !wide() && !live();
  const [room, setRoom] = createSignal({ width: 0, height: 0, line: 13 }); // more with large text
  const [seen, setSeen] = createSignal({ top: 0, height: 0 }); // of the chain
  let area!: HTMLDivElement;
  let sample!: HTMLSpanElement;
  onMount(() => {
    const page = area.parentElement as HTMLElement;
    const measure = () => {
      const { clientWidth: width, clientHeight: height } = page;
      const free = shared()
        ? part(width, height) * height - beneath - 2 * margin
        : area.clientHeight - (live() ? 0 : 2 * margin);
      const next = { width: area.clientWidth, height: free, line: sample.offsetHeight };
      setRoom((last) =>
        next.width === last.width && next.height === last.height && next.line === last.line ? last : next,
      );
      look();
    };
    measure();
    // before anything shows, once all around it has its new size
    createEffect(on([shared, live], () => queueMicrotask(measure), { defer: true }));
    const watch = new ResizeObserver(measure);
    watch.observe(page);
    watch.observe(area);
    watch.observe(sample);
    onCleanup(() => watch.disconnect());
  });
  const look = () => setSeen({ top: area.scrollTop, height: area.clientHeight });
  const [late, setLate] = createSignal(false); // the pictures
  const complete = createMemo(() => !chain.map((block) => ready(face(block))).includes(false));
  createEffect(() => {
    setLate(false);
    if (complete()) return;
    const timer = setTimeout(() => setLate(true), 1000);
    onCleanup(() => clearTimeout(timer));
  });
  /** The blocks that show: those from before stay until all pictures of the next ones are there. */
  const shown = createMemo<Block[]>((last) => (complete() || late() ? [...chain] : last), []);
  const ghost = -1; // stands for the block that comes
  /** The blocks, and a place for the one that the pedal puts among them. */
  const items = createMemo(() => {
    const all = shown().map((block) => block.id);
    const place = coming()?.place;
    if (place !== undefined) all.splice(place, 0, ghost);
    return all;
  });
  const sizes = createMemo(() => {
    const all = { ...room(), feet: live(), framed: shared() };
    return live() ? levels(all) : [board(all)];
  });
  const level = createMemo<Level>(
    () => sizes().find(({ rows, across }) => items().length <= rows * across) ?? sizes().at(-1) ?? none,
  );
  /** How many stand in each row. On the board all but the last are full, so that no block moves when one comes. */
  const rows = createMemo(() => {
    const [count, { across }] = [items().length, level()];
    const all = Math.max(1, Math.ceil(count / across));
    if (!live()) return Array.from({ length: all }, (_, row) => (row < all - 1 ? across : count - across * (all - 1)));
    return Array.from({ length: all }, (_, row) => Math.floor(count / all) + +(row < count % all));
  });
  const layout = createMemo<Level>(() => {
    const { width } = room();
    if (!live() || rows().length < 2) return level();
    return { ...level(), wide: (width - 2 * side(width)) / Math.max(...rows()) };
  });
  const tall = () => rows().length * layout().high - layout().lane;
  /** What the page keeps for the chain, however long that is. */
  const space = () => level().rows * level().high - level().lane;
  /** While the feet play, a single row stands in the middle. */
  const start = () =>
    live() && rows().length < 2 ? (room().width - items().length * layout().wide) / 2 : side(room().width);
  const spots = createMemo(() =>
    rows().flatMap((count, row) => Array.from({ length: count }, (_, column) => ({ row, column }))),
  );
  const at = (place: number) => {
    const { row, column } = spots()[place] ?? { row: 0, column: 0 };
    return { x: start() + column * layout().wide, y: row * layout().high };
  };
  const find = (id: number) => chain.find((block) => block.id === id);
  let bin: HTMLDivElement | undefined;
  const [below, setBelow] = createSignal(false); // the finger, below the board
  const sorting = createSorting({
    items,
    at,
    page: () => area,
    away: {
      over: ({ x, y }) => {
        setBelow(y > area.getBoundingClientRect().bottom + beneath);
        const { left, top, right, bottom } = bin?.getBoundingClientRect() ?? new DOMRect();
        return x > left && x < right && y > top && y < bottom;
      },
      outside: ({ x, y }) => {
        const { left, top, right, bottom } = area.getBoundingClientRect();
        return x < left - near || x > right + near || y < top - near || y > bottom + margin;
      },
      drop: (id) => {
        const block = find(id);
        return block && remove(block);
      },
    },
    menu: (id, at, held) => {
      const block = find(id);
      if (shared()) setChosen(id);
      const menu = block && ask(called(block), properties.menu(block), undefined, { at, held });
      setAsked(menu && { id, open: menu.open });
      return menu;
    },
    nearest: ({ x, y }) => {
      const row = limit(Math.round(y / layout().high), 0, rows().length - 1);
      const column = limit(Math.round((x - start()) / layout().wide), 0, rows()[row] - 1);
      return spots().findIndex((spot) => spot.row === row && spot.column === column);
    },
    drop: async (from, to) => {
      if (await move(items()[from], to)) setKnown();
    },
  });
  /** The block that a menu is about. */
  const [asked, setAsked] = createSignal<{ id: number; open: () => boolean }>();
  const moving = () => !!sorting.lifted()?.loose && sorting.moved();
  createEffect(() => moving() || setBelow(false));
  createEffect(() => {
    const item = sorting.lifted()?.item;
    if (moving() && shared() && item !== undefined) setChosen(item);
  });
  // others make room for what is moved. Whatever else changes is at its place at once
  const [gliding, setGliding] = createSignal(false);
  createEffect(() => {
    if (sorting.lifted()) return setGliding(true);
    const timer = setTimeout(() => setGliding(false), 200);
    onCleanup(() => clearTimeout(timer));
  });
  /** From the guitar at the left to the end at the right. It turns only at the end of a row, to get to the next. */
  const cable = () => {
    const { high, lane, room: above } = layout();
    const { width } = room();
    const jacks = over * above;
    let path = `M0 ${jacks}`;
    for (let row = 1; row < rows().length; row++) {
      const between = row * high - lane / 2;
      path += `H${width - 14}q6 0 6 6V${between - 6}q0 6 -6 6H14q-6 0 -6 6V${row * high + jacks - 6}q0 6 6 6`;
    }
    return `${path}H${width}`;
  };
  const arriving = () => {
    const { kind = "", file = "", box } = coming() ?? {};
    return appearance({ kind, file, box });
  };
  /** Brings the row of a block into sight. */
  const reveal = (place: number) => {
    const { high, lane } = layout();
    const top = spots()[place].row * high;
    const under = top + high - lane + 2 * margin - area.clientHeight;
    if (top < area.scrollTop) area.scrollTo({ top });
    else if (under > area.scrollTop) area.scrollTo({ top: under });
  };
  let wanted: number | undefined; // it may come only later
  createEffect(
    on([() => (coming() && !coming()?.replace ? ghost : chosen()), items], ([item, now], before) => {
      const [last, those] = before ?? [];
      if (item !== last) wanted = item;
      if (those?.length && !those.some((id) => now.includes(id))) {
        area.scrollTo({ top: 0, behavior: "instant" });
        wanted = shared() ? item : undefined;
      }
      const place = now.indexOf(wanted ?? Number.NaN);
      if (place < 0 || live()) return;
      wanted = undefined;
      requestAnimationFrame(() => spots()[place] && reveal(place));
    }),
  );
  createEffect(
    on(
      sought,
      (block) => {
        const place = items().indexOf(block?.id ?? Number.NaN);
        if (place >= 0 && !live()) requestAnimationFrame(() => spots()[place] && reveal(place));
      },
      { defer: true },
    ),
  );
  const spot = (item: number) => {
    const { x, y } = sorting.spot(item);
    // the one in the hand is drawn above all others, and must not make the board longer
    return moving() && sorting.lifted()?.item === item ? { x, y: limit(y, 0, tall() - layout().high) } : { x, y };
  };
  const stand = (item: number, look: Face) => {
    const { wide, high, lane, room } = layout();
    const { high: tall, wide: across, down } = hung(look, layout());
    return {
      width: `${wide}px`,
      height: `${high - lane}px`,
      transform: `translate(${spot(item).x}px, ${spot(item).y}px)`,
      "--down": `${down}px`,
      "--tall": `${tall}px`,
      "--wide": `${across}px`,
      // names stand below the lowest that gear can hang, whatever hangs there
      "--rest": `${room - down - tall}px`,
    };
  };
  /** The name under the gear. Where there is no room for it, it shows for the chosen block, and under a mouse. */
  const Name = (properties: { text: string }) => (
    <span
      class="short"
      classList={{ peek: !layout().lines }}
      style={
        layout().lines
          ? {
              "--lines": layout().lines,
              "max-width": `${(layout().wide - clear(shared())) / layout().letters}px`,
              zoom: layout().letters,
            }
          : undefined
      }
    >
      {bound(brief[properties.text] ?? properties.text)}
    </span>
  );
  let touched = false;
  const tile = (block: Block) => {
    if (!live()) return { ...sorting.hand(block.id), onClick: () => sorting.tapped() && properties.choose(block) };
    return {
      // like a foot switch, at once
      onPointerDown: () => {
        touched = true;
        properties.choose(block);
      },
      // from a keyboard or a screen reader
      onClick: () => {
        if (!touched) properties.choose(block);
        touched = false;
      },
    };
  };
  /** The block in the hand, over everything. */
  const Hand = (properties: { block: Block }) => {
    const [from, setFrom] = createSignal({ x: 0, y: 0 });
    let air!: HTMLDivElement;
    onMount(() => {
      const [here, there] = [air, area].map((element) => element.getBoundingClientRect());
      const top = area.querySelector<HTMLElement>(".run")?.offsetTop ?? 0;
      setFrom({ x: there.left - here.left, y: there.top - here.top + top });
    });
    const at = () => sorting.spot(properties.block.id);
    return (
      <div class="air" ref={air} aria-hidden="true">
        <div
          class="tile"
          style={{
            ...stand(properties.block.id, face(properties.block)),
            transform: `translate(${from().x + at().x}px, ${from().y + at().y - seen().top}px)`,
          }}
        >
          <span class="hold">
            <Look block={properties.block} />
            <Show when={shared() && sorting.out()}>
              <b class="verdict">
                <Icon name="trash" />
                Let go to remove
              </b>
            </Show>
          </span>
        </div>
      </div>
    );
  };
  const each = () =>
    Math.min(small.wide, (room().width - 2 * side(room().width) - (shared() ? message : 0)) / shown().length);
  const line = createMemo(() => fitting(shown().map(face), each() - 1, small.tall, small.tall));
  /** The part of the chain that is in sight: where it begins, and how long it is. */
  const sight = () => {
    const { high, across } = layout();
    const row = (at: number) => limit((at * across) / high / shown().length, 0, 1);
    const from = row(seen().top);
    return { left: `${100 * from}%`, width: `${100 * (row(seen().top + seen().height + layout().lane) - from)}%` };
  };
  /** The places in sight where nothing stands yet, on a board that has the room for all of its rows. */
  const free = createMemo(() => {
    const [count, { rows: most, across }] = [items().length, level()];
    const all = Math.max(most, rows().length) * across;
    return shared() && room().width ? Array.from({ length: all - count }, (_, place) => count + place) : [];
  });
  const vacant = (place: number) => {
    const { across } = level();
    const { wide, high, broad, tall, room: above } = layout();
    const [width, height] = [Math.min(broad, wide - 14), 0.8 * tall];
    const x = start() + (place % across) * wide + (wide - width) / 2;
    const y = Math.floor(place / across) * high + over * above - height / 2;
    return { width: `${width}px`, height: `${height}px`, transform: `translate(${x}px, ${y}px)` };
  };
  const longer = () => !live() && rows().length > level().rows;
  /** All of a chain that is longer than the board, small, and what of it is in sight. A finger on it goes there. */
  const Whole = () => {
    const go = (event: PointerEvent & { currentTarget: HTMLElement }) => {
      if (!event.buttons) return;
      event.currentTarget.setPointerCapture(event.pointerId);
      const { left, width } = event.currentTarget.getBoundingClientRect();
      const at = ((event.clientX - left) / width) * (shown().length / layout().across) * layout().high;
      area.scrollTo({ top: at - area.clientHeight / 2, behavior: "instant" });
    };
    return (
      <div class="hint">
        <div class="whole-chain" aria-hidden="true" onPointerDown={go} onPointerMove={go}>
          <i class="cable" style={{ "--below": `${line().cable - line().high / 2}px` }} />
          <For each={shown()}>
            {(block, place) => (
              <span
                classList={{ now: shared() && chosen() === block.id }}
                style={{
                  width: `${each()}px`,
                  height: `${line().high}px`,
                  "--down": `${line().pieces[place()]?.down ?? 0}px`,
                  "--tall": `${line().pieces[place()]?.high ?? 0}px`,
                }}
              >
                <Gear {...face(block)} />
              </span>
            )}
          </For>
          <i class="sight" style={sight()} />
        </div>
      </div>
    );
  };
  return (
    <>
      <div
        class="blocks"
        classList={{ moving: !!sorting.lifted(), gliding: gliding() }}
        style={{ "--chain": `${tall()}px`, "--space": `${space()}px`, "--lamp": `${layout().lamp}px` }}
        ref={area}
        inert={next() !== undefined}
        onScroll={look}
      >
        <span class="sample" ref={sample} aria-hidden="true">
          A
        </span>
        <div class="run">
          <For each={free()}>
            {(place) => (
              <i
                class="vacant"
                style={vacant(place)}
                aria-hidden="true"
                onClick={() => setPicking({ place: chain.length })}
              >
                <Icon name="plus" />
              </i>
            )}
          </For>
          <svg aria-hidden="true">
            <path d={cable()} />
          </svg>
          <For each={room().width ? shown() : []}>
            {(block) => (
              <button
                type="button"
                class="tile"
                classList={{
                  off: !block.on || silent(block),
                  loose: sorting.lifted()?.item === block.id && moving(),
                  asked: asked()?.id === block.id && asked()?.open(),
                  coming: coming()?.replace === block.id || going().includes(block.id),
                }}
                style={stand(block.id, face(block))}
                aria-label={called(block)}
                aria-pressed={live() ? block.on : undefined}
                aria-current={shared() && chosen() === block.id}
                inert={going().includes(block.id)}
                on:touchmove={{ passive: false, handleEvent: sorting.guard }}
                {...tile(block)}
              >
                <span class="hold">
                  <Look block={block} />
                  <i class="rest" />
                  <Show when={live()}>
                    <i class="lamp" />
                  </Show>
                  <Name text={called(block)} />
                  <Show when={silent(block)}>
                    <small>{layout().lines ? "No tone" : "!"}</small>
                  </Show>
                </span>
              </button>
            )}
          </For>
          <Show when={items().includes(ghost)}>
            <div class="tile coming" style={stand(ghost, arriving())} role="status" aria-label="Adding">
              <span class="hold">
                <Gear {...arriving()} />
                <i class="rest" />
                <Name text={titled(coming() ?? { kind: "", file: "" })} />
              </span>
            </div>
          </Show>
        </div>
      </div>
      <Show
        when={longer()}
        fallback={
          <Show when={lined() || !properties.feet || moving()}>
            <p class="hint">{moving() ? shared() && !below() && "Drag down to remove" : properties.hint}</p>
          </Show>
        }
      >
        <Whole />
      </Show>
      <Show when={lined() || (properties.feet && !moving())}>
        <div class="hint lower">{!moving() && properties.feet}</div>
      </Show>
      <Show when={moving() && (below() || !shared())}>
        <div class="bin" classList={{ aimed: sorting.out() }} ref={bin}>
          {/* aimed at, the block in the hand has the words where there is room beside the finger */}
          <Show when={!shared() || !sorting.out()}>
            <p>
              <Icon name="trash" />
              {sorting.out() ? "Let go to remove" : "Drop here to remove"}
            </p>
          </Show>
        </div>
      </Show>
      <Show when={moving()}>
        <Show when={shown().find(({ id }) => id === sorting.lifted()?.item)}>
          {(block) => <Hand block={block()} />}
        </Show>
      </Show>
    </>
  );
}
