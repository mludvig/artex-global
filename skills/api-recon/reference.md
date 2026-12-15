# api-recon — Reference

Grep recipes, the `config.json` template, and troubleshooting. Run every grep against the `js/` directory. If a bundle is a single line, run `js-beautify` or `sed 's/}/}\n/g'` first. A raw grep with a context window is usually enough.

## Script notes

Every file under `scripts/` is a **reference template**. Adapt it to the target site before you run it. Typical edit points:

| Script | Common items to adjust |
|---|---|
| `harvest_static.py` | endpoint regex, webpack/Vite manifest parsing, micro-frontend publicPath, retries/concurrency |
| `runtime_harvest.js` | neutralize field names and success value, stub match rules and body shape, where `routes` come from, WS recording, `waitUntil` / `routeTimeout` / `proxy` |
| `preload.js` | `loginPathRe`, L1 stubs, `neutralize.fields`, `apiPattern`, whether L3 is enabled, `recordDetail`, `observe.*`, `neutralizeVueRouter` |
| `spider_mpa.py` | `--exclude` destructive links, cookie, depth/max, same-origin filter |
| `extract_route_map.py` | `routeMap` / `routeLink` regex, KEY naming pattern |
| `build_perm_tree.py` | `userRouteAuth` parsing, `ROOTS` / `PREFIX_PARENT` hierarchy heuristics, outer stub field names |
| `config.json` | the single entry point for every site-specific parameter above |

Put the adjusted files in the task working directory (for example `recon/`). In the report, state the concrete changes relative to the reference scripts.

---

## A. Reverse the three gates

### A1. Render gate — "How does it decide the user is logged in?"

```bash
grep -rhoaE '.{0,40}(isLogin|isAuthenticated|loggedIn|hasLogin|requireAuth)\b.{0,80}' js | head
grep -rhoaE 'function (getUser|getToken|getAuth)[0-9]?\([^)]*\)\{.{0,200}' js | head
grep -rhoaE '(localStorage|sessionStorage)\.getItem\("[^"]+"\)' js | sort -u
grep -rhoaE '(Cookies?|cookie)\.(get|load)\("[^"]+"\)' js | sort -u
grep -rhoaE '\batob\(|JSON\.parse\(|jwt|decode' js | head
```

Find the chain `isLogin = f(getUser())` → `getUser = decode(storage.read(KEY))`. Determine the **storage key**, the **container** (Cookie vs localStorage), and the **encoding**:

| Encoding | How to forge it in config |
|---|---|
| Plain string / `"1"` / token | `"value": "anything-truthy"` |
| `JSON.parse(x)` | `"value": "json:{\"id\":1,\"username\":\"admin\"}"` |
| `JSON.parse(atob(x))` | `"value": "b64json:{\"id\":1,\"username\":\"admin\"}"` |
| JWT | an unsigned / `alg:none` JWT, or a JWT signed with a key found in the bundle |
| Encrypted (SM2/AES/RSA) | Find a hardcoded key. If the render gate only needs a decodable blob, forge one. Otherwise fall back to static analysis |

→ Write `cookies` / `localStorage`.

### A2. Interceptor gate — "What triggers a jump to /login?"

```bash
grep -rhoaE '.{0,60}(interceptors\.response|axios|request\.use).{0,120}' js | head
grep -rhoaE '.{0,40}(response_code|errcode|errno|\bcode\b|\bret\b|\bstatus\b)\s*[=!]==?\s*[\-0-9]{1,4}.{0,60}' js | head -20
grep -rhoaE '.{0,40}(未登录|请重新登录|登录已过期|unauthorized|登录失效|授权|token.{0,10}invalid).{0,40}' js | head
grep -rhoaE '.{0,30}(location\.href|router\.(push|replace)|navigate)\([^)]*login[^)]*\)' js | head
```

Determine the **field name**, the **success value** (usually `0` or `200`), and the **failure values that trigger a redirect**. Verify with a junk session:

```bash
curl -sk -X POST -H 'Cookie: <fakekey>=junk' https://target/api/<protected> -d '{}' -H 'Content-Type: application/json'
```

→ Write `neutralize.fields` + `neutralize.success`.

