import { createEffect, createMemo, createResource, createSignal, For, type JSX, on, onCleanup, Show } from "solid-js";
import { Name as Person, SignIn, short, Who } from "./account";
import { prefer } from "./favorites";
import { gears } from "./filters";
import { Icon } from "./icons";
import { bound, PageOver } from "./layers";
import { standing } from "./look";
import { neuralAmpModeler, response, responseReverb } from "./names";
import { Narrow } from "./narrow";
import { packs, without } from "./packs";
import { Chip, Failed, Link, Missing, Numbers, Photo, Row } from "./parts";
import { reason } from "./problems";
import { showNamed } from "./search";
import { act, say } from "./state";
import {
  again,
  arriving,
  back,
  download,
  formats,
  glimpses,
  open,
  outdated,
  saved,
  sort,
  trail,
  unplayable,
  use,
  waiting,
} from "./store";
import {
  favorite,
  getTone,
  lost,
  type Model,
  models,
  type Name,
  type Similar,
  same,
  signedIn,
  silence,
  similar,
  type Tone,
} from "./tone3000";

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

/** What a tap on a tone does while a place on the board waits for one. */
export const Use = (properties: { busy?: boolean }) => (
  <span class="use" classList={{ busy: properties.busy }} role={properties.busy ? "status" : undefined}>
    {properties.busy ? (waiting() ? "Loading…" : "Saving…") : waiting()?.replace === undefined ? "Add" : "Replace"}
  </span>
);

/** How much something sounds like what was asked for, and which model of its tone that is. */
export const alike = (share: number, title: string, name: string) =>
  [`${Math.round(share * 100)}% alike`, without(title, name)].filter((part) => part !== title).join(" · ");
/** A tone that has a model like the one that was asked for. */
export const Near = (properties: { of: Similar; open: () => void }) => {
  const { tone, model, similarity } = properties.of;
  return <Card tone={tone} open={properties.open} note={alike(similarity, tone.title, model.name)} />;
};

