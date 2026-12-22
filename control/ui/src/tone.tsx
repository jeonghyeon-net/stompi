import { createMemo, createResource, createSignal, For, Show } from "solid-js";
import { Icon, Link, Picture } from "./parts";
import { act } from "./state";
import { arriving, download, open, saved, use, waiting } from "./store";
import { type Creator, favorite, type Model, models, same, signedIn, similar, type Tone, tone } from "./tone3000";

export const gears: Record<string, string> = {
  amp: "Amp head",
  "amp-cab": "Amp + cabinet",
  pedal: "Pedal",
  outboard: "Outboard",
  cab: "Cabinet",
  space: "Space",
  experimental: "Experimental",
};
const licenses: Record<string, string> = {
  t3k: "TONE3000 license",
  cco: "Creative Commons Zero",
  ...Object.fromEntries(
    ["by", "by-sa", "by-nc", "by-nc-sa", "by-nd", "by-nc-nd"].map((l) => [`cc-${l}`, `CC ${l.toUpperCase()} 4.0`]),
  ),
};
const terms = (license: string) =>
  license === "cco"
    ? "https://creativecommons.org/publicdomain/zero/1.0/"
    : license.startsWith("cc-")
      ? `https://creativecommons.org/licenses/${license.slice(3)}/4.0/`
      : "https://www.tone3000.com/terms";
const architectures: Record<string, string> = { "2": "A2", "1": "A1", custom: "Custom" };

const short = (n: number) => Intl.NumberFormat("en", { notation: "compact" }).format(n);
const day = (date: string | null) => (date ? new Date(date).toLocaleDateString("en", { dateStyle: "medium" }) : "");
const kinds = (t: Tone) =>
  t.format === "ir"
    ? ["IR"]
    : [t.a2_models_count && "A2", t.a1_models_count && "A1", t.custom_models_count && "Custom"].filter(Boolean);

export function Row(props: { tone: Tone; open: () => void; note?: string }) {
  const t = () => props.tone;
  return (
    <button type="button" class="tone" onClick={props.open}>
      <Picture class="cover" of={t().images?.[0]} icon={t().format === "ir" ? "cabinet" : "amp"} />
      <span class="text">
        <b>{t().title}</b>
        <small>
          {t().user.display_name || t().user.username} · {gears[t().gear] ?? t().gear}
        </small>
        <small>
          <For each={kinds(t())}>{(k) => <i class="badge">{k}</i>}</For>
          {props.note ?? `${short(t().downloads_count)} downloads · ${short(t().favorites_count)} favorites`}
        </small>
      </span>
    </button>
  );
}

export function Detail(props: { id: number; close: () => void; creator: (who: Creator) => void }) {
  const [t, { mutate }] = createResource(() => props.id, tone);
  const like = async (now: Tone) => {
    const on = !now.is_favorite;
    mutate({ ...now, is_favorite: on, favorites_count: now.favorites_count + (on ? 1 : -1) });
    if (!(await act(() => favorite(now, on)))) mutate(now);
  };
  return (
    <>
      <header>
        <button type="button" class="tool" aria-label="Back" onClick={props.close}>
          <Icon name="back" />
        </button>
        <div class="name">{t.error ? "" : t()?.title}</div>
        <Show when={!t.error && t()}>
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
      <main class="detail">
        <Show when={t.error}>
          <p class="dim center">{t.error.message}</p>
        </Show>
        <Show when={t.loading}>
          <div class="spinner" />
        </Show>
        <Show when={!t.error && t()}>{(now) => <Whole tone={now()} creator={props.creator} />}</Show>
      </main>
    </>
  );
}

