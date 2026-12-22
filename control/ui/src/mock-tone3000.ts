type Name = { id: number; name: string };
type Tone = { id: number; title: string; user: { username: string }; makes?: Name[]; tags?: Name[] };

// Stands for TONE3000 without an account: its trending tones are real, the
// rest is made of them.
const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const page = (data: unknown[]) => answer({ data, page: 1, page_size: 25, total: data.length, total_pages: 1 });

let tones: Promise<Tone[]> | undefined;
const all = () => {
  tones ??= fetch("https://www.tone3000.com/api/v1/tones/trending")
    .then((r) => r.json())
    .then((d) => d.data);
  return tones;
};
const models = (t: Tone, architecture: string) =>
  ["Clean", "Edge", "Crunch", "Lead"].map((name, i) => ({
    id: t.id * 10 + i,
    name: `${t.title} ${name}`,
    size: "standard",
    tone_id: t.id,
    model_url: `https://www.tone3000.com/api/v1/models/${t.id * 10 + i}/file.nam`,
    architecture_version: architecture,
    content_hash: null,
  }));

export const web: typeof fetch = async (request, init) => {
  const url = new URL(String(request));
  const [, , , what, id, more] = url.pathname.split("/");
  const query = (url.searchParams.get("query") ?? "").toLowerCase();
  await new Promise((r) => setTimeout(r, 300));
  if (what === "oauth" && id === "device_authorization")
    return answer({
      device_code: "x",
      user_code: "ABCD-1234",
      verification_uri_complete: "https://www.tone3000.com",
      expires_in: 600,
      interval: 3,
    });
  if (what === "oauth") return answer({ access_token: "x", refresh_token: "y", expires_in: 3600 });
  if (id !== "trending" && !new Headers(init?.headers).has("Authorization")) return answer({}, 401);
  const list = await all();
  const creators = list.map((t) => ({ ...t.user, tones_count: 12, models_count: 40, downloads_count: 51234 }));
  if (what === "user") return answer(creators[0]);
  if (what === "users") return page(creators.filter((c) => c.username.includes(query)));
  if (what === "makes" || what === "tags")
    return page([...new Map(list.flatMap((t) => t[what] ?? []).map((n) => [n.id, n])).values()]);
  if (what === "models" && id === "similar")
    return answer({ data: list.map((t, i) => ({ similarity: 0.95 - i / 20, model: models(t, "2")[0], tone: t })) });
  if (what === "models" && !id) {
    const t = list.find((t) => String(t.id) === url.searchParams.get("tone_id"));
    return page(t ? models(t, url.searchParams.get("architecture") ?? "2") : []);
  }
  if (more === "favorite") return init?.method === "DELETE" ? new Response(null, { status: 204 }) : answer({});
  if (id && /^\d+$/.test(id)) return answer(list.find((t) => String(t.id) === id));
  return page(list.filter((t) => t.title.toLowerCase().includes(query)));
};
