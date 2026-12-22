import { batch, createEffect, createResource, createSignal, For, type JSX, on, onCleanup, Show } from "solid-js";
import { Saved } from "./library";
import { Match } from "./match";
import { ask, Chips, Icon, Link, Picture, Sheet, Switch } from "./parts";
import { act, say, wifiState } from "./state";
import { formats, opened, setOpened, setStore, setWaiting, store, waiting } from "./store";
import { Detail, gears, Row } from "./tone";
import {
  type Code,
  type Creator,
  creators,
  latest,
  me,
  mine,
  names,
  type Page,
  type Search,
  search,
  signedIn,
  signIn,
  signOut,
  type Tone,
  trending,
} from "./tone3000";

const nothing: Search = {
  query: "",
  sort: "",
  format: "",
  architecture: "",
  gears: [],
  sizes: [],
  makes: [],
  tags: [],
  creators: [],
  calibrated: false,
  verified: false,
};
const feeds: Record<string, string> = {
  trending: "Trending",
  latest: "New",
  search: "All",
  favorited: "Favorites",
  downloaded: "Downloaded",
  created: "Mine",
  creators: "Creators",
};
const sorts: Record<string, string> = {
  "": "Best match",
  trending: "Trending",
  "downloads-all-time": "Most downloads",
  newest: "Newest",
  oldest: "Oldest",
};
const creatorSorts: Record<string, string> = {
  downloads: "Downloads",
  favorites: "Favorites",
  tones: "Tones",
  models: "Models",
};

const [feed, setFeed] = createSignal("trending");
const [filter, setFilter] = createSignal(nothing);
const [creator, setCreator] = createSignal<Creator>();
const [creatorSort, setCreatorSort] = createSignal("downloads");
const [filtering, setFiltering] = createSignal(false);
const [signing, setSigning] = createSignal(false);
const [matching, setMatching] = createSignal(false);
const [account, setAccount] = createSignal(false);

const change = (next: Partial<Search>) =>
  batch(() => {
    setFilter({ ...filter(), ...next });
    if (["trending", "latest", "creators"].includes(feed())) setFeed("search");
  });

/** What is looked for, narrowed to what the waiting block can play. */
const wanted = () => {
  const block = waiting();
  return block ? { ...filter(), format: formats[block.folder] ?? "" } : filter();
};
const count = () => {
  const f = filter();
  return (
    [f.sort, waiting() ? "" : f.format, f.architecture, f.calibrated, f.verified].filter(Boolean).length +
    f.gears.length +
    f.sizes.length +
    f.makes.length +
    f.tags.length
  );
};

export function showCreator(who: Creator) {
  batch(() => {
    setOpened();
    setCreator(who);
    setFilter({ ...nothing, creators: [who.username], sort: "downloads-all-time" });
    setFeed("search");
  });
}

/** A list that gets its next page when its end comes into sight. */
function Pages<T>(props: {
  key: unknown;
  load: (page: number) => Promise<{ data: T[] } & Partial<Page<T>>>;
  children: (item: T) => JSX.Element;
  empty: string;
}) {
  const [items, setItems] = createSignal<T[]>([]);
  const [state, setState] = createSignal<"busy" | "more" | "end" | "failed">("busy");
  const [problem, setProblem] = createSignal("");
  let next = 1;
  let turn = 0;
  const load = async () => {
    const mine = turn;
    setState("busy");
    try {
      const page = await props.load(next);
      if (mine !== turn) return;
      setItems([...items(), ...page.data]);
      setState(next < (page.total_pages ?? 1) ? "more" : "end");
      next++;
    } catch (e) {
      if (mine !== turn) return;
      setProblem((e as Error).message);
      setState("failed");
    }
  };
  createEffect(
    on(
      () => props.key,
      () => {
        turn++;
        next = 1;
        setItems([]);
        load();
      },
    ),
  );
  const seen = new IntersectionObserver((e) => e.some((x) => x.isIntersecting) && state() === "more" && load(), {
    rootMargin: "600px",
  });
  onCleanup(() => seen.disconnect());
  return (
    <>
      <div class="list">
        <For each={items()}>{props.children}</For>
      </div>
      <Show when={state() === "busy"}>
        <div class="spinner" />
      </Show>
      <Show when={state() === "end" && !items().length}>
        <p class="dim center">{props.empty}</p>
      </Show>
      <Show when={state() === "failed"}>
        <p class="dim center">{problem()}</p>
        <button type="button" class="pill middle" onClick={load}>
          Try again
        </button>
      </Show>
      <Show when={state() === "more"}>
        <div ref={(end) => seen.observe(end)} />
      </Show>
    </>
  );
}

