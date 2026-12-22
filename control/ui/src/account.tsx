import { createResource, createSignal, For, onCleanup, Show } from "solid-js";
import { ask, Icon, Link, Picture, Sheet } from "./parts";
import { show } from "./search";
import { act, say } from "./state";
import { setStore } from "./store";
import { type Code, type Creator, me, signedIn, signIn, signOut } from "./tone3000";

export const [signing, setSigning] = createSignal(false);
const [account, setAccount] = createSignal(false);

export const short = (count = 0) => Intl.NumberFormat("en", { notation: "compact" }).format(count);
export const called = (who: Creator) => who.display_name || who.username;
export const Verified = (properties: { who: Creator }) => (
  <Show when={properties.who.is_verified}>
    <Icon name="verified" />
  </Show>
);

export function Me() {
  const [user] = createResource(signedIn, () => me().catch(() => undefined));
  return (
    <button
      type="button"
      class="tool"
      aria-label="Account"
      onClick={() => (signedIn() ? setAccount(true) : setSigning(true))}
    >
      <Show when={signedIn()} fallback={<Icon name="person" />}>
        <Picture class="avatar" of={user()?.avatar_url} icon="person" />
      </Show>
    </button>
  );
}

/** Who somebody is, and what they made. */
export const About = (properties: { who: Creator }) => (
  <div class="about">
    <Picture class="avatar" of={properties.who.avatar_url} icon="person" />
    <h2 class="who">
      <span>{called(properties.who)}</span> <Verified who={properties.who} />
    </h2>
    <p class="dim">@{properties.who.username}</p>
    <Show when={properties.who.tones_count}>
      <dl class="facts">
        <For
          each={
            [
              ["Tones", properties.who.tones_count],
              ["Models", properties.who.models_count],
              ["Downloads", properties.who.downloads_count],
              ["Favorites", properties.who.favorites_count],
            ] as const
          }
        >
          {([what, count]) => (
            <div>
              <dd>{short(count)}</dd>
              <dt>{what}</dt>
            </div>
          )}
        </For>
      </dl>
    </Show>
    <Show when={properties.who.bio}>
      <p>{properties.who.bio}</p>
    </Show>
    <div class="links">
      <For each={[properties.who.url, ...(properties.who.links ?? [])]}>{(link) => <Link to={link} />}</For>
    </div>
  </div>
);

export const Accounts = () => (
  <>
    <Show when={signing()}>
      <SignIn />
    </Show>
    <Show when={account()}>
      <Account />
    </Show>
  </>
);

function SignIn() {
  const [code, setCode] = createSignal<Code>();
  const stop = new AbortController();
  onCleanup(() => stop.abort());
  signIn(setCode, stop.signal).then(
    () => !stop.signal.aborted && setSigning(false),
    (problem: Error) => {
      if (stop.signal.aborted) return;
      say(problem.message);
      setSigning(false);
    },
  );
  return (
    <Sheet title="Sign in to TONE3000" close={() => setSigning(false)}>
      <Show when={code()} fallback={<div class="spinner" />}>
        {(code) => (
          <>
            <p class="dim">Open TONE3000 in the browser and check that it shows this code. Then come back here.</p>
            <div class="code">{code().user_code}</div>
            <a class="wide strong" href={code().address} target="_blank" rel="noreferrer">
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
  const [user, { refetch }] = createResource(() => me().catch(() => undefined));
  const go = (feed: string) => {
    setAccount(false);
    setStore(true);
    show(feed);
  };
  return (
    <Sheet title="Account" close={() => setAccount(false)}>
      <Show
        when={user()}
        fallback={
          <Show when={!user.loading} fallback={<div class="spinner" />}>
            <button type="button" class="wide" onClick={refetch}>
              TONE3000 does not answer. Try again
            </button>
          </Show>
        }
      >
        {(who) => <About who={who()} />}
      </Show>
      <div class="box">
        <For
          each={[
            ["favorited", "Favorites", "heart"],
            ["downloaded", "Downloaded", "download"],
            ["created", "My tones", "tones"],
          ]}
        >
          {([feed, title, icon]) => (
            <button type="button" class="item" onClick={() => go(feed)}>
              <Icon name={icon} />
              <span>{title}</span>
              <Icon name="next" />
            </button>
          )}
        </For>
      </div>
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
