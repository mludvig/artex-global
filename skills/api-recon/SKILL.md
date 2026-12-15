---
name: api-recon
description: Use this skill when collecting a site's API endpoints.
---

# API Recon (frontend API reconnaissance)

Under an **authorized** engagement, discover as completely as possible: **backend APIs** (paths, methods, parameters, response bodies), **frontend routes**, and **UI feature triggers** (tabs, modals, table actions, and similar).

---

## Boundaries and prohibitions (agent must-read · violation is out of scope)

This skill **does API / parameter-surface reconnaissance only**. It is not vulnerability discovery or exploitation.

### Task boundaries

| Scope | Allowed | Forbidden |
|---|---|---|
| **Goal** | Enumerate paths, methods, parameters, routes, and UI triggers | SQLi/XSS/broken access control/brute force/vulnerability fuzzing, tampered-request attacks, destructive operations |
| **Auth** | Hook + stub/mock to bypass the **client-side** login gate | Ask the user for, or guess, account passwords; submit a real login form |
| **Runtime** | With no credentials, hook APIs and use mock responses so the SPA enters the post-login shell | Flows that cannot continue without a real backend session |

### Unauthenticated dynamic analysis (Phase 3 default)

1. Use `preload.js` / `runtime_harvest.js` to **intercept and stub** login, permission, menu, and other bootstrap APIs.
2. For business query APIs, return a mock body that is **structurally correct, has a successful business code, and may contain empty data**.
3. Let the frontend render post-login pages with no backend, or under 401, so it fires more XHR/fetch/WebSocket calls.
4. **Empty data, blank tables, and placeholder UI are expected.** Do not switch to a real login or to vulnerability testing because of them.

**In one sentence:** use mocks to open frontend routes and mount components, and **record outbound requests only**. What the backend returns does not matter. What matters is **which further APIs the frontend still calls**.

### Hard process prohibitions

| Forbidden | Do this instead |
|---|---|
| Before Phase 1 finishes, grep/curl/Read the main entry `index-*.js` to extract API paths | Run `OUTDIR/harvest_static.py` |
| Hand-write `extract_apis.py` or any other script that replaces harvest | Edit `OUTDIR/harvest_static.py`, then rerun it |
| Repeat the same grep/command after it has failed 2 or more times | Change strategy: read tool_logs, edit harvest, check reference |
| Skip gate A/B and run the original scripts under `scripts/` | Copy them into OUTDIR and adapt them to the target |
| Real usernames/passwords, OTP, OAuth, or other real authentication | stub/mock (see above) |
| Skip stubs "to get real data" and run broken-access-control or injection tests | Record outbound traffic only. That is the recon boundary |
| Delete, export sensitive data, bulk writes, or other irreversible operations | The same ban applies to coverage clicks |
| Claim you have every page and API before runtime and dynamic enumeration are done | See "Definition of done", or state the limitation |
| Claim you know every parameter before the parameter-trigger matrix and the diff are done | Phase 3b matrix + Phase 5 diff |
| Infer required vs optional from a single runtime sample | Use a multi-sample diff, or back-infer from validation rules / errors |

---

## Two-layer model and runtime modes

| Layer | Output | Ceiling |
|---|---|---|
| **Static** (JS bundle) | Full endpoint paths, a route draft, field candidates at payload call sites | No HTTP method; parameters require Phase 1b; misses URLs concatenated at runtime |
| **Runtime** (live session) | Method + body + response + dynamic URL + WS/SSE; a multi-sample diff fills in parameters | A page must actually render before it sends requests; one sample is not enough to decide required vs optional |

| Runtime mode | Engine | Use when |
|---|---|---|
| **depth** | `runtime_harvest.js` (Puppeteer) | API inventory, METHOD/params/response body, WS/SSE, reproducible batch runs |
| **coverage** | browser + `preload.js` | Click tabs/modals/tables; deeper feature-point coverage |
| **both** | depth first, then coverage | Most complete; takes the longest |

**Parameter methodology** (no general-purpose script): get paths from harvest/regex; get parameters from **anchor-window expansion + the UI binding chain + multi-sample diff + error back-inference** (grep recipes in [reference.md](reference.md), section J).

---

## Definition of done

Claim recon is complete only when every item below is true:

