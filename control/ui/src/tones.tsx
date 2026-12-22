import { createEffect, createSignal, For, on, onCleanup, Show } from "solid-js";
import { About, Accounts, Me, SignIn, short, Who } from "./account";
import { chosen, Filters } from "./filters";
import { Icon } from "./icons";
import { setTab, tab } from "./layers";
import { Saved } from "./library";
import { Match } from "./match";
import { Pages } from "./pages";
import { Chip, Link, Missing, Row, Search } from "./parts";
import { change, creator, feed, feeds, filter, show } from "./search";
import { wifiState } from "./state";
import { open, setStore, setWaiting, store, trail, waiting } from "./store";
import { Bone, Card, Detail } from "./tone";
import { type Creator, creators, mine, search, signedIn, type Tone, trending } from "./tone3000";
import { setAsked } from "./turn";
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
const sorts = {
  "": "Best match",
  trending: "Trending",
  "downloads-all-time": "Most downloads",
  newest: "Newest",
  oldest: "Oldest",
};
/** Without a wish, what was typed counts, and else what others play. */
const sort = () => filter().sort || (filter().query ? "" : "trending");

/** In which order a list is, and the way to another. */
function Order(properties: { of: Record<string, string>; now: string; set: (name: string) => void }) {
  const keys = Object.keys(properties.of);
  const range = {
    title: "Sort by",
    unit: "",
    min: 0,
    max: keys.length - 1,
    defaultValue: 0,
    log: false,
    choices: Object.values(properties.of),
  };
  return (
    <button
      type="button"
      class="order"
      onClick={() =>
        setAsked({
          range,
          here: true,
          value: () => keys.indexOf(properties.now),
          set: (index) => properties.set(keys[index]),
        })
      }
    >
      {properties.of[properties.now]} <Icon name="list" />
    </button>
  );
}

export function Tones() {
  return (
    <section class="page tones" hidden={tab() !== "tones"}>
      <header>
        <h1 class="ways">
          <button type="button" aria-pressed={store()} onClick={() => setStore(true)}>
            Explore
          </button>
          <button type="button" aria-pressed={!store()} onClick={() => setStore(false)}>
            On the pedal
          </button>
        </h1>
        <Me />
      </header>
      <Show when={waiting()}>
        <div class="wanted">
          <span>Choose a tone for the board</span>
          <Chip
            choose={() => {
              setWaiting();
              setTab("board");
            }}
          >
            Cancel
          </Chip>
        </div>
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

/** What is there only while the page shows. */
function Here() {
  wifiState.hold();
  return (
    <>
      <Show when={trail().at(-1)} keyed>
        {(id) => <Detail id={id} />}
      </Show>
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
  createEffect(
    on(
      [creator, feed, filter],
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
  const type = (query: string) => {
    setTyped(query);
    clearTimeout(timer);
    timer = setTimeout(() => {
      change({ query });
      setTyped();
    }, 500);
  };
  let seen = new Set<number>(); // a tone with A1 and A2 models is found twice
  const load = async (page: number) => {
    const wanted = { ...filter(), sort: sort() };
    if (page === 1) seen = new Set();
    const found = await (!signedIn()
      ? trending(wanted)
      : feed() === "search"
        ? search(wanted, page)
        : mine(feed(), wanted, page));
    return { ...found, data: found.data.filter(({ id }) => !seen.has(id) && seen.add(id)) };
  };
  return (
    <>
      <Show
        when={creator()}
        fallback={
          <>
            <Search
              title={feed() === "creators" ? "Search creators" : "Search amps, pedals, cabinets"}
              value={typed() ?? filter().query}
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
            <div class="chips scrolling" ref={feedsRow}>
              <For each={Object.entries(feeds)}>
                {([name, title]) => (
                  <Chip on={feed() === name} choose={() => show(name)}>
                    {title}
                  </Chip>
                )}
              </For>
            </div>
          </>
        }
      >
        {(who) => (
          <>
            <div class="chips">
              <Chip choose={() => show("creators")}>
                <Icon name="back" /> Creators
              </Chip>
            </div>
            <About who={who()} />
          </>
        )}
      </Show>
      <Show when={signedIn() || feed() === "search"} fallback={<Closed />}>
        <Show when={feed() !== "creators"} fallback={<Creators />}>
          <Show when={feed() === "search"}>
            <div class="sorted">
              <Show when={signedIn()} fallback={<h2>Trending</h2>}>
                <Order of={sorts} now={sort()} set={(sort) => change({ sort })} />
              </Show>
              <Show when={!creator()}>
                <button type="button" class="matching" aria-label="Match a recording" onClick={() => setMatching(true)}>
                  <Icon name="wave" />
                  <span>
                    Match<i> a recording</i>
                  </span>
                </button>
              </Show>
            </div>
          </Show>
          <div class="chips chosen">
            <For each={chosen()}>
              {(one) => (
                <Chip label={`Without ${one.title}`} choose={() => change(one.drop)}>
                  {one.title} <Icon name="close" />
                </Chip>
              )}
            </For>
          </div>
          <Pages
            key={JSON.stringify([feed(), filter(), signedIn()])}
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
            icon={signedIn() && !chosen().length && !filter().query ? icons[feed()] : "search"}
          >
            {(tone: Tone) => <Card tone={tone} open={() => open(tone.id, tone)} />}
          </Pages>
          <Show when={!signedIn()}>
            <Closed />
          </Show>
        </Show>
      </Show>
      <p class="dim center credit" ref={top}>
        Tones by the creators of <Link to="https://www.tone3000.com">TONE3000</Link>
      </p>
    </>
  );
}

const icons: Record<string, string> = { favorited: "heart", downloaded: "download", created: "person" };
const nothingIn: Record<string, string> = {
  search: "Nothing found. Try other words or fewer filters.",
  favorited: "Tones that you give a heart on TONE3000 are here.",
  downloaded: "Tones that you got from TONE3000 are here.",
  created: "Tones that you share on TONE3000 are here.",
};

const Closed = () => (
  <Missing
    icon="lock"
    title="Sign in to TONE3000"
    text="With a free account you can search every tone, keep the ones you like, and get tones for the pedal."
  >
    <SignIn title="Sign in" />
  </Missing>
);

const BoneRow = () => (
  <Row picture={<span class="avatar bone" />} title={<span class="bone" />} lines={[<span class="bone" />]} />
);

const Creators = () => (
  <>
    <div class="sorted">
      <Order of={creatorSorts} now={creatorSort()} set={setCreatorSort} />
    </div>
    <Pages
      key={`${filter().query} ${creatorSort()}`}
      still={!store()}
      load={(page) => creators(filter().query, creatorSort(), page)}
      class="long"
      bone={<BoneRow />}
      empty={filter().query ? "Nobody has that name." : "There is nobody here yet."}
    >
      {(who: Creator) => <Who who={who} line={`${who.tones_count} tones · ${short(who.downloads_count)} downloads`} />}
    </Pages>
  </>
);
