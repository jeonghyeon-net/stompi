import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Accounts, Me, short, Who } from "./account";
import { chosen, Filters } from "./filters";
import { Icon } from "./icons";
import { layer, setTab, sideways, tab, touched, wide } from "./layers";
import { Saved } from "./library";
import { called } from "./look";
import { Closed, Maker } from "./maker";
import { Match } from "./match";
import { Order, sorts } from "./order";
import { Pages } from "./pages";
import { Chip, Chosen, Link, Row, Search } from "./parts";
import { change, feed, feeds, filter, setFeed, unseen } from "./search";
import { wifiState } from "./state";
import { editing, open, setPicking, setStore, setTrail, store, trail, waiting } from "./store";
import { Bone, Card, Detail } from "./tone";
import { type Creator, creators, latest, mine, search, signedIn, type Tone, trending, turns } from "./tone3000";
import { chain } from "./turn";
import "./tones.css";

const [filtering, setFiltering] = createSignal(false);
const [matching, setMatching] = createSignal(false);
const [creatorSort, setCreatorSort] = createSignal("downloads");
const creatorSorts = {
  downloads: "Most downloads",
  favorites: "Most likes",
  tones: "Most tones",
  models: "Most models",
};
/** Without a wish, what was typed counts, and else what others play. */
const sort = () => filter().sort || (filter().query ? "" : "trending");

/** Shows the tones of the world or of the pedal, without the one that was open beside the others. */
function look(explore: boolean) {
  setTrail([]);
  setStore(explore);
}

export function Tones() {
  createEffect(() => {
    if (tab() === "tones") return;
    setFiltering(false);
    setMatching(false);
  });
  let page!: HTMLElement;
  const [left, setLeft] = createSignal(false);
  // what was opened lies over the side where the list was not pressed, so that nothing moves under the hand
  createEffect(
    on(
      () => trail()[0],
      (one, before) => {
        const [from, over] = [touched(), page.querySelector<HTMLElement>(".over")];
        if (!one || !over || !from || !page.contains(from.element)) return;
        const { left: start, right: end } = page.getBoundingClientRect();
        const covered = [start + over.offsetWidth - from.box.left, from.box.right - end + over.offsetWidth];
        const [atLeft, atRight] = covered.map((part) => Math.max(0, part));
        setLeft(atLeft < atRight || (atLeft === atRight && !!before && left()));
      },
    ),
  );
  return (
    <section class="page tones" classList={{ left: left() }} hidden={tab() !== "tones"} ref={page}>
      <header>
        <h1 class="ways">
          <button type="button" aria-pressed={store()} onClick={() => look(true)}>
            Explore
          </button>
          <button type="button" aria-pressed={!store()} onClick={() => look(false)}>
            On the pedal
          </button>
        </h1>
        <Me />
      </header>
      <Show when={waiting()}>
        <Wanted />
      </Show>
      <main hidden={!store()}>
        <Browse />
      </main>
      <Show when={!store()}>
        <main>
          <Saved />
        </main>
      </Show>
      <Show when={tab() === "tones"}>
        <Here />
      </Show>
    </section>
  );
}

/** What a tone is looked for. The way back leads to the list that it was looked for from. */
function Wanted() {
  const close = () => setTab("board");
  if (editing()) layer(close); // below that list is the page of the block
  layer(close);
  const replaced = () => called(chain.find(({ id }) => id === waiting()?.replace));
  return (
    <div class="wanted">
      <span class="short">{replaced() ? `Choose what replaces “${replaced()}”` : "Choose a tone for the board"}</span>
      <Chip
        choose={() => {
          setPicking();
          setTab("board");
        }}
      >
        Cancel
      </Chip>
    </div>
  );
}

/** What is there only while the page shows. */
function Here() {
  wifiState.hold();
  return (
    <>
      {/* Those below stay as they are, for the way back */}
      <For each={trail()}>{(one) => (typeof one === "number" ? <Detail id={one} /> : <Maker who={one} />)}</For>
      <Show when={filtering()}>
        <Filters close={() => setFiltering(false)} />
      </Show>
      <Show when={matching()}>
        <Match close={() => setMatching(false)} />
      </Show>
      <Accounts />
    </>
  );
}