export function Tones() {
  wifiState.hold();
  return (
    <Show when={!opened()} fallback={<Detail id={opened() ?? 0} close={() => setOpened()} creator={showCreator} />}>
      <header>
        <div class="segments">
          <button type="button" classList={{ chosen: store() }} onClick={() => setStore(true)}>
            TONE3000
          </button>
          <button type="button" classList={{ chosen: !store() }} onClick={() => setStore(false)}>
            On the pedal
          </button>
        </div>
        <button
          type="button"
          class="tool"
          aria-label="Account"
          onClick={() => (signedIn() ? setAccount(true) : setSigning(true))}
        >
          <Show when={signedIn()} fallback={<Icon name="person" />}>
            <Me />
          </Show>
        </button>
      </header>
      <main>
        <Show when={waiting()}>
          <div class="note-bar">
            Choose {waiting()?.folder === "impulses" ? "an impulse response" : "a model"} for the block.
            <button type="button" onClick={() => setWaiting()}>
              Cancel
            </button>
          </div>
        </Show>
        <Show when={store()} fallback={<Saved />}>
          <Browse />
        </Show>
      </main>
      <Show when={filtering()}>
        <Filters />
      </Show>
      <Show when={signing()}>
        <SignIn />
      </Show>
      <Show when={account()}>
        <Account />
      </Show>
      <Show when={matching()}>
        <Match close={() => setMatching(false)} />
      </Show>
    </Show>
  );
}

function Me() {
  const [user] = createResource(signedIn, () => me().catch(() => undefined));
  return <Picture class="avatar" of={user()?.avatar_url} icon="person" />;
}