function Whole(props: { tone: Tone; creator: (who: Creator) => void }) {
  const t = () => props.tone;
  const [list] = createResource(
    () => t().id,
    () => models(t()),
  );
  const [version, setVersion] = createSignal<string>();
  const versions = () => [...new Set((list.latest ?? []).map((m) => m.architecture_version ?? ""))];
  const chosen = () => version() ?? versions()[0];
  const shown = () => (list.latest ?? []).filter((m) => (m.architecture_version ?? "") === chosen());
  const [near] = createResource(
    () => signedIn() && list()?.find((m) => m.architecture_version === "2")?.id,
    (id) =>
      similar({ model_id: id })
        .then((s) => s.data)
        .catch(() => []),
  );
  const missing = () => shown().filter((m) => !saved(m.id));
  const all = async () => {
    for (const m of missing()) await download(t(), m, false);
  };
  return (
    <>
      <Show when={t().images?.length}>
        <div class="gallery">
          <For each={t().images}>{(image) => <img src={image} alt="" loading="lazy" />}</For>
        </div>
      </Show>
      <h2>{t().title}</h2>
      <button type="button" class="tone plain" onClick={() => props.creator(t().user)}>
        <Picture class="avatar" of={t().user.avatar_url} icon="person" />
        <span class="text">
          <b>
            {t().user.display_name || t().user.username}{" "}
            <Show when={t().user.is_verified}>
              <Icon name="verified" />
            </Show>
          </b>
          <small>@{t().user.username}</small>
        </span>
        <Icon name="next" />
      </button>
      <div class="facts">
        <span>
          <b>{gears[t().gear] ?? t().gear}</b>gear
        </span>
        <span>
          <b>{short(t().downloads_count)}</b>downloads
        </span>
        <span>
          <b>{short(t().favorites_count)}</b>favorites
        </span>
      </div>

      <h3>
        {t().format === "ir" ? "Impulse responses" : "Models"} {shown().length || ""}
      </h3>
      <Show when={versions().length > 1}>
        <div class="segments">
          <For each={versions()}>
            {(v) => (
              <button type="button" classList={{ chosen: v === chosen() }} onClick={() => setVersion(v)}>
                {architectures[v] ?? v}
              </button>
            )}
          </For>
        </div>
      </Show>
      <Show when={list.loading}>
        <div class="spinner" />
      </Show>
      <Show when={list.error}>
        <p class="dim center">{list.error.message}</p>
      </Show>
      <div class="box">
        <For each={shown()}>{(m) => <One tone={t()} model={m} />}</For>
      </div>
      <Show when={missing().length > 1}>
        <button type="button" class="wide" disabled={arriving().length > 0} onClick={all}>
          Save all {missing().length} to the pedal
        </button>
      </Show>

      <Show when={t().description}>
        <h3>About</h3>
        <p class="description">{t().description}</p>
      </Show>
      <For each={t().links}>{(link) => <Link to={link} />}</For>
      <Show when={t().makes?.length}>
        <h3>Gear</h3>
        <div class="tags">
          <For each={t().makes}>{(m) => <i class="badge">{m.name}</i>}</For>
        </div>
      </Show>
      <Show when={t().tags?.length}>
        <h3>Tags</h3>
        <div class="tags">
          <For each={t().tags}>{(m) => <i class="badge">{m.name}</i>}</For>
        </div>
      </Show>
      <Show when={near()?.length}>
        <h3>Sounds like this</h3>
        <div class="list">
          <For each={near()}>
            {(s) => (
              <Row
                tone={s.tone}
                open={() => open(s.tone.id)}
                note={`${Math.round(s.similarity * 100)} % alike · ${s.model.name}`}
              />
            )}
          </For>
        </div>
      </Show>
      <p class="dim small">
        Published {day(t().published_at)}, changed {day(t().updated_at)} ·{" "}
        <Link to={terms(t().license)}>{licenses[t().license] ?? t().license}</Link>
      </p>
      <Link to={t().url}>Open on TONE3000</Link>
    </>
  );
}

function One(props: { tone: Tone; model: Model }) {
  const m = () => props.model;
  const file = createMemo(() => saved(m().id));
  const busy = () => arriving().includes(m().id);
  const [asked, setAsked] = createSignal(false);
  const [others] = createResource(
    () => asked() && m().content_hash,
    (hash) =>
      same(hash)
        .then((page) => page.data.filter((x) => x.tone_id !== m().tone_id))
        .catch(() => []),
  );
  return (
    <>
      <div class="item model">
        <button type="button" class="text" onClick={() => setAsked(!asked())}>
          {m().name}
          <Show when={m().size && m().architecture_version === "1"}>
            <small class="dim">{m().size}</small>
          </Show>
        </button>
        <Show
          when={file()}
          fallback={
            <button
              type="button"
              class="pill"
              classList={{ accent: !busy() }}
              disabled={busy()}
              onClick={() => download(props.tone, m())}
            >
              <Show when={!busy()} fallback="Saving…">
                <Icon name="download" /> {waiting() ? "Play" : "Save"}
              </Show>
            </button>
          }
        >
          {(f) => (
            <button type="button" class="pill" onClick={() => use(f())}>
              Play
            </button>
          )}
        </Show>
      </div>
      <Show when={asked()}>
        <div class="item model dim small">
          <span>
            Model {m().id}
            {m().architecture_version ? ` · ${architectures[m().architecture_version ?? ""]}` : ""}
          </span>
          <For each={others()}>
            {(x) => (
              <button type="button" class="link" onClick={() => open(x.tone_id)}>
                Also in tone {x.tone_id}
              </button>
            )}
          </For>
        </div>
      </Show>
    </>
  );
}