function Browse() {
  let feedsRow: HTMLDivElement | undefined;
  let top!: HTMLParagraphElement;
  onMount(() => feedsRow && sideways(feedsRow));
  createEffect(
    on(
      [feed, filter],
      () => {
        top.parentElement?.scrollTo(0, 0);
        feedsRow?.querySelector('[aria-pressed="true"]')?.scrollIntoView({ inline: "center", block: "nearest" });
      },
      { defer: true },
    ),
  );
  let timer = 0;
  onCleanup(() => clearTimeout(timer));
  const [typed, setTyped] = createSignal<string>(); // and not looked for yet
  const [somebody, setSomebody] = createSignal(""); // whose name is looked for
  const type = (query: string) => {
    setTyped(query);
    clearTimeout(timer);
    timer = setTimeout(() => {
      feed() === "creators" ? setSomebody(query) : change({ query });
      setTyped();
    }, 500);
  };
  const forget = () => {
    clearTimeout(timer);
    setTyped();
  };
  // another search began or ended: these words were not for it
  createEffect(on([waiting, createMemo(() => filter().query)], forget, { defer: true }));
  const show = (name: string) => {
    forget();
    setSomebody("");
    setTrail([]);
    setFeed(name);
  };
  const load = unseen((page) => {
    const wanted = { ...filter(), sort: sort() };
    if (!signedIn()) return trending(wanted);
    if (feed() === "search") return search(wanted, page);
    return feed() === "latest" ? latest(wanted) : mine(feed(), wanted, page);
  });
  return (
    <>
      <Search
        title={feed() === "creators" ? "Search creators" : "Search tones"}
        value={typed() ?? (feed() === "creators" ? somebody() : filter().query)}
        input={type}
      >
        <Show when={feed() !== "creators"}>
          <button
            type="button"
            class="tool"
            classList={{ lit: !!chosen().length }}
            aria-label="Filters"
            onClick={() => setFiltering(true)}
          >
            <Icon name="adjust" />
          </button>
        </Show>
      </Search>
      <div class="chips scrolling feeds" ref={feedsRow}>
        <For each={Object.entries(feeds)}>
          {([name, title]) => (
            <Chip on={feed() === name} choose={() => show(name)}>
              {title}
            </Chip>
          )}
        </For>
      </div>
      <Show when={signedIn() || feed() === "search"} fallback={<Closed />}>
        <Show when={feed() !== "creators"} fallback={<Creators named={somebody()} />}>
          <Chosen of={chosen()} />
          <Show when={feed() === "search"}>
            <div class="sorted">
              <Show when={signedIn()} fallback={<h2>Trending</h2>}>
                <Order of={sorts} now={sort()} set={(sort) => change({ sort })} />
              </Show>
              <button type="button" class="matching" onClick={() => setMatching(true)}>
                <Icon name="wave" />
                <span>
                  <i>Find </i>by recording
                </span>
              </button>
            </div>
          </Show>
          <Pages
            key={JSON.stringify([feed(), filter(), signedIn(), feed() in own && turns()])}
            still={!store()}
            load={load}
            class="grid spot"
            bone={<Bone />}
            empty={
              !signedIn()
                ? "None of the trending tones is like that."
                : chosen().length || filter().query
                  ? nothingIn.search
                  : nothingIn[feed()]
            }
            foot={!signedIn() && <Closed />}
            icon={signedIn() && !chosen().length && !filter().query ? icons[feed()] : "search"}
          >
            {(tone: Tone) => (
              <Card tone={tone} current={wide() && trail()[0] === tone.id} open={() => open(tone.id, tone, true)} />
            )}
          </Pages>
        </Show>
      </Show>
      <p class="dim center credit" ref={top}>
        Tones by the creators of <Link to="https://www.tone3000.com">TONE3000</Link>
      </p>
    </>
  );
}

const icons: Record<string, string> = { favorited: "heart", downloaded: "download", created: "person" };
/** The lists that somebody changes in the app. */
const own = { favorited: true, downloaded: true };
const nothingIn: Record<string, string> = {
  search: "Nothing found. Try other words or fewer filters.",
  latest: "There is nothing new now.",
  favorited: "Tones that you give a heart on TONE3000 are here.",
  downloaded: "Tones that you got from TONE3000 are here.",
  created: "Tones that you share on TONE3000 are here.",
};

const BoneRow = () => (
  <Row picture={<span class="avatar bone" />} title={<span class="bone" />} lines={[<span class="bone" />]} />
);

const Creators = (properties: { named: string }) => (
  <>
    <div class="sorted">
      <Order of={creatorSorts} now={creatorSort()} set={setCreatorSort} />
    </div>
    <Pages
      key={`${properties.named} ${creatorSort()}`}
      still={!store()}
      load={(page) => creators(properties.named, creatorSort(), page)}
      class="long rows"
      bone={<BoneRow />}
      empty={properties.named ? "Nobody has that name." : "There is nobody here yet."}
    >
      {(who: Creator) => (
        <Who
          who={who}
          line={`${who.tones_count} ${who.tones_count === 1 ? "tone" : "tones"} · ${short(who.downloads_count)} downloads`}
          first
          current={wide() && trail()[0] === who}
        />
      )}
    </Pages>
  </>
);
