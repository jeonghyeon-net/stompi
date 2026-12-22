import { createMemo, createResource, createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { Name as Person, SignIn, short, Who } from "./account";
import { gears } from "./filters";
import { Icon } from "./icons";
import { farewell, layer } from "./layers";
import { standing } from "./look";
import { neuralAmpModeler, response, responseReverb } from "./names";
import { Narrow } from "./narrow";
import { without } from "./packs";
import { Chip, Failed, Link, Photo, Row } from "./parts";
import { showNamed } from "./search";
import { act } from "./state";
import {
  arriving,
  download,
  formats,
  glimpses,
  open,
  play,
  saved,
  setTrail,
  sort,
  trail,
  unplayable,
  waiting,
} from "./store";
import { favorite, getTone, type Model, models, type Name, same, signedIn, similar, type Tone } from "./tone3000";

const licenses: Record<string, string> = {
  t3k: "TONE3000 license",
  cco: "Creative Commons Zero",
  ...Object.fromEntries(
    ["by", "by-sa", "by-nc", "by-nc-sa", "by-nd", "by-nc-nd"].map((license) => [
      `cc-${license}`,
      `Creative Commons ${license.toUpperCase()} 4.0`,
    ]),
  ),
};
const terms = (license: string) =>
  license === "cco"
    ? "https://creativecommons.org/publicdomain/zero/1.0/"
    : license.startsWith("cc-")
      ? `https://creativecommons.org/licenses/${license.slice(3)}/4.0/`
      : "https://www.tone3000.com/terms";

const day = (date: string | null) => (date ? new Date(date).toLocaleDateString("en", { dateStyle: "medium" }) : "–");
/** What plays a tone, for those without a picture. */
const stand = ({ format, gear, title }: Tone) => ({
  kind: format === "ir" ? (gear === "space" ? responseReverb : response) : neuralAmpModeler,
  look: standing(gear, title),
});
/** An A2 file holds both of its sizes, one of A1 has one of many. */
const size = (tone: Tone, model: Model) =>
  model.architecture_version === "2"
    ? "A2 Lite and A2 Full"
    : [tone.format === "nam" ? sort(model.architecture_version ?? "") : formats[tone.format]?.title, model.size]
        .filter((other) => other && other !== "custom")
        .join(" ");
export function Card(properties: { tone: Tone; open: () => void; note?: string }) {
  const tone = () => properties.tone;
  return (
    <button type="button" class="card" onClick={properties.open}>
      <span class="shot">
        <Photo photo={tone().images?.[0]} {...stand(tone())} />
        <i class="badge">{gears[tone().gear] ?? tone().gear}</i>
      </span>
      <span class="text">
        <b class="short">{tone().title}</b>
        <small class="short who">
          <Person who={tone().user} />
        </small>
        <small class="counts">
          <Show when={!properties.note} fallback={properties.note}>
            <Icon name="download" /> {short(tone().downloads_count)} <Icon name="heart" />{" "}
            {short(tone().favorites_count)}
          </Show>
        </small>
      </span>
    </button>
  );
}

export const Bone = () => (
  <div class="card">
    <span class="shot bone" />
    <span class="text">
      <span class="bone" />
      <span class="bone" />
    </span>
  </div>
);

export function Detail(properties: { id: number }) {
  const [tone, { mutate, refetch }] = createResource(
    () => (signedIn() || !glimpses.has(properties.id)) && [properties.id, signedIn()],
    () => getTone(properties.id),
  );
  // what the list told is there at once, and also without an account
  const now = createMemo<Tone | undefined>(
    (last) => (tone.error ? undefined : tone()) ?? last ?? glimpses.get(properties.id),
  );
  const [past, setPast] = createSignal(false); // the title
  let bar!: HTMLElement;
  let whole!: HTMLElement;
  const back = () => setTrail(trail().slice(0, -1));
  layer(back, () => whole);
  farewell(() => whole);
  const like = async (now: Tone) => {
    const on = !now.is_favorite;
    mutate({ ...now, is_favorite: on, favorites_count: now.favorites_count + (on ? 1 : -1) });
    if (!(await act(() => favorite(now, on)))) mutate(now);
  };
  return (
    <section class="page over detail" ref={whole} role="dialog" aria-label={now()?.title ?? "Tone"} tabindex="-1">
      <header ref={bar} classList={{ past: past() }}>
        <button type="button" class="tool" aria-label="Back" onClick={back}>
          <Icon name="back" />
        </button>
        <span class="title short">{now()?.title}</span>
        <Show when={signedIn() && now()} keyed>
          {(now) => (
            <button
              type="button"
              class="tool heart"
              classList={{ lit: now.is_favorite }}
              aria-label="Like"
              aria-pressed={now.is_favorite}
              onClick={() => like(now)}
            >
              <Icon name="heart" />
            </button>
          )}
        </Show>
      </header>
      <main
        onScroll={({ currentTarget: page }) => {
          const title = page.querySelector("h1");
          setPast(!!title && title.offsetTop < page.scrollTop + bar.offsetHeight);
        }}
      >
        <Show when={now()} fallback={!tone.error && <Waiting />}>
          {(now) => <Whole tone={now()} />}
        </Show>
        <Show when={tone.error}>
          <Show when={signedIn()} fallback={<SignIn title="Sign in to TONE3000" />}>
            <Failed text={tone.error.message} again={refetch} />
          </Show>
        </Show>
      </main>
    </section>
  );
}

const Waiting = () => (
  <>
    <div class="gallery bone" />
    <div class="bone line" />
    <div class="bone line half" />
    <div class="bone block" />
    <div class="bone block" />
  </>
);

function Gallery(properties: { tone: Tone }) {
  const images = () => properties.tone.images ?? [];
  const [at, setAt] = createSignal(0);
  return (
    <div class="gallery">
      <div
        class="photos"
        onScroll={(event) => setAt(Math.round(event.currentTarget.scrollLeft / event.currentTarget.clientWidth))}
      >
        <For each={images()} fallback={<Photo {...stand(properties.tone)} />}>
          {(image) => <Photo photo={image} {...stand(properties.tone)} />}
        </For>
      </div>
      <Show when={images().length > 1}>
        <span class="at">
          {at() + 1} / {images().length}
        </span>
      </Show>
    </div>
  );
}

const Fact = (properties: { title: string; children: JSX.Element }) => (
  <Row title={<span class="dim">{properties.title}</span>} end={<span class="end">{properties.children}</span>} />
);

const Names = (properties: { title: string; of: Name[] | null; what: "makes" | "tags" }) => (
  <Show when={properties.of?.length}>
    <h3>{properties.title}</h3>
    <div class="chips">
      <For each={properties.of}>
        {(item) => <Chip choose={() => showNamed(properties.what, item.name)}>{item.name}</Chip>}
      </For>
    </div>
  </Show>
);

function Whole(properties: { tone: Tone }) {
  const tone = () => properties.tone;
  const [near, setNear] = createSignal<number>();
  const [alike] = createResource(
    () => signedIn() && near(),
    (id) =>
      similar({ model_id: id })
        .then((near) => near.data.filter((other) => other.tone.id !== tone().id))
        .catch(() => []),
  );
  const [whole, setWhole] = createSignal(false);
  const long = () => (tone().description?.length ?? 0) > 280;
  return (
    <>
      <Gallery tone={tone()} />
      <h1>{tone().title.replaceAll(" - ", "\u00a0- ")}</h1>
      <Who who={tone().user} line={`@${tone().user.username}`} />
      <dl class="numbers">
        <div>
          <dd>{gears[tone().gear] ?? tone().gear}</dd>
          <dt>Gear</dt>
        </div>
        <div>
          <dd>{short(tone().downloads_count)}</dd>
          <dt>Downloads</dt>
        </div>
        <div>
          <dd>{short(tone().favorites_count)}</dd>
          <dt>Likes</dt>
        </div>
      </dl>

      <Models tone={tone()} near={setNear} />

      <Show when={tone().description}>
        <h3>About</h3>
        <p class="description" classList={{ short: long() && !whole() }}>
          {tone().description}
        </p>
        <Show when={long() && !whole()}>
          <button type="button" class="link" onClick={() => setWhole(true)}>
            Read more
          </button>
        </Show>
      </Show>
      <Show when={tone().links?.length}>
        <div class="links">
          <For each={tone().links}>{(link) => <Link to={link} />}</For>
        </div>
      </Show>
      <Names title="Made with" of={tone().makes} what="makes" />
      <Names title="Tags" of={tone().tags} what="tags" />

      <Show when={!alike.loading && alike()?.length}>
        <h3>Sounds like this</h3>
        <div class="shelf">
          <For each={alike()}>
            {(near) => (
              <Card
                tone={near.tone}
                open={() => open(near.tone.id, near.tone)}
                note={`${Math.round(near.similarity * 100)}% alike · ${near.model.name}`}
              />
            )}
          </For>
        </div>
      </Show>

      <h3>Details</h3>
      <div class="box">
        <Fact title="License">
          <Link to={terms(tone().license)}>{licenses[tone().license] ?? tone().license}</Link>
        </Fact>
        <Fact title="Published">{day(tone().published_at)}</Fact>
        <Fact title="Changed">{day(tone().updated_at)}</Fact>
        <Fact title="Page">
          <Link to={tone().url}>Open on TONE3000</Link>
        </Fact>
      </div>
    </>
  );
}

/** The files of a tone. near gets one that others can be compared with. */
function Models(properties: { tone: Tone; near: (id?: number) => void }) {
  const tone = () => properties.tone;
  const [list, { refetch }] = createResource(
    () => signedIn() && tone().id,
    async () => {
      const all = await models(tone());
      properties.near(all.find((model) => model.architecture_version === "2")?.id);
      return all;
    },
  );
  const all = () => (list.error ? [] : (list() ?? []));
  const [version, setVersion] = createSignal<string>();
  const versions = () => [...new Set(all().map((model) => model.architecture_version ?? ""))];
  const chosen = () => version() ?? versions()[0];
  const shown = () => all().filter((model) => (model.architecture_version ?? "") === chosen());
  const [getting, setGetting] = createSignal<{ at: number; of: number }>();
  onCleanup(() => setGetting());
  const get = async (wanted: Model[]) => {
    for (const [index, model] of wanted.entries()) {
      if (index && !getting()) return;
      setGetting({ at: index + 1, of: wanted.length });
      if (!(await download(tone(), model, false))) break;
    }
    setGetting();
  };
  const All = (all: { of: Model[] }) => {
    const missing = () => all.of.filter((model) => !saved(model.id));
    return (
      <Show
        when={getting()}
        fallback={
          <Show when={missing().length > 1 && formats[tone().format]?.folder}>
            <button type="button" class="wide" disabled={arriving().length > 0} onClick={() => get(missing())}>
              <Icon name="download" /> Save {missing().length === all.of.length ? "all" : "the other"}{" "}
              {missing().length}
            </button>
          </Show>
        }
      >
        {(now) => (
          <button type="button" class="wide" onClick={() => setGetting()}>
            Saving {now().at} of {now().of}. Stop
          </button>
        )}
      </Show>
    );
  };
  return (
    <>
      <div class="between">
        <h3>
          {tone().format === "ir" ? "Impulse responses" : "Models"}{" "}
          <span class="dim">{shown().length || tone().models_count}</span>
        </h3>
        <Show when={versions().length > 1}>
          <div class="chips">
            <For each={versions()}>
              {(architecture) => (
                <Chip on={architecture === chosen()} choose={() => setVersion(architecture)}>
                  {sort(architecture)}
                </Chip>
              )}
            </For>
          </div>
        </Show>
      </div>
      <Show when={versions().includes("1") && versions().includes("2")}>
        <p class="dim">A2 is the newer kind of model, A1 the one before. The pedal plays both.</p>
      </Show>
      <Show when={!formats[tone().format]?.folder}>
        <p class="dim">{unplayable(tone())}</p>
      </Show>
      <Show when={signedIn()} fallback={<SignIn title="Sign in to get it" />}>
        <Show when={!list.error} fallback={<Failed text={list.error.message} again={refetch} />}>
          <Show when={!list.loading} fallback={<div class="bone block" />}>
            <Show when={chosen() || "any"} keyed>
              <Narrow
                of={shown()}
                name={(model) => without(tone().title, model.name)}
                title={tone().format === "ir" ? "responses" : "models"}
                foot={(narrowed) => <All of={narrowed} />}
              >
                {(model) => <One tone={tone()} model={model} />}
              </Narrow>
            </Show>
          </Show>
        </Show>
      </Show>
    </>
  );
}

function One(properties: { tone: Tone; model: Model }) {
  const model = () => properties.model;
  const file = createMemo(() => saved(model().id));
  const busy = () => arriving().includes(model().id);
  const [asked, setAsked] = createSignal(false);
  const [others] = createResource(
    () => asked() && model().content_hash,
    (hash) =>
      same(hash)
        .then((page) => page.data.filter((other) => other.tone_id !== model().tone_id))
        .catch(() => []),
  );
  const get = () => {
    const known = file();
    if (known) play(known);
    else download(properties.tone, model());
  };
  const facts = () => (asked() ? Object.entries({ model: model().id, ...model().metadata }) : []);
  return (
    <div class="model">
      <Row
        title={without(properties.tone.title, model().name)}
        lines={[
          size(properties.tone, model()),
          ...facts().map(([key, value]) => `${key.replaceAll("_", " ")}: ${value ?? "–"}`),
        ]}
        open={() => setAsked(!asked())}
      >
        <Show when={!busy()} fallback={<span class="tool spinner" role="status" aria-label="Saving" />}>
          <Show
            when={waiting() || !file()}
            fallback={
              <span class="tool kept" role="note" aria-label="On the pedal">
                <Icon name="check" />
              </span>
            }
          >
            <button
              type="button"
              class="tool get"
              classList={{ ready: !!waiting() }}
              disabled={!formats[properties.tone.format]?.folder}
              aria-label={`${waiting() ? "Play" : "Save"} ${model().name}`}
              onClick={get}
            >
              <Icon name={waiting() ? "play" : "download"} />
            </button>
          </Show>
        </Show>
      </Row>
      <For each={asked() && others()}>
        {(other) => (
          <button type="button" class="link" onClick={() => open(other.tone_id)}>
            The same sound is also in tone {other.tone_id}
          </button>
        )}
      </For>
    </div>
  );
}