function Browse() {
  let timer = 0;
  onCleanup(() => clearTimeout(timer));
  const type = (query: string) => {
    clearTimeout(timer);
    timer = setTimeout(() => (feed() === "creators" ? setFilter({ ...filter(), query }) : change({ query })), 500);
  };
  const open = (name: string) =>
    batch(() => {
      if (creator()) setFilter(nothing);
      setCreator();
      setFeed(name);
    });
  const needs = () => !signedIn() && feed() !== "trending";
  const load = (page: number) => {
    const w = wanted();
    if (feed() === "trending") return trending(w.gears[0] ?? "");
    if (feed() === "latest") return latest();
    if (feed() === "search") return search(w, page);
    return mine(feed() as "created", w.gears[0] ?? "", w.query, page);
  };
  const fits = (t: Tone) => !wanted().format || t.format === wanted().format;
  return (
    <>
      <div class="search">
        <Icon name="search" />
        <input
          type="search"
          placeholder={feed() === "creators" ? "Search creators" : "Search amps, pedals, cabinets"}
          value={filter().query}
          onInput={(e) => type(e.currentTarget.value)}
        />
        <button type="button" class="tool" aria-label="Filters" onClick={() => setFiltering(true)}>
          <Icon name="utility" />
          <Show when={count()}>
            <b class="count">{count()}</b>
          </Show>
        </button>
      </div>
      <div class="scroller">
        <For each={Object.entries(feeds)}>
          {([name, title]) => (
            <button type="button" class="pill" aria-pressed={feed() === name} onClick={() => open(name)}>
              {title}
            </button>
          )}
        </For>
        <button type="button" class="pill" onClick={() => (signedIn() ? setMatching(true) : setSigning(true))}>
          <Icon name="wave" /> Match a recording
        </button>
      </div>
      <Show when={creator()}>{(who) => <About who={who()} />}</Show>
      <Show
        when={!needs()}
        fallback={
          <div class="missing">
            <Icon name="person" />
            <h2>Sign in to TONE3000</h2>
            <p class="dim">
              Searching, saving and playing its models and impulse responses needs a free account. Trending tones show
              without one.
            </p>
            <button type="button" class="wide accent" onClick={() => setSigning(true)}>
              Sign in
            </button>
          </div>
        }
      >
        <Show
          when={feed() !== "creators"}
          fallback={
            <>
              <Chips
                choices={Object.values(creatorSorts)}
                chosen={Object.keys(creatorSorts).indexOf(creatorSort())}
                choose={(i) => setCreatorSort(Object.keys(creatorSorts)[i])}
              />
              <Pages
                key={`${filter().query} ${creatorSort()} ${signedIn()}`}
                load={(page) => creators(filter().query, creatorSort(), page)}
                empty="Nobody has that name."
              >
                {(who: Creator) => (
                  <button type="button" class="tone" onClick={() => showCreator(who)}>
                    <Picture class="avatar" of={who.avatar_url} icon="person" />
                    <span class="text">
                      <b>
                        {who.display_name || who.username} <Verified who={who} />
                      </b>
                      <small>
                        {who.tones_count} tones · {short(who.downloads_count)} downloads
                      </small>
                    </span>
                  </button>
                )}
              </Pages>
            </>
          }
        >
          <Pages
            key={JSON.stringify([feed(), wanted(), signedIn()])}
            load={async (page) => {
              const found = await load(page);
              return { ...found, data: found.data.filter(fits) };
            }}
            empty="Nothing found. Try other words or fewer filters."
          >
            {(t: Tone) => <Row tone={t} open={() => setOpened(t.id)} />}
          </Pages>
        </Show>
      </Show>
      <p class="dim center small">
        Tones by the creators of <Link to="https://www.tone3000.com">TONE3000</Link>
      </p>
    </>
  );
}

const short = (n = 0) => Intl.NumberFormat("en", { notation: "compact" }).format(n);
const Verified = (props: { who: Creator }) => (
  <Show when={props.who.is_verified}>
    <Icon name="verified" />
  </Show>
);

const About = (props: { who: Creator }) => (
  <div class="about">
    <Picture class="avatar big" of={props.who.avatar_url} icon="person" />
    <div>
      <b>
        {props.who.display_name || props.who.username} <Verified who={props.who} />
      </b>
      <Show when={props.who.tones_count}>
        <small class="dim">
          {props.who.tones_count} tones · {props.who.models_count} models · {short(props.who.downloads_count)} downloads
          · {short(props.who.favorites_count)} favorites
        </small>
      </Show>
      <Show when={props.who.bio}>
        <p>{props.who.bio}</p>
      </Show>
      <For each={[props.who.url, ...(props.who.links ?? [])]}>{(link) => <Link to={link} />}</For>
    </div>
  </div>
);

const toggle = (list: string[], item: string) =>
  list.includes(item) ? list.filter((x) => x !== item) : [...list, item];

