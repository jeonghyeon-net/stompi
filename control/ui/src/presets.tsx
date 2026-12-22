import { For, Show } from "solid-js";
import { type Action, ask, Icon, name, setTab } from "./parts";
import { act, library, presetName, rig, rigState, say } from "./state";

const names = () => library()?.presets ?? [];
const current = () => rigState()?.preset ?? -1;

function saveAs(place = names().indexOf(""), value = "") {
  if (place < 0) return say("Every place is taken: delete a preset first.");
  name(`Save to place ${place + 1}`, value, "Save", (text) => act(() => rig.save({ place, name: text })));
}

export function save() {
  const place = current();
  const actions: Action[] = [{ label: "Save as new…", run: () => saveAs() }];
  if (place >= 0)
    actions.unshift({
      label: `Save to “${presetName()}”`,
      run: () => act(() => rig.save({ place, name: presetName() })),
    });
  ask("Save preset", actions);
}

export function load(place: number) {
  const go = () => act(() => rig.load({ place })).then((done) => done && setTab("rig"));
  if (!rigState()?.changed) return go();
  const actions: Action[] = [{ label: "Discard and load", danger: true, run: go }];
  if (current() >= 0)
    actions.unshift({
      label: "Save, then load",
      run: () => act(() => rig.save({ place: current(), name: presetName() })).then((done) => done && go()),
    });
  ask(`Discard changes to “${presetName()}”?`, actions);
}

function menu(place: number) {
  const title = presetName(place);
  if (!names()[place]) return saveAs(place);
  const actions: Action[] = [
    { label: "Load", run: () => load(place) },
    {
      label: "Save the rig here",
      run: () =>
        ask(`Replace “${title}” with the rig?`, [
          { label: "Replace", danger: true, run: () => act(() => rig.save({ place, name: title })) },
        ]),
    },
    {
      label: "Delete",
      danger: true,
      run: () =>
        ask(`Delete “${title}”?`, [{ label: "Delete", danger: true, run: () => act(() => rig.delete({ place })) }]),
    },
  ];
  if (place === current())
    actions.splice(1, 0, {
      label: "Rename…",
      run: () => name("Rename", title, "Rename and save", (text) => act(() => rig.save({ place, name: text }))),
    });
  ask(title, actions);
}

export function Presets() {
  return (
    <>
      <header>
        <div class="name">Presets</div>
        <button type="button" class="pill" onClick={() => saveAs()}>
          <Icon name="plus" /> New
        </button>
      </header>
      <main>
        <Show when={current() >= 0}>
          <div class="preset current">
            <button type="button" class="middle" onClick={() => setTab("rig")}>
              <b>{current() + 1}</b>
              {presetName()}
              <Show when={rigState()?.changed}>
                <small>Edited</small>
              </Show>
            </button>
            <button type="button" class="tool" aria-label="More" onClick={() => menu(current())}>
              <Icon name="more" />
            </button>
          </div>
        </Show>
        <h3>All presets</h3>
        <div class="list">
          <For each={names()}>
            {(text, place) => (
              <div class="preset" classList={{ empty: !text }}>
                <button type="button" class="middle" onClick={() => (text ? load(place()) : saveAs(place()))}>
                  <b>{place() + 1}</b>
                  {text || "Empty"}
                </button>
                <button type="button" class="tool" aria-label="More" onClick={() => menu(place())}>
                  <Icon name="more" />
                </button>
              </div>
            )}
          </For>
        </div>
      </main>
    </>
  );
}
