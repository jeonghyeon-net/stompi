import { createEffect, createSignal, For, on, onCleanup, Show } from "solid-js";
import { About, Accounts, called, Me, setSigning, short, Verified } from "./account";
import { chosen, Filters } from "./filters";
import { Saved } from "./library";
import { Match } from "./match";
import { Pages } from "./pages";
import { Icon, Link, Missing, Picture, Search, tab } from "./parts";
import { change, creator, feed, feeds, filter, setFilter, show, showCreator } from "./search";
import { wifiState } from "./state";
import { open, setStore, setWaiting, store, trail, waiting } from "./store";
import { Bone, Card, Detail } from "./tone";
import { type Creator, creators, latest, mine, search, signedIn, type Tone, trending } from "./tone3000";
import "./tones.css";

const [filtering, setFiltering] = createSignal(false);
const [matching, setMatching] = createSignal(false);
const [creatorSort, setCreatorSort] = createSignal("downloads");
const creatorSorts = ["downloads", "favorites", "tones", "models"];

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
    timer = setTimeout(() => (feed() === "creators" ? setFilter({ ...filter(), query }) : change({ query })), 500);
  };
  let seen = new Set<number>(); // a tone with A1 and A2 models is found twice
  const load = async (page: number) => {
    const query = filter();
    if (page === 1) seen = new Set();
    const found = await (feed() === "trending"
      ? trending(query.gears[0] ?? "")
      : feed() === "latest"
        ? latest()
        : feed() === "search"
          ? search(query, page)
          : mine(feed() as "created", query.gears[0] ?? "", query.query, page));
    const fits = (tone: Tone) =>
      !seen.has(tone.id) && (!query.format || tone.format === query.format) && seen.add(tone.id);
    return { ...found, data: found.data.filter(fits) };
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
            <div class="chips row" ref={feedsRow}>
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
      <Show when={feed() !== "creators" && chosen().length}>
        <div class="chips">
          <For each={chosen()}>
            {(one) => (
              <button type="button" class="chip" aria-label={`Without ${one.title}`} onClick={() => change(one.drop)}>
                {one.title} <Icon name="close" />
              </button>
            )}
          </For>
        </div>
      </Show>
      <Show when={signedIn() || feed() === "trending"} fallback={<Closed />}>
        <Show when={feed() !== "creators"} fallback={<Creators />}>
          <Pages
            key={JSON.stringify([feed(), filter(), signedIn()])}
            load={load}
            class="grid spot"
            bone={<Bone />}
            empty="Nothing found. Try other words or fewer filters."
          >
            {(tone: Tone) => <Card tone={tone} open={() => open(tone.id)} />}
          </Pages>
        </Show>
      </Show>
      <p class="dim center credit" ref={top}>
        Tones by the creators of <Link to="https://www.tone3000.com">TONE3000</Link>
      </p>
    </>
  );
}

const Closed = () => (
  <Missing
    icon="lock"
    title="Sign in to see more"
    text="A free TONE3000 account lets you search all tones, keep favorites and get models and impulse responses for the pedal."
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
    <div class="chips row">
      <For each={creatorSorts}>
        {(sort) => (
          <button
            type="button"
            class="chip by"
            aria-pressed={sort === creatorSort()}
            onClick={() => setCreatorSort(sort)}
          >
            Most {sort}
          </button>
        )}
      </For>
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
