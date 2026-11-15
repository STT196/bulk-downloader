# Downloader UI Mock Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Render a local browser mock for selecting drama episodes, subtitle language, and an automatic output folder.

**Architecture:** A single static HTML page with CSS and vanilla JavaScript. Sample fetch data populates the episode list; selection and folder preview are local state only.

**Tech Stack:** HTML, CSS, vanilla JavaScript.

**Spec:** `docs/superpowers/specs/2026-11-16-downloader-ui-mock.md`

## Global Constraints

- Use sample data only.
- Keep the mock local and dependency-free.
- Preserve the future shared-core boundary for CLI and desktop clients.

---

### Task 1: Build the mock page

**Files:**
- Create: `index.html`
- Test: `test-ui.ps1`

**Interfaces:**
- Consumes: URL input and local UI events.
- Produces: rendered drama metadata, episode selection, subtitle choice, folder preview, and mock queue status.

- [ ] **Step 1: Write the smoke test**

```powershell
$html = Get-Content -Raw index.html
if ($html -notmatch 'Fetch Episodes') { throw 'missing fetch control' }
if ($html -notmatch 'Select all') { throw 'missing select-all control' }
if ($html -notmatch 'Guardians of the Dafeng') { throw 'missing sample drama' }
if ($html -notmatch 'Blossom in Darkness') { throw 'missing second sample drama' }
if ($html -notmatch 'blossom-in-darkness') { throw 'missing second sample URL' }
if ($html -notmatch 'new URL') { throw 'missing domain-aware URL parsing' }
```

- [ ] **Step 2: Run the smoke test to verify it fails**

Run: `./test-ui.ps1`
Expected: FAIL because `index.html` does not exist.

- [ ] **Step 3: Implement the static mock**

Create `index.html` containing the form, sample episode grid, subtitle selector, output folder preview, responsive styles, and local JavaScript for domain-aware URL parsing, fetch, select-all, selection count, and queue preview.

- [ ] **Step 4: Run the smoke test to verify it passes**

Run: `./test-ui.ps1`
Expected: PASS with no output.

- [ ] **Step 5: Serve and inspect the page**

Run: `python -m http.server 4173`
Open: `http://127.0.0.1:4173/`
Expected: the mock displays the sample drama and responds to Fetch Episodes, Select all, subtitle selection, and output folder changes.