export function Card(properties: { tone: Tone; open: () => void; note?: string; current?: boolean }) {
  const tone = () => properties.tone;
  return (
    <button type="button" class="card" aria-current={properties.current} onClick={properties.open}>
      <span class="shot">
        <Photo photo={tone().images?.[0]} {...stand(tone())} />
        <i class="badge">
          {gears[tone().gear] ?? tone().gear}
          <Show when={tone().is_public === false}> · Private</Show>
        </i>
      </span>
      <span class="text">
        <b class="short">{bound(tone().title)}</b>
        <small class="short who">
          <Person who={tone().user} />
        </small>
        <small class="counts" classList={{ short: !!properties.note }}>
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

/** Asks again for what is missing, as soon as TONE3000 answers. */
const later = (missing: () => unknown, again: () => unknown) =>
  createEffect(on(silence, (now) => !now && missing() && again(), { defer: true }));

export function Detail(properties: { id: number }) {
  const [tone, { mutate, refetch }] = createResource(
    () => (signedIn() || !glimpses.has(properties.id)) && [properties.id, signedIn()],
    () => getTone(properties.id),
  );
  // what the list told is there at once, and also without an account
  const now = createMemo<Tone | undefined>(
    (last) => (tone.error ? undefined : tone()) ?? last ?? glimpses.get(properties.id),
  );
  later(() => tone.error, refetch);
  /** What people like there is among the favorites here, as far as the pedal has it. */
  const like = async (now: Tone) => {
    const on = !now.is_favorite;
    mutate({ ...now, is_favorite: on, favorites_count: now.favorites_count + (on ? 1 : -1) });
    if (!(await act(() => favorite(now, on)))) return mutate(now);
    const mine = packs().find((pack) => pack.source?.tone === now.id);
    if (on && mine) prefer(mine.key);
    if (on) say(`You like it on TONE3000: it is under Liked${mine ? ", and in Favorites" : ""}.`);
  };
  return (
    <PageOver
      class="detail"
      title={now()?.title ?? "Tone"}
      back={back}
      last={trail().length < 2}
      end={
        <Show when={signedIn() && now()} keyed>
          {(now) => (
            <button
              type="button"
              class="tool heart"
              classList={{ lit: now.is_favorite }}
              aria-label="Like on TONE3000"
              aria-pressed={now.is_favorite}
              onClick={() => like(now)}
            >
              <Icon name="heart" />
            </button>
          )}
        </Show>
      }
    >
      <Show when={now()} fallback={!tone.error && <Waiting />}>
        {(now) => <Whole tone={now()} again={() => tone.error && refetch()} />}
      </Show>
      <Show when={tone.error && !now()}>
        <Show
          when={signedIn() || silence()}
          fallback={
            <Missing icon="tones" text="More about this tone is on TONE3000, for those who have an account there.">
              <SignIn title="Sign in to TONE3000" />
            </Missing>
          }
        >
          <Failed text={reason(tone.error, lost)} again={refetch} />
        </Show>
      </Show>
    </PageOver>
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

/** All of a tone. again asks for what is missing of it. */
function Whole(properties: { tone: Tone; again: () => void }) {
  const tone = () => properties.tone;
  const [all, setAll] = createSignal<Model[]>([]);
  const [alike] = createResource(
    () => all().find((model) => model.architecture_version === "2")?.id,
    (id) =>
      similar({ model_id: id })
        .then((near) => near.data.filter((other) => other.tone.id !== tone().id))
        .catch(() => []),
  );
  const [whole, setWhole] = createSignal(false);
  const description = () =>
    tone()
      .description?.trim()
      // without the signs of a text that was written for another page
      .replace(/([*_=#~-])\1+/g, "")
      .replace(/^[ \t]*[#>*•-][ \t]+/gm, "")
      .replace(/(?<![\p{L}\p{N}])([*_])(\S(?:[^\n]*?\S)?)\1(?![\p{L}\p{N}])/gu, "$2")
      .replace(/\s*\n\s*\n\s*/g, "\n\n")
      .trim();
  const long = () => (description()?.length ?? 0) > 280;
  const [others] = createResource(
    () => all()[0]?.content_hash,
    async (hash) => {
      const { data } = await same(hash);
      const ids = [...new Set(data.map((other) => other.tone_id))].filter((id) => id !== tone().id);
      return Promise.all(ids.slice(0, 3).map(getTone)).catch(() => []);
    },
  );
  /** What is known of its models, as far as it is the same for all of them. */
  const facts = () =>
    Object.entries(all()[0]?.metadata ?? {}).filter(
      ([key, value]) => value !== null && value !== "" && all().every((model) => model.metadata?.[key] === value),
    );
  return (
    <>
      <Gallery tone={tone()} />
      <h1 class="headline">{bound(tone().title)}</h1>
      <Who who={tone().user} line={`@${tone().user.username}`} />
      <Numbers
        of={[
          ["Gear", gears[tone().gear] ?? tone().gear],
          ["Downloads", short(tone().downloads_count)],
          ["Likes", short(tone().favorites_count)],
        ]}
      />

      <Models tone={tone()} found={setAll} again={() => properties.again()} />

      <Show when={description()}>
        <h3>About</h3>
        <p class="description" classList={{ short: long() && !whole() }}>
          {description()}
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
          <For each={alike()}>{(near) => <Near of={near} open={() => open(near.tone.id, near.tone)} />}</For>
        </div>
      </Show>

      <h3>Details</h3>
      <div class="box">
        <Fact title="License">
          <Link to={terms(tone().license)}>{licenses[tone().license] ?? tone().license}</Link>
        </Fact>
        <Fact title="Kind of file">{formats[tone().format]?.title ?? tone().format}</Fact>
        <Show when={tone().is_public === false}>
          <Fact title="Who sees it">Only its creator, and who has its link</Fact>
        </Show>
        <Fact title="Published">{day(tone().published_at)}</Fact>
        <Fact title="Changed">{day(tone().updated_at)}</Fact>
        <For each={facts()}>
          {([key, value]) => (
            <Fact title={key.replaceAll("_", " ").replace(/^./, (first) => first.toUpperCase())}>{String(value)}</Fact>
          )}
        </For>
        <For each={!others.error && others()}>
          {(other) => (
            <Fact title="The same sound">
              <button type="button" class="link" onClick={() => open(other.id, other)}>
                {bound(other.title)}
              </button>
            </Fact>
          )}
        </For>
        <Fact title="Page">
          <Link to={tone().url}>Open on TONE3000</Link>
        </Fact>
      </div>
    </>
  );
}

/** The files of a tone. found gets them. */
function Models(properties: { tone: Tone; found: (all: Model[]) => void; again: () => void }) {
  const tone = () => properties.tone;
  const [list, { refetch }] = createResource(
    () => signedIn() && tone().id,
    async () => {
      const all = await models(tone());
      properties.found(all);
      return all;
    },
  );
  later(() => list.error, refetch);
  const all = () => (list.error ? [] : (list() ?? []));
  const [version, setVersion] = createSignal<string>();
  const versions = () => [...new Set(all().map((model) => model.architecture_version ?? ""))];
  const chosen = () => version() ?? versions()[0];
  const shown = () => all().filter((model) => (model.architecture_version ?? "") === chosen());
  /** What each of them is, when that is the same: to say it once is enough. */
  const alike = () => {
    const [one, other] = new Set(shown().map((model) => size(tone(), model)));
    return other === undefined ? one : undefined;
  };
  const [getting, setGetting] = createSignal<{ at: number; of: number }>();
  onCleanup(() => setGetting());
  const get = async (wanted: Model[]) => {
    for (const [index, model] of wanted.entries()) {
      if (index && !getting()) return;
      setGetting({ at: index + 1, of: wanted.length });
      if (!(await download(tone(), model, () => !!getting()))) break;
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
      <Show when={shown().length > 1 && tone().format === "nam" && alike()}>
        <p class="dim">Each one comes as {alike()}.</p>
      </Show>
      <Show when={!formats[tone().format]?.folder}>
        <p class="dim">{unplayable(tone())}</p>
      </Show>
      <Show when={signedIn()} fallback={<SignIn title="Sign in to get it" />}>
        <Show
          when={!list.error}
          fallback={
            <Failed
              text={reason(list.error, lost)}
              again={() => {
                refetch();
                properties.again();
              }}
            />
          }
        >
          <Show when={!list.loading} fallback={<div class="bone block" />}>
            <Show when={chosen() || "any"} keyed>
              <Narrow
                of={shown()}
                name={(model) => without(tone().title, model.name)}
                title={tone().format === "ir" ? "responses" : "models"}
                foot={(narrowed) => <All of={narrowed} />}
              >
                {(model) => <One tone={tone()} model={model} about={alike() ? undefined : size(tone(), model)} />}
              </Narrow>
            </Show>
          </Show>
        </Show>
      </Show>
    </>
  );
}

function One(properties: { tone: Tone; model: Model; about?: string }) {
  const model = () => properties.model;
  const file = () => saved(model().id);
  const changed = () => outdated(file(), model());
  const kept = () => !!file() && !changed();
  const get = () => {
    const known = file();
    return known && changed() && !waiting() ? again(known) : use(properties.tone, model());
  };
  return (
    <Row
      title={without(properties.tone.title, model().name)}
      lines={[properties.about ?? false, changed() && "There is a new version"]}
      open={formats[properties.tone.format]?.folder ? get : undefined}
      end={
        <Show when={!arriving().includes(model().id)} fallback={<Use busy />}>
          <Show when={!waiting()} fallback={<Use />}>
            <span
              class="get"
              classList={{ kept: kept() }}
              role="note"
              aria-label={kept() ? "On the pedal" : changed() ? "Get the new version" : "Save"}
            >
              <Icon name={kept() ? "check" : "download"} />
            </span>
          </Show>
        </Show>
      }
    />
  );
}
