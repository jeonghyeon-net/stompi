import { createResource, createSignal, For, onCleanup, Show } from "solid-js";
import { Icon } from "./icons";
import { Sheet } from "./layers";
import { ask, Face, Failed, Link, Numbers, Row } from "./parts";
import { reason } from "./problems";
import { showCreator } from "./search";
import { type Code, type Creator, lost, me, reach, signedIn, signIn, signOut, silence } from "./tone3000";

export const [signing, setSigning] = createSignal(false);
export const SignIn = (properties: { title: string }) => (
  <Show when={!silence()} fallback={<Failed text={silence()} again={reach} />}>
    <button type="button" class="wide strong" onClick={() => setSigning(true)}>
      {properties.title}
    </button>
  </Show>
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
export const Who = (properties: { who: Creator; line: string; first?: boolean; current?: boolean }) => (
  <Row
    picture={<Face of={properties.who.avatar_url} />}
    title={<Name who={properties.who} />}
    lines={[properties.line]}
    end={<Icon name="next" />}
    current={properties.current}
    open={() => showCreator(properties.who, properties.first)}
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
    <h2 class="headline">
      <Name who={properties.who} />
    </h2>
    <p class="dim">@{properties.who.username}</p>
    <Show when={properties.who.tones_count}>
      <Numbers
        of={[
          ["Tones", short(properties.who.tones_count)],
          ["Models", short(properties.who.models_count)],
          ["Downloads", short(properties.who.downloads_count)],
          ["Likes", short(properties.who.favorites_count)],
        ]}
      />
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
      (thrown) => setProblem(reason(thrown, lost)),
    );
  };
  ask();
  return (
    <Sheet title="Sign in to TONE3000" close={() => setSigning(false)}>
      <Show when={problem()}>
        <Failed text={problem()} again={ask} />
      </Show>
      <Show when={!problem() && code()} fallback={!problem() && <p class="waiting">Loading…</p>}>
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
  const [user, { refetch }] = createResource(me);
  return (
    <Sheet title="Account" close={() => setAccount(false)}>
      <Show
        when={!user.error && user()}
        fallback={
          <Show when={user.error} fallback={<p class="waiting">Loading…</p>}>
            <Failed text={reason(user.error, lost)} again={refetch} />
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
          ask("Sign out of TONE3000?", [{ label: "Sign out", danger: true, run: signOut }], undefined, { here: true });
        }}
      >
        Sign out
      </button>
    </Sheet>
  );
}
