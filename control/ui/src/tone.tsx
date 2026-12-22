import { createMemo, createResource, createSignal, For, type JSX, Show } from "solid-js";
import { called, setSigning, short, Verified } from "./account";
import { gears } from "./filters";
import { Icon, Link, layer, Picture } from "./parts";
import { showCreator, showNamed } from "./search";
import { act } from "./state";
import { arriving, download, formats, open, saved, setTrail, sort, trail, unplayable, use, waiting } from "./store";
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
const sorts = (tone: Tone) =>
  tone.format === "nam"
    ? [tone.a2_models_count && "A2", tone.a1_models_count && "A1", tone.custom_models_count && "Custom"].filter(Boolean)
    : [formats[tone.format]?.title ?? tone.format];
/** An A2 file holds both of its sizes, one of A1 has one of many. */
const size = (tone: Tone, model: Model) =>
  model.architecture_version === "2"
    ? "A2 Lite and A2 Full"
    : [tone.format === "nam" ? sort(model.architecture_version ?? "") : formats[tone.format]?.title, model.size]
        .filter((other) => other && other !== "custom")
        .join(" ");
/** Its name without the one of the tone, which stands above it. */
const own = (tone: Tone, model: Model) => {
  const rest = model.name.startsWith(tone.title) ? model.name.slice(tone.title.length).replace(/^[\s–—:|_-]+/, "") : "";
  return rest || model.name;
};

export function Card(properties: { tone: Tone; open: () => void; note?: string }) {
  const tone = () => properties.tone;
  return (
    <button type="button" class="card" onClick={properties.open}>
      <span class="shot">
        <Picture class="photo" of={tone().images?.[0]} icon={tone().format === "ir" ? "cabinet" : "amplifier"} />
        <span class="badges">
          <For each={sorts(tone())}>{(title) => <i>{title}</i>}</For>
          <i>{gears[tone().gear] ?? tone().gear}</i>
        </span>
      </span>
      <span class="text">
        <b>{tone().title}</b>
        <small class="who">
          {called(tone().user)} <Verified who={tone().user} />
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
  const [tone, { mutate }] = createResource(() => properties.id, getTone);
  const [past, setPast] = createSignal(false); // the photo
  const back = () => setTrail(trail().slice(0, -1));
  layer(back);
  const like = async (now: Tone) => {
    const on = !now.is_favorite;
    mutate({ ...now, is_favorite: on, favorites_count: now.favorites_count + (on ? 1 : -1) });
    if (!(await act(() => favorite(now, on)))) mutate(now);
  };
  return (
    <section class="page over detail">
      <header classList={{ past: past() }}>
        <button type="button" class="tool" aria-label="Back" onClick={back}>
          <Icon name="back" />
        </button>
        <span class="title">{tone.error ? "" : tone()?.title}</span>
        <Show when={!tone.error && tone()}>
          {(now) => (
            <button
              type="button"
              class="tool"
              classList={{ lit: now().is_favorite }}
              aria-label="Favorite"
              aria-pressed={now().is_favorite}
              onClick={() => like(now())}
            >
              <Icon name="heart" />
            </button>
          )}
        </Show>
      </header>
      <main onScroll={(event) => setPast(event.currentTarget.scrollTop > event.currentTarget.clientWidth * 0.7)}>
        <Show when={!tone.error} fallback={<p class="missing dim">{tone.error.message}</p>}>
          <Show when={tone()} fallback={<Waiting />}>
            {(now) => <Whole tone={now()} />}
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
    <div class="bone row" />
    <div class="bone row" />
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
        <For
          each={images()}
          fallback={<Picture class="photo" icon={properties.tone.format === "ir" ? "cabinet" : "amplifier"} />}
        >
          {(image) => <Picture class="photo" of={image} icon="amplifier" />}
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
  <div class="item">
    <span class="dim">{properties.title}</span>
    <span>{properties.children}</span>
  </div>
);

const Names = (properties: { title: string; of: Name[] | null; what: "makes" | "tags" }) => (
  <Show when={properties.of?.length}>
    <h3>{properties.title}</h3>
    <div class="chips">
      <For each={properties.of}>
        {(item) => (
          <button type="button" class="chip" onClick={() => showNamed(properties.what, item.name)}>
            {item.name}
          </button>
        )}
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
      <h1>{tone().title}</h1>
      <button type="button" class="row" onClick={() => showCreator(tone().user)}>
        <Picture class="avatar" of={tone().user.avatar_url} icon="person" />
        <span class="text">
          <b class="who">
            {called(tone().user)} <Verified who={tone().user} />
          </b>
          <small>@{tone().user.username}</small>
        </span>
        <Icon name="next" />
      </button>
      <dl class="facts">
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
          <dt>Favorites</dt>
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
                open={() => open(near.tone.id)}
                note={`${Math.round(near.similarity * 100)} % alike · ${near.model.name}`}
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
  const [list] = createResource(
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
  const missing = () => shown().filter((model) => !saved(model.id));
  const get = async () => {
    for (const model of missing()) await download(tone(), model, false);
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
                <button
                  type="button"
                  class="chip"
                  aria-pressed={architecture === chosen()}
                  onClick={() => setVersion(architecture)}
                >
                  {sort(architecture)}
                </button>
              )}
            </For>
          </div>
        </Show>
      </div>
      <Show when={!formats[tone().format]?.folder}>
        <p class="dim">{unplayable(tone())}</p>
      </Show>
      <Show when={signedIn()} fallback={<SignInFirst />}>
        <Show when={list.error}>
          <p class="dim">{list.error.message}</p>
        </Show>
        <Show when={list.loading}>
          <div class="bone row" />
        </Show>
        <div class="box">
          <For each={shown()}>{(model) => <One tone={tone()} model={model} />}</For>
        </div>
        <Show when={missing().length > 1 && formats[tone().format]?.folder}>
          <button type="button" class="wide" disabled={arriving().length > 0} onClick={get}>
            <Icon name="download" /> Save all {missing().length} to the pedal
          </button>
        </Show>
      </Show>
    </>
  );
}

const SignInFirst = () => (
  <button type="button" class="wide strong" onClick={() => setSigning(true)}>
    Sign in to get them
  </button>
);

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
  const go = () => {
    const known = file();
    if (known) use(known);
    else download(properties.tone, model());
  };
  return (
    <div class="model">
      <button type="button" class="text" aria-expanded={asked()} onClick={() => setAsked(!asked())}>
        <b>{own(properties.tone, model())}</b>
        <small>{size(properties.tone, model())}</small>
        <Show when={asked()}>
          <For each={[["Model", model().id], ...Object.entries(model().metadata ?? {})]}>
            {([key, value]) => (
              <small>
                {String(key).replaceAll("_", " ")}: {String(value ?? "–")}
              </small>
            )}
          </For>
        </Show>
      </button>
      <Show when={!busy()} fallback={<div class="spinner" role="status" aria-label="Saving" />}>
        <button
          type="button"
          class="tool get"
          disabled={!formats[properties.tone.format]?.folder}
          classList={{ ready: !!file() || !!waiting() }}
          aria-label={`${file() || waiting() ? "Play" : "Save"} ${model().name}`}
          onClick={go}
        >
          <Icon name={file() || waiting() ? "play" : "download"} />
        </button>
      </Show>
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