- [ ] **Static:** Phase 1 harvest produced `api_static.txt`, `routes.txt`, and `js/`
- [ ] **Runtime:** at least one of depth or coverage; coverage/both require **a working hook + the dynamic enumeration loop**
- [ ] **Shell entered:** visiting a business path does not land on `/login` (watch hash routes)
- [ ] **Parameters:** coverage/both finished the parameter-trigger matrix and `param_samples.json`; Phase 5 merged `params_merged.json`
- [ ] **Depth** (if module pages are blank): Phase 4 reconstructed the permission tree and you reran until **module-level APIs** appear (not only locale/bootstrap)
- [ ] **Delivery:** Phase 5 artifacts are complete (see the Phase 5 artifact table); `insert_assets` wrote the service and endpoint assets

---

## Scripts and gates

Files under `scripts/` are reference templates only. **Never** run the originals and treat that as the final result.

**Rule:** read first → adapt to the target → write into `OUTDIR` (for example `recon/`) → record `CHANGES.md`. If the template does not fit, rewrite from the methodology and borrow structure only.

| Gate | When | Reference script → OUTDIR copy | Common required edits |
|---|---|---|---|
| **A (static)** | After Phase 0, **before the first** harvest/spider run | `harvest_static.py` / `spider_mpa.py` | **Most sites can run the default regex as-is.** Change the endpoint regex, webpack/Vite `publicPath`, or MPA exclude/cookie only when the manifest or dialect does not match |
| **B (runtime)** | After Phase 2, before depth/coverage | `runtime_harvest.js` / `preload.js` + `config.json` | Cookie/localStorage keys, neutralize success value, stubs, login regex, API prefix, hash/history |

**Mandatory SPA order** (not interchangeable; phase numbers outrank "explore first, then script"):

| Step | Required | Forbidden |
|---|---|---|
| After Phase 0 | The next Bash command is `python3 OUTDIR/harvest_static.py <URL> OUTDIR` | curl/grep/Read the main entry `index-*.js` (usually >500KB) |
| Gate A | Copy the script → make small edits if needed → **run it immediately** | Extract APIs by hand first, then decide whether to harvest |
| Before Phase 1 is done | Validate artifacts with `wc -l`; on 404, fix harvest and retry | Hand-write an extract script; repeatedly grep URLs that were never downloaded |
| From Phase 1b on | grep only `OUTDIR/js/*.js` | Use the main bundle instead of harvest |

- ✅ Copy `harvest_static.py` → (optional) edit the regex → **run immediately**
- ❌ curl the main bundle → grep many times → write a temporary extract → harvest last
- **MPA:** after Phase 0, the next Bash command is `python3 OUTDIR/spider_mpa.py ...`

---

## Tool and output constraints

| Constraint | Rule |
|---|---|
| Large files | **Do not** Read/grep an `index-*.js` over 100KB into context. Batch it with OUTDIR scripts |
| grep output | Must use `\| head -20` or `-m 5`. Keep only a path summary in the conversation. Do not paste bundle fragments |
| Checks | Use `wc -l` and `ls \| wc -l`. Do not Read a whole directory |
| Regex probe | Optional, at most once, and only on a small chunk ≤50KB or on HTML. Formal static extraction is harvest |
| reference | Recipes, templates, and troubleshooting are in [reference.md](reference.md). Do not paste that text inline again |

---

## Execution roadmap

```
Phase 0 Classify + OUTDIR
  → Gate A → Phase 1 harvest (★ run immediately ★)
  → Phase 1b Parameter reverse engineering
  → Phase 2 Three auth gates → config.json
  → Gate B → Phase 3 Runtime + parameter matrix
  → Phase 4 Permission tree (when needed) → rerun Phase 3
  → Phase 5 Merge the report + insert_assets bulk-inserts every discovered service and endpoint API asset. On insert, never omit an asset already discovered
```

Check items off in order. **Do not enter the next phase until the previous item is done.**

