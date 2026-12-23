import { createMemo, createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { sideways } from "./layers";
import { words } from "./packs";
import { Chip, Search } from "./parts";

const few = 8;
const order = new Intl.Collator("en", { numeric: true });

/** A list of names, which a long one lets people narrow: by typing, and by the words that tell the names apart. */
export function Narrow<Item>(properties: {
  of: Item[];
  name: (item: Item) => string;
  title: string;
  start?: Item;
  children: (item: Item) => JSX.Element;
  foot?: (shown: Item[]) => JSX.Element;
}) {
  const [typed, setTyped] = createSignal("");
  const [chosen, setChosen] = createSignal<{ word: string; title: string }[]>([]);
  // the list begins with the one that plays in sight
  const start = properties.start ? properties.of.indexOf(properties.start) : -1;
  const [most, setMost] = createSignal(Math.max(60, start + 30));
  const all = createMemo(() =>
    properties.of.map((item) => {
      const name = properties.name(item);
      return { item, name: name.toLowerCase(), words: new Map(words(name).map((word) => [word.toLowerCase(), word])) };
    }),
  );
  const matching = createMemo(() => {
    const parts = typed().toLowerCase().trim().split(/\s+/);
    return all().filter(
      ({ name, words }) => chosen().every(({ word }) => words.has(word)) && parts.every((part) => name.includes(part)),
    );
  });
  const shown = createMemo(() => matching().map(({ item }) => item));
  const facets = createMemo(() => {
    const counts = new Map<string, { title: string; count: number }>();
    for (const { words } of matching())
      for (const [word, title] of words) counts.set(word, { title, count: (counts.get(word)?.count ?? 0) + 1 });
    return [...counts]
      .filter(
        ([word, { count }]) => count > 1 && count < matching().length && !chosen().some((one) => one.word === word),
      )
      .sort(([, one], [, other]) => other.count - one.count)
      .slice(0, 30)
      .sort(([one], [other]) => order.compare(one, other));
  });
  let head: HTMLDivElement | undefined;
  let list!: HTMLDivElement;
  /** What stands over the head: the title of a sheet, or the bar of a page. */
  const above = () => head?.closest(".sheet, .page")?.querySelector<HTMLElement>(".top, header")?.offsetHeight ?? 0;
  /** Shows the list from its first hit, where that is out of sight. */
  const again = () => {
    setMost(60);
    const over = above() + (head?.offsetHeight ?? 0);
    list.style.scrollMarginTop = `${over}px`;
    if (head && list.getBoundingClientRect().top < head.getBoundingClientRect().bottom - 1) list.scrollIntoView();
  };
  /** The one that plays comes to the middle, and a whole row under the head. */
  const settle = () => {
    list.children[start]?.scrollIntoView({ block: "center" });
    const end = head?.getBoundingClientRect().bottom ?? 0;
    const first = [...list.children].find((row) => row.getBoundingClientRect().bottom > end + 1);
    if (!(first instanceof HTMLElement)) return;
    const top = list.closest(".sheet, main")?.getBoundingClientRect().top ?? 0;
    first.style.scrollMarginTop = `${end - top}px`;
    first.scrollIntoView();
  };
  const choose = (next: { word: string; title: string }[]) => {
    setChosen(next);
    again();
  };
  const seen = new IntersectionObserver(
    (entries) => entries.some((entry) => entry.isIntersecting) && setMost(most() + 120),
    { rootMargin: "900px" },
  );
  onCleanup(() => seen.disconnect());
  return (
    <>
      <Show when={properties.of.length > few}>
        <div class="narrowing" ref={head}>
          <Search
            title={`Search ${properties.of.length} ${properties.title}`}
            value={typed()}
            input={(text) => {
              setTyped(text);
              again();
            }}
          />
          <Show when={chosen().length || facets().length}>
            <div class="chips scrolling" ref={sideways}>
              <For each={chosen()}>
                {(one) => (
                  <Chip on choose={() => choose(chosen().filter((other) => other !== one))}>
                    {one.title}
                  </Chip>
                )}
              </For>
              <For each={facets()}>
                {([word, { title }]) => (
                  <Chip on={false} choose={() => choose([...chosen(), { word, title }])}>
                    {title}
                  </Chip>
                )}
              </For>
            </div>
          </Show>
        </div>
      </Show>
      <div
        class="box long"
        ref={(element) => {
          list = element;
          requestAnimationFrame(() => {
            head?.style.setProperty("--under", `${above()}px`);
            if (start < 4) return;
            // rows out of sight have their real height only once they are near
            for (let frame = 0; frame < 8; frame++) setTimeout(settle, frame * 20);
          });
        }}
      >
        <For
          each={shown().slice(0, most())}
          fallback={<p class="dim center none-found">Nothing here has that name.</p>}
        >
          {properties.children}
        </For>
      </div>
      <Show when={shown().length > most()}>
        <div ref={(end) => seen.observe(end)} />
      </Show>
      {properties.foot?.(shown())}
    </>
  );
}