### A3. Content gate — "Where do menus and permissions come from?"

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl|resource|nav)[^"]*"' js | sort -u
grep -rhoaE '.{0,30}(menus|permissions|menuList|routeList|authList|role_permissions)\b.{0,120}' js | head
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|hasPermission|checkAuth' js | head
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head
```

**Two data layers** (common in enterprise admin consoles):

| API | Typical payload | Consumer |
|---|---|---|
| `.../role_permissions` | `{ permissions: string[], role_type }` | route guards, button-level ACL |
| `.../permissions/all` | `tree[{ code, position, children }]` | sidebar menu rendering |
| in-bundle `userRouteAuth` | `{ CODE: { url, name? } }` | code → frontend path |
| in-bundle `routeMap` | `{ KEY: { name, link } }` | alias resolution (webpack `o.DASHBOARD`) |

Read the consumer code and confirm how `getResultTree(tree, permissions)` filters, and which field `v-if` / `hasAuth(code)` checks.

**Manual forge** (small sites): build a permissive payload → `stubs`.

**Full permission-tree reconstruction** (large sites, where the sidebar or submodules are still blank): see **section I**.

---

## B. config.json template

```json
{
  "baseUrl": "https://target/",
  "runtimeMode": "both",
  "chromium": "/usr/bin/chromium",

  "cookies": [
    { "name": "auth", "value": "b64json:{\"id\":1,\"username\":\"admin\",\"role\":\"admin\",\"func\":{},\"permissions\":[\"*\"]}" }
  ],
  "localStorage": { "token": "faketoken", "isLogin": "1" },

  "neutralize": {
    "fields": ["response_code", "code", "errno", "ret", "status"],
    "success": 0,
    "flags": { "success": true, "message": "ok" }
  },
  "forward": true,
  "loginUrlPattern": "/login",
  "apiPattern": "/api/|/rest/|/graphql",

  "mockTier": "L1+L2",
  "recordDetail": true,
  "observe": {
    "storageReads": false,
    "cookieReads": false,
    "xhrHeaders": true
  },
  "neutralizeVueRouter": true,
  "stubs": [
    {
      "match": "permissions/all|/menu|role_permissions",
      "body": {
        "response_code": 0, "code": 0,
        "data": {
          "permissions": ["*"],
          "menus": [
            { "name": "dashboard", "path": "/dashboard", "show": true, "children": [] },
            { "name": "alert", "path": "/alert", "show": true, "children": [] }
          ]
        }
      }
    }
  ],

  "explore": {
    "clickTabs": true,
    "clickTables": true,
    "pushStateFallback": true,
    "maxMenuItems": 50
  },

  "routes": ["/dashboard", "/alert", "/asset", "/device", "/report", "/config", "/system"],
  "waitMs": 1500, "perRouteMs": 900, "headless": true,
  "waitUntil": "domcontentloaded",
  "routeTimeout": 12000,
  "proxy": "",

  "captureResponses": true, "recordWs": true, "respMax": 600
}
```

Field notes:

- `runtimeMode`: `depth` (Puppeteer), `coverage` (browser MCP), `both`
- `cookies[].value` prefixes: `b64json:` → base64(JSON); `json:` → raw JSON; no prefix → literal
- `forward: true` forwards the real request and rewrites code fields; `false` is a fully offline stub
- `mockTier`: tiers that preload enables in coverage mode, for example `L1+L2` or `L1+L2+L3`
- `routes` comes from `routes.txt`. After the menu is forged, the harness appends `<a href>` entries automatically
- `captureResponses` / `recordWs` apply to depth mode only
- `waitUntil`: use `domcontentloaded` for a large SPA. Do not use `networkidle2`; it hangs
- `routeTimeout`: per-route `page.goto` timeout, in milliseconds
- `proxy`: Puppeteer `--proxy-server`. You may also set `HTTP_PROXY` / `HTTPS_PROXY`

### B1. Dual-stub template (role_permissions + permissions/all)

```json
"stubs": [
  {
    "match": "role_permissions",
    "body": {
      "response_code": 0,
      "data": {
        "permissions": ["MONITOR", "MONITOR_ALERT", "THREAT", "ASSETS_RISK"],
        "role_type": "SUPER_ADMIN"
      }
    }
  },
  {
    "match": "permissions/all",
    "body": {
      "response_code": 0,
      "data": [
        {
          "code": "MONITOR",
          "position": 1,
          "children": [
            { "code": "MONITOR_ALERT", "position": 1, "children": [] }
          ]
        }
      ]
    }
  }
]
```

The outer field names (`response_code` / `code` / `data`) must match the A2 interceptor gate. `permissions` must cover every leaf code in the tree.

---

## C. Coverage mode: preload config

Edit the `CONFIG` object at the top of `scripts/preload.js`, or replace it before the CDP injection:

```javascript
const CONFIG = {
  loginPathRe: /\/(login|signin)(\/|$|\?)/i,
  mockTier: 'L1+L2',
  forward: true,
  recordDetail: true,
  extractUrlsFromResponse: true,
  neutralizeVueRouter: true,
  observe: { storageReads: false, cookieReads: false, xhrHeaders: true },
  neutralize: { fields: ['response_code', 'code'], success: 0 },
  stubs: [ /* same stubs as config.json */ ],
  apiPattern: /\/(api|apis|v\d+|dev|internal|graphql)\//i,
};
```

Verify: `window.__API_RECON_PRELOAD__ === true` and the pathname stays stable.

Export the recorded results:

```javascript
JSON.stringify({
  apis: [...window.__API_RECON_LOG__],
  detail: window.__API_RECON_DETAIL__,
  routes: [...(window.__API_RECON_ROUTES__ || [])],
  observe: window.__API_RECON_OBSERVE__,
}, null, 2)
```

---

## D. preload / runtime hook capabilities

Hook capabilities built into preload (coverage) and runtime_harvest (depth), and what they cover:

| Hook capability | Value for API discovery | Coverage |
|---|---|---|
| Hook fetch / XHR.open | Record the request URL and method | ✅ `recordDetail` + `__API_RECON_LOG__` |
| Hook XHR.setRequestHeader | Discover Authorization and other headers | ✅ `observe.xhrHeaders` |
| Hook localStorage / cookie reads | Confirm session key names | ⚠️ optional `observe.storageReads/cookieReads` |
| Vue: read routes | Fill in frontendRoutes | ✅ `__API_RECON_ROUTES__` (routes already loaded) |
| Neutralize Vue route guards / block the login redirect | Open modules so they fire APIs | ✅ `neutralizeVueRouter` + native-redirect neutralization |
| React: read routes | Fill in routes | ⚠️ static analysis + clicks; no dedicated hook |
| Block navigation (login path) | Stay on the page and keep analyzing | ⚠️ block the login path only. Do not block business navigation |
| Hook a crypto library (CryptoJS/SM and similar) | Turn encrypted parameters into a plaintext API body | ❌ Hook the encryption function's arguments by hand. Write the conclusion into config |
| Anti-debug bypass | Otherwise runtime records no APIs | ❌ Handle it by hand. Static analysis still works |

---

## E. Endpoint extraction regex (when static results are too few)

Widen `extract_endpoints` in `harvest_static.py`, or run it by hand:

```bash
grep -rhoaE '"/[a-z][A-Za-z0-9_/\-]{3,}"' js | sort -u
grep -rhoaE '/api/[a-zA-Z0-9_./-]+' js | sort -u
```

---

## F. Troubleshooting

| Symptom | Cause → fix |
|---|---|
| Very few static APIs | The endpoint dialect does not match → widen the regex (section D) |
| Chunk count ≪ manifest | CSS-only chunks, or chunks that were never deployed; 404s were already retried |
| Runtime still shows the login page | The render gate is wrong → recheck A1: key name, container, encoding, domain |
| Shell entered, but modules are blank | Content gate → forge the menu (A3). `routes` paths may be wrong |
| Every route has only bootstrap/locale | Permission codes are incomplete → permission-tree reconstruction in section I. Check the dual stub `role_permissions` + `permissions/all` |
| The sidebar has items, but child pages are blank | The tree is missing intermediate nodes, or codes do not match `userRouteAuth` |
| Every API redirects to login | Interceptor gate → confirm `neutralize`. Nested fields need the walk logic extended |
| WS frame count is 0 | Subscribe happens only after user interaction. Increase `perRouteMs` |
| Response body is empty | A real response exists only when `forward: true` |
| Chromium is missing | Install chromium, or set `config.chromium` / `CHROMIUM` |
| Many mocks, and it still returns to login | The hook is too late, or the `location.href` setter is missing → document-start + preload |
| Every list is empty | An empty array from L3 is normal. Keep clicking tabs, settings, and detail |
| A Redux action was mistaken for a route | Filter out internal paths that contain get/set/change/clear/toggle/upload |
| Vue still jumps to login | preload is not document-start → change the injection timing. Or, when `neutralizeVueRouter: false`, clear the guards by hand |
| The response contains URLs that never entered the log | Turn on `extractUrlsFromResponse`, or extract them by hand from `__API_RECON_DETAIL__` |
| The Authorization header name is unknown | Turn on `observe.xhrHeaders`, or inspect the request headers in DevTools |
| Runtime is extremely slow or times out | Set `waitUntil: domcontentloaded`. Lower `routeTimeout`. Do not use `networkidle2` |
| Proxy connection failed | Check `proxy` and the environment variables. The Puppeteer and curl proxy ports must match |

---

## G. Hardened targets

When the server checks the session step by step (a signed cookie you cannot forge, or a server-rendered menu you cannot stub), runtime gets stuck at the shell. Expected behavior:

- **Static analysis is enough to enumerate endpoints** — the module paths are in the code.
- If authorization allows it, run the same harness with a **real session**: `forward: true`, no neutralize, and capture the real methods, params, and responses.

---

## H. Single-task checklist

1. Confirm the authorization scope.
2. **Read** `scripts/harvest_static.py` → adapt it to the target → run it → review `api_static.txt` and `routes.txt`.
3. **Phase 1b:** path anchor-window expansion + binding layer → `param_candidates.json` (section J).
4. Reverse A1/A2/A3 → write a site-specific `config.json`.
5. **Read and adapt** `runtime_harvest.js` / `preload.js`, then run them.
6. `runtimeMode=depth`: `npm install` → run the adapted harvest script.
7. `runtimeMode=coverage/both`: inject the adapted preload at document-start → browser MCP dynamic enumeration + the **parameter-trigger matrix**.
8. Modules do not render → **section I, permission-tree reconstruction** → patch stubs → rerun.
9. Multi-sample parameter diff + error back-inference → `params_merged.json`.
10. Merge → `site_map.json` + `api_merged.txt`. Honestly label coverage, gaps, and script change points.

---

## I. Permission-tree reconstruction (Phase 4 in depth)

Use this when a simple forged `menus: [{ path, show: true }]` has no effect and submodules still do not mount.

### I1. Locate the auth module

```bash
grep -l 'userRouteAuth' js/*.js
grep -l 'routeMap\|routeLink' js/*.js
grep -rhoaE 'getResultTree|role_permissions|permissions/all' js | head
```

Record the **permission API path**, the **response field names**, and the **consumer chunk filename**.

### I2. Extract routeMap

```bash
python3 scripts/extract_route_map.py recon/js recon/
# produces recon/route_map.json
```

If you see `[!] no routeMap pattern found`, widen the regex in `extract_route_map.py`, or grep by hand:

```bash
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head -20
```

### I3. Build the permission tree and the stubs

```bash
python3 scripts/build_perm_tree.py recon/js recon/ --config recon/config.json
```

What the script does:

1. Parse `userRouteAuth={MONITOR:{url:...},...}` (including webpack aliases such as `He=o.DASHBOARD`).
2. Use `route_map.json` to resolve each alias to a real path.
3. Infer the parent from the code prefix (`MONITOR_ALERT` → `MONITOR`).
4. Write `permissions_tree.json`, `permissions_all_stub.json`, and `role_permissions_stub.json`.
5. With `--config`, write `stubs` and the extended `routes` into `config.json` automatically.

**Adapt these to the target** (at the top of the script):

- `DEFAULT_ROOTS`: the list of top-level module codes
- `DEFAULT_PREFIX_PARENT`: the `PREFIX_` → parent mapping
- `DEFAULT_EXTRA_PARENT`: orphan nodes that are not a prefix relationship

### I4. Check stub consistency

```bash
# permissions count should be ≈ the number of userRouteAuth entries
wc -l recon/perm_codes_all.txt
# routes should cover every link in route_map
python3 -c "import json; m=json.load(open('recon/route_map.json')); r=set(json.load(open('recon/config.json'))['routes']); print('missing', [v['link'] for v in m.values() if v['link'] not in r])"
```

### I5. Rerun runtime and compare

```bash
node recon/runtime_harvest.js recon/config.json
# Compare runtime_api.json entry counts before and after the forge; check whether module APIs such as /attack and /asset appear
```

| Before the forge | After the forge (success) |
|---|---|
| The same 3–5 bootstrap calls on every route | Different routes fire different module APIs |
| Only `/api/locale/language` | Module endpoints such as `/api/web/...` appear |
| A handful of routes in `routes.txt` | `routes` has 80–110+ entries from route_map |

### I6. If it still fails

- **coverage mode:** click the sidebar and the tabs. Permission gating may send the request only after interaction.
- **stub fields:** compare the nesting of the real API (curl + a real session) with the stub.
- **extra guards:** grep `hasPermission|checkRole|func.` and other button-level checks, then extend `role_permissions.permissions`.
- **static fallback:** module API paths are still in `api_static.txt`. Runtime only adds METHOD and body. Keep parameters in `param_candidates.json` plus the samples already recorded.

---

## J. Parameter reverse engineering (Phase 1b / 5b / 5c)

**A methodology, not a general-purpose script.** Find paths with regex. Find parameters with anchor-window expansion + the UI binding chain + multi-sample diff + error back-inference.

### J1. Anchor-window expansion — from a path to the object that builds the payload

```bash
# Anchor on a path known from Phase 1
grep -n '"/api/user/list"' js/*.js
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' js | head
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' js | head
grep -rhoaE '(get|post|put|delete|patch)\([^,]+,\s*\{' js | head
```

### J2. Wrapper layer and transport shape

```bash
# axios / shared request helper
grep -rhoaE '(axios|request)\.(get|post|put|delete|patch)\(' js | head
grep -rhoaE 'interceptors\.(request|response)' js | head

# GraphQL
grep -rhoaE '(query|mutation)\s+\w+|gql`|graphql\(' js | head
grep -rhoaE '\$[a-zA-Z_]+\s*:\s*(Int|String|Boolean|\[)' js | head

# FormData / multipart
grep -rhoaE 'FormData|\.append\(' js | head

# Path parameters
grep -rhoaE 'path:\s*"/[^"]*:[^"]+"' js | head
grep -rhoaE 'useParams|route\.params|\$route\.params' js | head
```

### J3. Validation gate — required / format / enum

```bash
grep -rhoaE '(required|message|pattern|enum|validator)\s*:' js | head
grep -rhoaE 'yup\.|zod\.|async-validator|Form\.Item|a-form-item|el-form-item' js | head
grep -rhoaE 'rules\s*:\s*\[|name:\s*["\'][a-zA-Z_]+["\']' js | head
grep -rhoaE 'label.*value|options\s*:\s*\[' js | head
```

### J4. Binding layer — form → API

```bash
grep -rhoaE 'onFinish|handleSubmit|getFieldsValue|validateFields' js | head
grep -rhoaE '(pick|omit|transform|dayjs|moment)\(' js | head
```

Runtime fill-in: DevTools → Network → the request → **Initiator** (call stack). Walk up from `fetch` / `send` to the function that builds the payload.

### J5. Encrypted parameters

```bash
grep -rhoaE 'encrypt|decrypt|sign|CryptoJS|sm2|sm3|sm4|RSA|AES' js | head
```

**Do not guess fields on top of ciphertext.** Hook the encryption function's **arguments** and record the plaintext payload before encryption. Write the conclusion into `config.json` / `param_candidates.json`.

### J6. Parameter-trigger matrix (required in Phase 3)

For each module, record once per action and diff the request body and query:

| Action | Watch for |
|---|---|
| List first screen | pagination defaults |
| Search | keyword, filters |
| Advanced filter | optional fields |
| Create/edit | the full entity |
| Bulk / export | `ids[]`, `exportType` |
| Sort / paginate | `sortField`, `order` |

Artifact `param_samples.json`: `[{ "path", "method", "action": "search", "body", "query", "headers" }]`

### J7. Confidence rules

| Confidence | Condition |
|---|---|
| **High** | A static callsite plus runtime agreement across 2 or more samples |
| **Medium** | Static only, or only one runtime hit |
| **Low** | Back-inferred from a response or an error, and not verified a second time |
| **Pending trigger** | The field is known from static analysis, but the UI or the permission path never reached it |

### J8. Quick setup by scenario

| Scenario | Order |
|---|---|
| REST list page | J1 payload object → J6 four diffs → J3 rules |
| Create/edit form | J3 form `name` → J4 submit chain → submit at runtime and leave fields blank on purpose to see the 400 |
| GraphQL | J2 `variables` declarations → at runtime, record `variables` for each operation |
| Encrypted body | J5 hook the arguments → the fields before encryption are the real params |

### J9. Mapping onto api-recon phases

| api-recon | Parameter recon |
|---|---|
| Phase 1 static | J1 anchor-window expansion |
| Phase 2 A2 interceptor | Globally injected fields (`tenantId`, sign) |
| Phase 3 runtime | J6 trigger matrix + `param_samples.json` |
| Phase 4 permission tree | Different modules have different forms → the full field set fires only when permissions are sufficient |
| Phase 5 merge | `params_merged.json` + confidence. Do not decide required vs optional from a single sample |

### J10. Troubleshooting

| Symptom | What to do |
|---|---|
| Static analysis has the field name, but runtime never shows it | Mark it "pending trigger". Finish the permission tree, click advanced filters, and try each option of a linked select |
| The same path has different body shapes | Normal. Record one entry per `action`. Do not force-merge the schemas |
| The stub response is fake, but you still want the params | **Read the outbound request** body and headers. Do not back-infer params from the stub response |
| A 400 names a nested field | Watch the outer wrapper: `data` / `bizData` / `variables` |
| GraphQL shows only the operation name | Expand the `variables` JSON. In static analysis, find `$var: Type` |

---
