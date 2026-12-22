import { createSignal, For, Show } from "solid-js";
import { About, called, SignIn } from "./account";
import { gears } from "./filters";
import { Icon } from "./icons";
import { farewell, layer } from "./layers";
import { Order, sorts } from "./order";
import { Pages } from "./pages";
import { Chip, Missing } from "./parts";
import { filter, nothing, unseen } from "./search";
import { open, setTrail, trail, waiting } from "./store";
import { Bone, Card } from "./tone";
import { type Creator, search, signedIn, type Tone } from "./tone3000";

export const Closed = () => (
  <Missing
    icon="lock"
    title="Sign in to TONE3000"
    text="With a free account you can search every tone, keep the ones you like, and get tones for the pedal."
  >
    <SignIn title="Sign in" />
  </Missing>
);

const { "": _, trending: __, ...ordered } = sorts;

/** Somebody who shares tones, and all of them. What it was opened from stays below. */
export function Maker(properties: { who: Creator }) {
  const { who } = properties;
  const [wanted, setWanted] = createSignal({
    ...nothing,
    creators: [who.username],
    gears: waiting() ? filter().gears : [],
    sort: "downloads-all-time",
  });
  const [past, setPast] = createSignal(false); // the name
  let whole!: HTMLElement;
  const back = () => setTrail(trail().slice(0, -1));
  layer(back, () => whole);
  farewell(() => whole);
  return (
    <section class="page over maker" ref={whole} role="dialog" aria-label={called(who)} tabindex="-1">
      <header classList={{ past: past() }}>
        <button type="button" class="tool" aria-label="Back" onClick={back}>
          <Icon name="back" />
        </button>
        <span class="title short">{called(who)}</span>
      </header>
      <main onScroll={({ currentTarget: page }) => setPast(page.scrollTop > 130)}>
        <About who={who} />
        <Show when={signedIn()} fallback={<Closed />}>
          <Order of={ordered} now={wanted().sort} set={(sort) => setWanted({ ...wanted(), sort })} />
          <div class="chips chosen">
            <For each={wanted().gears}>
              {(gear) => (
                <Chip
                  label={`Without ${gears[gear]}`}
                  choose={() => setWanted({ ...wanted(), gears: wanted().gears.filter((other) => other !== gear) })}
                >
                  {gears[gear]} <Icon name="close" />
                </Chip>
              )}
            </For>
          </div>
          <Pages
            key={wanted()}
            load={unseen((page) => search(wanted(), page))}
            class="grid"
            bone={<Bone />}
            empty="Nothing here is like that."
          >
            {(tone: Tone) => <Card tone={tone} open={() => open(tone.id, tone)} />}
          </Pages>
        </Show>
      </main>
    </section>
  );
}
