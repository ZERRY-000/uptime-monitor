---
name: html-docs
description: Generate a readable HTML doc (Thai + English) for one Go source file in this repo, explaining every function, constant and variable with highlighted snippets. Use when asked to document / write docs / explain a file "as html" or "like docs/backend/queue/queue.html", or via /html-docs <path-to-go-file>.
---

# html-docs

Turns one Go file (e.g. `backend/internal/middleware/auth.go`) into two standalone HTML pages:

- `docs/backend/<package>/<file>.html` (Thai, `lang="th"`)
- `docs/backend/<package>/<file>.en.html` (English, `lang="en"`)

built from two fragments kept in the repo so the pages can be rebuilt when the code changes:

- `docs/_src/backend/<package>/<file>.th.html`
- `docs/_src/backend/<package>/<file>.en.html`

`<package>` is the folder under `backend/internal/` (or under `backend/` for `cmd`, `config`), `<file>` is the Go file name without `.go`.
Reference result: `docs/backend/queue/queue.html` (fragments in `docs/_src/backend/queue/`). Match it.
A resource with several layers (model, repository, service, handler) gets one page pair per file, each in its own `<package>/` folder, mirroring `backend/internal/`.

## Steps

1. Read the whole Go file with line numbers. Also read the files that use its exported names (Grep), so the usage examples are real code.
2. Write the two fragments in `docs/_src/backend/<package>/` (not the scratchpad, which is lost after the session): the content that goes inside `<main>`, following the structure below and the slots in `template.html`. Start each with a config comment and use placeholders for code, so snippets are copied verbatim from the source instead of retyped:
   ```
   <!--config {"lang": "th", "title": "handler/category.go", "documented": ["bindCategory"], "pkgs": ["echo", "http"]} -->
   {{legend}}                                              color legend, once, before the first snippet
   {{pre:backend/internal/handler/category.go:33-35}}      plain snippet
   {{code:backend/internal/handler/category.go:37-51:s1=39-42,s2=43-46}}   step snippet, ranges in file line numbers
   ```
3. Build each page from the repo root, e.g. `node .claude/skills/html-docs/build.js docs/_src/backend/handler/category.th.html docs/backend/handler/category.html` (and the `.en` pair). It wraps the fragment in `template.html` and fills `lang`, `title` and the script constants. Don't edit the generated pages by hand; change the fragment and rebuild. Hand-written HTML (not via build.js) is fine only for a one-off fix.
4. Check (see below), then tell the user the paths.

Shell snippets (curl) and JSON go straight in the fragment as `<pre><code>…</code></pre>` (escape `<` `>` `&`). If line numbers move after a code change, update the ranges and rebuild.

## Page content, top to bottom

1. **Header**: `<h1>` file path, a `.sub` line with the full path and a link to the other language (`auth.en.html` ↔ `auth.html`), then 1–2 sentences on what the file does and where it is used.
2. **Contents** (`nav.toc#top`): one `<li>` per documented name. The link text is the full signature in `<code>` (e.g. `UserID(c *echo.Context) uuid.UUID`, `const userIDKey = "userID"`), followed by `<span class="desc">` with one short sentence. Last item: usage examples.
3. **One `<h2 id="<Name>">` per function / method / const group / type**, in source order, with a `↑` link back to `#top`. Each section has:
   - a short paragraph on what it does and what it returns;
   - the snippet, copied **verbatim** from the source (tabs kept, `<` `>` `&` escaped as `&lt;` `&gt;` `&amp;`), with comments wrapped in `<span class="c">`;
   - if the function has distinct steps (validate → parse → store …): use the `.code` block (one `<div>` per line, empty line = `<div></div>`), mark each step's lines with `class="s1"`…`"s4"` (max 4; merge small steps), and add an `ol.steps` list with the same `s1`… classes and `.badge` numbers. Put status codes / error messages in the step text (`<span class="err">401</span>`);
   - otherwise a plain `<pre><code class="go">`;
   - a table of parameters and local variables (Name | What it is);
   - a table of notable options / flags passed to library calls, if any;
   - a `.note` for gotchas (zero values, must be called after X, etc.).
4. **Usage examples** (`h2#examples`): 2–3 real snippets from the callers found in step 1 (router, handler, curl). Go snippets use `<pre><code class="go">`; shell snippets use plain `<pre><code>` (no highlighting).
5. The **legend** (`.legend`) appears once, right before the first snippet.

## Config (fragment) → script constants

- `documented` → `DOCUMENTED`: names that have their own `h2` id (or an extra `<a id="X"></a>` inside an `h2` for a second name in the same section, e.g. a const pair or a type + its constructor). Uses of these names inside snippets become links. Leave out names that also appear as a different thing in the snippets (e.g. handler method `List` vs `h.svc.List`), or the link would go to the wrong section.
- `pkgs` → `PKGS`: package names used in the snippets (`echo`, `jwt`, `uuid`, `http`, `strings`, `pgx`, `model`, `repository`, `service`, `middleware`, `appmw` …). Only these get the package color, and `pkg.Upper` becomes a type color.
- `lang` → `LINK_TITLE`: `'ไปที่ '` for `th`, `'Go to '` for `en`.

## Writing

- Thai page: Thai prose; keep code names, error messages, HTTP codes and technical terms (middleware, handler, context, token) in English as they appear in code.
- English page: same content, plain English. Translate everything, including table headers and the `↑` link text (`↑ สารบัญ` → `↑ Contents`).
- Short sentences. Describe what the code does now; don't invent behavior the code doesn't have.

## Check before finishing

- Every snippet matches the source exactly (build.js copies by line range; check the ranges cover whole functions).
- Script parses: extract the `<script>` body to the scratchpad and run `node --check` on it.
- English page has no Thai left except the language-switch link: test each line with node and `/[฀-๿]/` (Git Bash `grep '[ก-๙]'` also matches arrows like ↑ →, so don't trust it).
- Every `href="#X"` has a matching `id="X"`, and every name in `DOCUMENTED` has an `h2` id.
- If a doc already exists for the file, update it in place (keep both languages in sync) instead of making a new one.