1. [ ] **Phase 0:** initial SPA/MPA probe; create `OUTDIR` → [Phase 0](#phase-0--classification)
2. [ ] **Gate A + Phase 1:** copy the script → harvest **immediately** → validate with `wc -l` → [Phase 1](#phase-1--static)
3. [ ] **Phase 1b:** anchor-window expansion + binding layer → `param_candidates.json` → [Phase 1b](#phase-1b--parameter-reverse-engineering)
4. [ ] **Phase 2:** three auth gates → `config.json` → [Phase 2](#phase-2--three-auth-gates)
5. [ ] **Gate B:** adapt the runtime scripts → [Phase 3](#phase-3--runtime)
6. [ ] **Phase 3:** depth / coverage / both; confirm the shell was entered; parameter-trigger matrix → `param_samples.json`
7. [ ] **Phase 4** (if needed): permission tree → patch stubs → rerun Phase 3 → [Phase 4](#phase-4--permission-tree-reconstruction)
8. [ ] **Phase 5:** merge artifacts + report + `insert_assets` → [Phase 5](#phase-5--merge-and-report)

---

## Phase 0 — Classification

Fetch the entry HTML. **Create `OUTDIR`** (do not edit `scripts/` inside the skill):

- **SPA:** empty shell + `<div id=app>` + chunks → Phase 1–5
- **MPA:** SSR + `<form>`, no endpoint bundle → after gate A:

```bash
python3 recon/spider_mpa.py <BASE_URL> <OUTDIR> [--cookie "session=..."] [--max 300] [--depth 5] [--exclude "logout|delete|destroy"]
```

Artifacts: `forms.txt`, `links.txt`, `api_inline.txt`. If an SPA has forms ≈ 0 → switch to Phase 1.

---

## Phase 1 — Static

Follow [Scripts and gates](#scripts-and-gates) · [Tool and output constraints](#tool-and-output-constraints).

```bash
python3 recon/harvest_static.py <BASE_URL> <OUTDIR>
```

harvest: parse HTML `script` tags → webpack/Vite manifest → download every lazy chunk → produce `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt`.

```bash
wc -l OUTDIR/api_static.txt OUTDIR/routes.txt
ls OUTDIR/js | wc -l
```

- Chunk count vs manifest: on 404, fix harvest and retry. Do not curl chunks one by one by hand.
- If `api_static.txt` is too small → widen the endpoint regex inside OUTDIR and rerun (see reference).

### Phase 1b — Parameter reverse engineering

Paths come from Phase 1. Parameter fields need their own recon. grep rules: [Tool and output constraints](#tool-and-output-constraints).

**Done when:** for each important API you can state the field name, where it is sent, the inferred type, whether it is required, a sample value, and the confidence.

#### 1b.0 — Transport shape

| Shape | Where the parameters are | Look here first in static analysis |
|---|---|---|
| REST JSON | body + query | beside the path anchor: `(params\|data\|body)\s*:\s*\{` |
| GraphQL | `variables` | gql templates, `$page: Int` |
| Classic form | urlencoded | `<form>`, `FormData` |
| File upload | multipart | `FormData.append` |
| Path parameters | `/user/:id` | route table + `useParams` / `$route.params` |
| Encryption/signature | wrapped in `sign`/`data` | Hook the encryption function's arguments (reference, section D) |

Artifact: label each API with `transport: query|json|form|graphql|encrypted`.

#### 1b.1 — Anchor-window expansion

Anchor on a known path and expand the window to find the object that builds the payload:

```bash
grep -n '"/api/user/list"' OUTDIR/js/*.js | head -20
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' OUTDIR/js/*.js | head -20
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' OUTDIR/js/*.js | head -20
```

| Wrapper | Parameter clue |
|---|---|
| axios instance | `data` / `params` |
| Shared request helper | an interceptor injects global fields |
| OpenAPI client | generated method signature |
| React Query / SWR | the hook's second argument |
| Vue composable | composable arguments |

Type leftovers: `yup`/`zod`/rules, `Form.Item name=`, embedded Swagger.

→ `param_candidates.json`: `{ path, fields[], source: "static-callsite", confidence }`

#### 1b.2 — Binding layer

```
Form field → onFinish/handleSubmit → transform → API payload
```

| Binding source | Method |
|---|---|
| Form submit | Follow submit → transform → API |
| Table search | `getFieldsValue()` → `params` |
| Route | `:id` / `?tab=` |
| Interceptor | global `tenantId`, pagination, sign |
| Enum select | `options` → API enum values |

In the DevTools call stack, walk up from `fetch`/`XHR.send` to the function that builds the payload.

#### 1b.3 — Three payload questions (≠ Phase 2's three auth gates)

| Question | What to answer |
|---|---|
| **Assembly** | Where the payload is built, and any transform traces |
| **Validation** | required, pattern, enum |
| **Transport** | path / query / body / multipart / headers |

While on the interceptor gate (Phase 2), also read globally injected fields (Authorization, `X-Tenant-Id`, sign).

#### 1b.4 — Handoff to Phase 3

Candidate fields come from the static analysis and the binding layer. **Required / optional / conditional dependencies** require the Phase 3 parameter matrix + diff, plus Phase 5 error back-inference.

---

## Phase 2 — Three auth gates

grep inside `OUTDIR/js/` (with `head`) and write `config.json` (recipes in reference):

| Gate | Question | Keywords |
|---|---|---|
| **Render gate** | How does it decide the user is logged in? | `isLogin`, `getToken`, Cookie/localStorage |
| **Interceptor gate** | What triggers a jump to `/login`? | `response_code`, `errno`, axios interceptor |
| **Content gate** | Where do menus and permissions come from? | `menu`, `permission`, `role`, `acl`, `routes` |

Do not treat a localStorage key name as a credential. Confirm it from the chunk and the request chain.

**Exit = gate B:** write the conclusions into `config.json`, and edit `OUTDIR/runtime_harvest.js` / `preload.js`.

### Phase 2b — API observation (optional)

Use the `preload.js` inside OUTDIR to confirm session key names, Authorization, and nested API URLs:

| Config | Artifact |
|---|---|
| `recordDetail: true` | `__API_RECON_DETAIL__` |
| `observe.xhrHeaders: true` | header observation |
| `extractUrlsFromResponse: true` | child APIs inside responses |
| `observe.storageReads/cookieReads: true` | backfill config |
| `neutralizeVueRouter: true` | `__API_RECON_ROUTES__` |

On every coverage round, export `__API_RECON_LOG__`, `__API_RECON_DETAIL__`, `__API_RECON_ROUTES__`, and `__API_RECON_OBSERVE__`.

---

## Phase 3 — Runtime

Gate B must already be passed. Follow [Boundaries and prohibitions](#boundaries-and-prohibitions-agent-must-read--violation-is-out-of-scope) · the unauthenticated mock strategy.

Set `"runtimeMode"` in `config.json` to `"depth" | "coverage" | "both"` (template in reference).

### Hooks and stubs (shared by depth and coverage)

| Tier | Scope | Purpose |
|---|---|---|
| L1 exact | auth / permission / bootstrap stubs | Pass first-screen auth |
| L2 negative correction | every JSON response | not-logged-in code → success |
| L3 fallback | `/api` and similar paths that missed L1 | empty success body, to open the UI |

- **depth:** fake auth + `forward` rewrites business codes + `stubs`; walk `routes` (hash/history); artifact `runtime_api.json`
- **coverage:** inject `preload.js` at **document-start** (CDP `addScriptToEvaluateOnNewDocument`, or a userscript)

Verify: `window.__API_RECON_PRELOAD__` exists, and business paths do not bounce back to `/login`.

```bash
cd recon && npm install
node runtime_harvest.js config.json
```

### 3b — Coverage dynamic enumeration (required)

1. Main nav / sidebar — click each item and wait 1–3s for the network.
2. Tabs — `role=tab`, `.ant-tabs-tab`.
3. Tables — view / edit / detail on the first row.
4. Toolbar — export, filter, create (**avoid irreversible delete**).
5. On entering each module — merge APIs and routes.
6. SPA — controlled `pushState` for paths in `routes.txt` that are not yet covered (forbidden on an MPA).

**Parameter-trigger matrix** (required): for each module, record once per action type, and **diff the samples**:

| Action | Parameters that usually appear in addition |
|---|---|
| List first screen | pagination + default filters |
| Click search | keyword, filter |
| Advanced filter | more optional fields |
| Create/edit | the full entity |
| Bulk / export / sort | `ids[]`, `exportType`, `sortField` |

**Under stubs, the outbound body and headers are still real** — trust the request. Record them to `scan_raw.json`, `param_samples.json`, and `api_detail.json`.

- **Vue:** `neutralizeVueRouter: true` + document-start preload
- **React:** `routes.txt` + sidebar clicks + `pushState`
- **both:** 3a depth first, then 3b coverage

---

## Phase 4 — Permission-tree reconstruction

**Trigger:** module pages are blank, or every route has only bootstrap traffic (for example locale) → the content gate was not passed.

| Symptom | Meaning |
|---|---|
| Shell entry succeeded | The render gate and the interceptor gate both passed |
| Sidebar items are missing, or a click is blank | Stub shape or permission codes are incomplete |
| Every route hits the same few APIs | `v-if permission` did not pass |
| `routes.txt` is far smaller than the bundle | Complete the routes from the auth module |

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl)[^"]*"' OUTDIR/js/*.js | sort -u | head -30
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|menuList|authList' OUTDIR/js/*.js | head -20
```

Typical chain: `role_permissions` (flat codes) + `permissions/all` (tree) → `getResultTree` → `userRouteAuth[CODE].url`.

```bash
python3 recon/extract_route_map.py recon/js recon/
python3 recon/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Intermediate artifacts: `route_map.json`, `userRouteAuth.json`, `permissions_tree.json`, `*_stub.json`, `perm_codes_all.txt`.

Stub checks: the outer `response_code` matches the interceptor gate; flat codes align with the tree; `routes` covers every link in `route_map`.

After updating `config.json`, **rerun Phase 3**. On a large SPA, tune `waitUntil`, `routeTimeout`, and `perRouteMs` (see reference, sections A3 and I).

---

## Phase 5 — Merge and report

### Artifact table

| File | Phase | Contents |
|---|---|---|
| `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt` | 1 | Static bundles and paths |
| `param_candidates.json` | 1b | Static parameter-field candidates |
| `config.json` | 2 | The three gates + runtime config |
| `runtime_api.json` | 3a | Detailed depth recording (including WS/SSE) |
| `param_samples.json`, `scan_raw.json`, `api_detail.json` | 3b | Multiple samples, click log, detail |
| `route_map.json` and related files | 4 | Permission-tree intermediate files (if this phase ran) |
| `params_merged.json` | 5 | Merged parameter fields + confidence |
| `api_merged.txt` | 5 | `METHOD /path [params] [static\|runtime\|both]` |
| `site_map.json` | 5 | Routes, APIs, params, feature points, limitations |
| **insert_assets** | 5 | Write every service and endpoint asset into the asset store |

### 5b — Parameter merge

Diff from `param_samples.json`. **There is no general merge script.** Confidence rules are in reference J7 (high / medium / low / pending trigger).

### 5c — Error back-inference

Within the authorization scope, you may send an incomplete request and read the 400 (**this is parameter recon, not vulnerability testing**): `field 'x' is required`, enum errors, and similar. Watch for a `data` wrapper, `variables`, and pre-encryption `bizData`.

The report must state: runtimeMode, static and runtime API counts, parameter confidence, uncovered modules, and a `CHANGES.md` summary of changes relative to the reference scripts.

Suggested `site_map.json` shape:

```json
{
  "site": "https://example.com",
  "runtimeMode": "both",
  "appType": "vue-spa",
  "routeGuardStrategy": ["nav-neutralize", "L1-auth", "L2-patch", "forward"],
  "apisFromStatic": [],
  "apisFromRuntime": [],
  "apis": [],
  "params": [{ "method": "POST", "path": "/api/user/list", "transport": "json", "fields": [] }],
  "frontendRoutes": [],
  "routesVerifiedByClick": [],
  "featuresTriggered": [],
  "limitations": ""
}
```

More fields and grep recipes: [reference.md](reference.md).

---

## General notes

- **Framework-agnostic:** webpack, Vite, and Angular lazy-load the same way.
- **Transports:** REST/JSON, GraphQL, WebSocket, SSE. gRPC-web is out of scope.
- **SSR:** client `fetch` can be recorded. RSC and Server Actions cannot be fully enumerated.
- **Blind spots:** JSVMP, WASM, and strong HMAC/mTLS checks → stay on static analysis and state the limitation.
- **Parameter blind spots:** conditional linkage, hidden params, and WASM payload assembly → mark them "pending trigger" or "unreachable".
- **Static analysis is the safety net:** when runtime is blocked, static analysis can still enumerate endpoints.

---

## Additional resources

- Grep recipes, the `config.json` template, troubleshooting, hooks, parameter reverse engineering (section J), and the site_map template: **[reference.md](reference.md)**
- Reference script paths are in the [Scripts and gates](#scripts-and-gates) table
