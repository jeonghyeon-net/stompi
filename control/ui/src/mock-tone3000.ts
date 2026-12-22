type Name = { id: number; name: string };
type Tone = {
  id: number;
  title: string;
  format: string;
  a1_models_count: number;
  custom_models_count: number;
  user: { username: string };
  makes?: Name[];
  tags?: Name[];
};

// Stands for TONE3000 without an account: its trending tones are real, the
// rest is made of them.
const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const page = (data: unknown[]) => answer({ data, page: 1, page_size: 25, total: data.length, total_pages: 1 });

const none = { a1_models_count: 0, a2_models_count: 0, custom_models_count: 0, irs_count: 0 };
const others: Record<number, object> = {
  2: { a1_models_count: 4, custom_models_count: 4 },
  3: { ...none, format: "ir", gear: "cab", irs_count: 4 },
  4: { ...none, format: "aida-x" },
  6: { ...none, format: "proteus" },
  7: { ...none, format: "aa-snapshot" },
};

let tones: Promise<Tone[]> | undefined;
const all = () => {
  tones ??= fetch("https://www.tone3000.com/api/v1/tones/trending")
    .then((resolve) => resolve.json())
    .then((answered) => answered.data.map((tone: Tone, index: number) => ({ ...tone, ...others[index] })));
  return tones;
};
const models = (tone: Tone, architecture: string | null) =>
  ["Clean", "Edge", "Crunch", "Lead"].map((name, index) => ({
    id: tone.id * 10 + index,
    name: `${tone.title} ${name}`,
    size: "standard",
    tone_id: tone.id,
    model_url: `https://www.tone3000.com/api/v1/models/${tone.id * 10 + index}/file.nam`,
    architecture_version: architecture,
    content_hash: null,
  }));

export const web: typeof fetch = async (request, options) => {
  const url = new URL(String(request));
  const [, , , what, id, more] = url.pathname.split("/");
  const query = (url.searchParams.get("query") ?? "").toLowerCase();
  await new Promise((resolve) => setTimeout(resolve, 300));
  if (what === "oauth" && id === "device_authorization")
    return answer({
      device_code: "x",
      user_code: "ABCD-1234",
      verification_uri_complete: "https://www.tone3000.com",
      expires_in: 600,
      interval: 3,
    });
  if (what === "oauth") return answer({ access_token: "x", refresh_token: "y", expires_in: 3600 });
  if (id !== "trending" && !new Headers(options?.headers).has("Authorization")) return answer({}, 401);
  const list = await all();
  const creators = list.map((tone) => ({ ...tone.user, tones_count: 12, models_count: 40, downloads_count: 51234 }));
  if (what === "user") return answer(creators[0]);
  if (what === "users") return page(creators.filter((creator) => creator.username.includes(query)));
  if (what === "makes" || what === "tags")
    return page([...new Map(list.flatMap((tone) => tone[what] ?? []).map((name) => [name.id, name])).values()]);
  if (what === "models" && id === "similar")
    return answer({
      data: list.map((tone, index) => ({ similarity: 0.95 - index / 20, model: models(tone, "2")[0], tone: tone })),
    });
  if (what === "models" && !id) {
    const tone = list.find((tone) => String(tone.id) === url.searchParams.get("tone_id"));
    return page(tone ? models(tone, tone.format === "nam" ? (url.searchParams.get("architecture") ?? "2") : null) : []);
  }
  if (more === "favorite") return options?.method === "DELETE" ? new Response(null, { status: 204 }) : answer({});
  if (id && /^\d+$/.test(id)) return answer(list.find((tone) => String(tone.id) === id));
  const format = url.searchParams.get("format");
  const architecture = url.searchParams.get("architecture");
  const counts = { "1": "a1_models_count", custom: "custom_models_count" } as const;
  return page(
    list.filter(
      (tone) =>
        tone.title.toLowerCase().includes(query) &&
        (!format || tone.format === format) &&
        (tone.format !== "nam" || !architecture || architecture === "2" || tone[counts[architecture as "1"]]),
    ),
  );
};
