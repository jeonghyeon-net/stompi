import { createEffect, createSignal, For, on, onCleanup, Show } from "solid-js";
import { About, Accounts, called, Me, setSigning, short, Verified } from "./account";
import { chosen, Filters } from "./filters";
import { Saved } from "./library";
import { Match } from "./match";
import { Pages } from "./pages";
import { Icon, Link, Missing, Picture, Search, tab } from "./parts";
import { change, creator, feed, feeds, filter, show, showCreator } from "./search";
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
  favorites: "Most favorites",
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
        <button
          type="button"
          class="tool"
          aria-label="Match a recording"
          onClick={() => (signedIn() ? setMatching(true) : setSigning(true))}
        >
          <Icon name="wave" />
        </button>
        <Me />
      </header>
      <Show when={waiting()}>
        <div class="wanted">
          <span>Choose a tone for the board</span>
          <button type="button" class="chip" onClick={() => setWaiting()}>
            Cancel
          </button>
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
  const type = (query: string) => {
    clearTimeout(timer);
    timer = setTimeout(() => change({ query }), 500);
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
              value={filter().query}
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
            <div class="chips row feeds" ref={feedsRow}>
              <For each={Object.entries(feeds)}>
                {([name, title]) => (
                  <button type="button" class="chip" aria-pressed={feed() === name} onClick={() => show(name)}>
                    {title}
                  </button>
                )}
              </For>
            </div>
          </>
        }
      >
        {(who) => (
          <>
            <button type="button" class="chip return" onClick={() => show("creators")}>
              <Icon name="back" /> Creators
            </button>
            <About who={who()} />
          </>
        )}
      </Show>
      <Show when={signedIn() || feed() === "search"} fallback={<Closed />}>
        <Show when={feed() !== "creators"} fallback={<Creators />}>
          <div class="chips sorted">
            <Show when={signedIn()} fallback={<h2>Trending</h2>}>
              <Show when={feed() === "search"}>
                <Order of={sorts} now={sort()} set={(sort) => change({ sort })} />
              </Show>
            </Show>
            <For each={chosen()}>
              {(one) => (
                <button type="button" class="chip" aria-label={`Without ${one.title}`} onClick={() => change(one.drop)}>
                  {one.title} <Icon name="close" />
                </button>
              )}
            </For>
          </div>
          <Pages
            key={JSON.stringify([feed(), filter(), signedIn()])}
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
            {(tone: Tone) => <Card tone={tone} open={() => open(tone.id)} />}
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
    text="With a free account you can search every tone, keep favorites, and get tones for the pedal."
  >
    <button type="button" class="wide strong" onClick={() => setSigning(true)}>
      Sign in
    </button>
  </Missing>
);

const BoneRow = () => (
  <div class="row">
    <span class="avatar bone" />
    <span class="text">
      <span class="bone" />
    </span>
  </div>
);

const Creators = () => (
  <>
    <div class="chips sorted">
      <Order of={creatorSorts} now={creatorSort()} set={setCreatorSort} />
    </div>
    <Pages
      key={`${filter().query} ${creatorSort()}`}
      load={(page) => creators(filter().query, creatorSort(), page)}
      class="rows"
      bone={<BoneRow />}
      empty="Nobody has that name."
    >
      {(who: Creator) => (
        <button type="button" class="row" onClick={() => showCreator(who)}>
          <Picture class="avatar" of={who.avatar_url} icon="person" />
          <span class="text">
            <b class="who">
              <span>{called(who)}</span> <Verified who={who} />
            </b>
            <small>
              {who.tones_count} tones · {short(who.downloads_count)} downloads
            </small>
          </span>
          <Icon name="next" />
        </button>
      )}
    </Pages>
  </>
);
