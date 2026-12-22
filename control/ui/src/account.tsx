import { createResource, createSignal, For, onCleanup, Show } from "solid-js";
import { Icon } from "./icons";
import { Sheet } from "./layers";
import { ask, Face, Failed, Link, Row } from "./parts";
import { showCreator } from "./search";
import { act } from "./state";
import { type Code, type Creator, me, signedIn, signIn, signOut } from "./tone3000";

export const [signing, setSigning] = createSignal(false);
export const SignIn = (properties: { title: string }) => (
  <button type="button" class="wide strong" onClick={() => setSigning(true)}>
    {properties.title}
  </button>
);
const [account, setAccount] = createSignal(false);

export const short = (count = 0) => Intl.NumberFormat("en", { notation: "compact" }).format(count);
export const called = (who: Creator) => who.display_name || who.username;
/** The name of somebody, and whether TONE3000 knows them. */
export const Name = (properties: { who: Creator }) => (
  <>
    {called(properties.who)}
    <Show when={properties.who.is_verified}>
      <Icon name="verified" />
    </Show>
  </>
);
/** Somebody in a list, and the way to what they made. */
export const Who = (properties: { who: Creator; line: string }) => (
  <Row
    picture={<Face of={properties.who.avatar_url} />}
    title={<Name who={properties.who} />}
    lines={[properties.line]}
    end={<Icon name="next" />}
    open={() => showCreator(properties.who)}
  />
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
        <Face of={user()?.avatar_url} />
      </Show>
    </button>
  );
}

/** Who somebody is, and what they made. */
export const About = (properties: { who: Creator }) => (
  <div class="about">
    <Face of={properties.who.avatar_url} />
    <h2>
      <Name who={properties.who} />
    </h2>
    <p class="dim">@{properties.who.username}</p>
    <Show when={properties.who.tones_count}>
      <dl class="numbers">
        <For
          each={
            [
              ["Tones", properties.who.tones_count],
              ["Models", properties.who.models_count],
              ["Downloads", properties.who.downloads_count],
              ["Likes", properties.who.favorites_count],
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
      <Signing />
    </Show>
    <Show when={account()}>
      <Account />
    </Show>
  </>
);

function Signing() {
  const [code, setCode] = createSignal<Code>();
  const [problem, setProblem] = createSignal("");
  const stop = new AbortController();
  onCleanup(() => stop.abort());
  const ask = () => {
    setCode();
    setProblem("");
    signIn(setCode, stop.signal).then(
      () => !stop.signal.aborted && setSigning(false),
      (thrown: Error) => setProblem(thrown.message),
    );
  };
  ask();
  return (
    <Sheet title="Sign in to TONE3000" close={() => setSigning(false)}>
      <Show when={problem()}>
        <Failed text={problem()} again={ask} />
      </Show>
      <Show when={!problem() && code()} fallback={!problem() && <div class="spinner" />}>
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
  return (
    <Sheet title="Account" close={() => setAccount(false)}>
      <Show
        when={user()}
        fallback={
          <Show when={!user.loading} fallback={<div class="spinner" />}>
            <Failed text="TONE3000 does not answer." again={refetch} />
          </Show>
        }
      >
        {(who) => <About who={who()} />}
      </Show>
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