function Filters() {
  const [words, setWords] = createSignal("");
  const f = filter;
  const One = (props: { title: string; of: [string, string][]; key: "sort" | "format" | "architecture" }) => (
    <section>
      <h3>{props.title}</h3>
      <Chips
        choices={props.of.map(([, title]) => title)}
        chosen={props.of.findIndex(([name]) => name === f()[props.key])}
        choose={(i) => change({ [props.key]: props.of[i][0] })}
      />
    </section>
  );
  const Names = (props: { title: string; what: "makes" | "tags" }) => {
    const [found] = createResource(
      () => signedIn() && ([props.what, words()] as const),
      ([what, query]) =>
        names(what, query)
          .then((page) => page.data)
          .catch(() => []),
    );
    const all = () => [...new Set([...f()[props.what], ...(found.latest ?? []).slice(0, 14).map((n) => n.name)])];
    return (
      <section>
        <h3>{props.title}</h3>
        <div class="chips">
          <For each={all()}>
            {(name) => (
              <button
                type="button"
                classList={{ chosen: f()[props.what].includes(name) }}
                onClick={() => change({ [props.what]: toggle(f()[props.what], name) })}
              >
                {name}
              </button>
            )}
          </For>
        </div>
      </section>
    );
  };
  let timer = 0;
  return (
    <Sheet title="Filters" close={() => setFiltering(false)} full>
      <One title="Sort by" of={Object.entries(sorts)} key="sort" />
      <Show when={!waiting()}>
        <One
          title="Kind of file"
          of={[
            ["", "All"],
            ["nam", "NAM model"],
            ["ir", "Impulse response"],
          ]}
          key="format"
        />
      </Show>
      <section>
        <h3>Gear</h3>
        <div class="chips">
          <For each={Object.entries(gears)}>
            {([name, title]) => (
              <button
                type="button"
                classList={{ chosen: f().gears.includes(name) }}
                onClick={() => change({ gears: toggle(f().gears, name) })}
              >
                {title}
              </button>
            )}
          </For>
        </div>
      </section>
      <One
        title="NAM architecture"
        of={[
          ["", "Any"],
          ["2", "A2"],
          ["1", "A1"],
          ["custom", "Custom"],
        ]}
        key="architecture"
      />
      <section>
        <h3>Size of A1 models</h3>
        <div class="chips">
          <For each={["standard", "lite", "feather", "nano", "custom"]}>
            {(size) => (
              <button
                type="button"
                classList={{ chosen: f().sizes.includes(size) }}
                onClick={() => change({ sizes: toggle(f().sizes, size) })}
              >
                {size}
              </button>
            )}
          </For>
        </div>
      </section>
      <div class="box">
        <div class="item">
          <span>Calibrated models only</span>
          <Switch on={f().calibrated} title="Calibrated" set={(calibrated) => change({ calibrated })} />
        </div>
        <div class="item">
          <span>Verified creators only</span>
          <Switch on={f().verified} title="Verified" set={(verified) => change({ verified })} />
        </div>
      </div>
      <input
        type="search"
        placeholder="Find makes and tags"
        onInput={(e) => {
          const text = e.currentTarget.value;
          clearTimeout(timer);
          timer = setTimeout(() => setWords(text), 400);
        }}
      />
      <Names title="Makes" what="makes" />
      <Names title="Tags" what="tags" />
      <div class="foot">
        <button
          type="button"
          class="wide"
          onClick={() => setFilter({ ...nothing, query: f().query, creators: f().creators })}
        >
          Clear
        </button>
        <button type="button" class="wide accent" onClick={() => setFiltering(false)}>
          Show tones
        </button>
      </div>
    </Sheet>
  );
}

function SignIn() {
  const [code, setCode] = createSignal<Code>();
  const stop = new AbortController();
  onCleanup(() => stop.abort());
  signIn(setCode, stop.signal).then(
    () => !stop.signal.aborted && setSigning(false),
    (e: Error) => {
      if (stop.signal.aborted) return;
      say(e.message);
      setSigning(false);
    },
  );
  return (
    <Sheet title="Sign in to TONE3000" close={() => setSigning(false)}>
      <Show when={code()} fallback={<div class="spinner" />}>
        {(c) => (
          <>
            <p class="dim">Open TONE3000 in the browser, check that it shows this code, and come back.</p>
            <div class="code">{c().user_code}</div>
            <a class="wide accent" href={c().address} target="_blank" rel="noreferrer">
              Open the browser
            </a>
            <p class="dim center">Waiting for TONE3000…</p>
          </>
        )}
      </Show>
    </Sheet>
  );
}

function Account() {
  const [user] = createResource(() => me().catch(() => undefined));
  return (
    <Sheet title="TONE3000" close={() => setAccount(false)}>
      <Show when={user()}>{(who) => <About who={who()} />}</Show>
      <button
        type="button"
        class="wide danger"
        onClick={() => {
          setAccount(false);
          ask("Sign out of TONE3000?", [{ label: "Sign out", danger: true, run: () => act(async () => signOut()) }]);
        }}
      >
        Sign out
      </button>
    </Sheet>
  );
}
