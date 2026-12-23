import { createSignal, Show } from "solid-js";
import { About, called, SignIn } from "./account";
import { gears } from "./filters";
import { PageOver } from "./layers";
import { Order, sorts } from "./order";
import { Pages } from "./pages";
import { Chosen, Failed, Missing } from "./parts";
import { filter, nothing, toggle, unseen } from "./search";
import { back, open, trail, waiting } from "./store";
import { Bone, Card } from "./tone";
import { type Creator, reach, search, signedIn, silence, type Tone } from "./tone3000";

/** What needs an account. Nobody can sign in while TONE3000 is out of reach. */
export const Closed = () => (
  <Show when={!silence()} fallback={<Failed text={silence()} again={reach} />}>
    <Missing
      icon="lock"
      title="Sign in to TONE3000"
      text="With a free account you can search every tone, keep the ones you like, and get tones for the pedal."
    >
      <SignIn title="Sign in" />
    </Missing>
  </Show>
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
  return (
    <PageOver class="maker" title={called(who)} back={back} last={trail().length < 2}>
      <About who={who} />
      <Show when={signedIn()} fallback={<Closed />}>
        <Order of={ordered} now={wanted().sort} set={(sort) => setWanted({ ...wanted(), sort })} />
        <Chosen
          of={wanted().gears.map((gear) => ({
            title: gears[gear],
            drop: () => setWanted({ ...wanted(), gears: toggle(wanted().gears, gear) }),
          }))}
        />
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
    </PageOver>
  );
}
