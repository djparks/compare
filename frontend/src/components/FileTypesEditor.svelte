<script lang="ts">
  // Edits the list of file types (rule sets by file name) in Settings. The
  // first type whose patterns match a file name applies.
  import type { CompareOptions, FileType } from "../lib/types";

  let { types = $bindable(), defaults }: { types: FileType[]; defaults: () => Promise<FileType[]> } = $props();

  const GRAMMARS: [string, string][] = [
    ["", "None (plain text)"],
    ["c", "C-like (// and /* */)"],
    ["go", "Go"],
    ["python", "Python"],
    ["hash", "# comments (shell, YAML…)"],
    ["sql", "SQL (-- and /* */)"],
    ["css", "CSS (/* */)"],
    ["xml", "XML/HTML (<!-- -->)"],
    ["json", "JSON"],
  ];
  const ENCODINGS = ["", "UTF-8", "UTF-16LE", "UTF-16BE", "Windows-1252", "ISO-8859-1"];
  const IGNORE: [keyof CompareOptions, string][] = [
    ["ignoreCase", "Case"],
    ["ignoreSpaceChange", "Amount of whitespace"],
    ["ignoreAllSpace", "All whitespace"],
    ["ignoreLeadingSpace", "Leading whitespace"],
    ["ignoreTrailingSpace", "Trailing whitespace"],
    ["ignoreBlankLines", "Blank lines"],
    ["ignoreLineEndings", "Line endings"],
  ];
  const NO_IGNORE: CompareOptions = {
    ignoreCase: false,
    ignoreLeadingSpace: false,
    ignoreTrailingSpace: false,
    ignoreSpaceChange: false,
    ignoreAllSpace: false,
    ignoreBlankLines: false,
    ignoreLineEndings: false,
  };

  let open = $state<number>(-1);

  function setPatterns(t: FileType, s: string) {
    t.patterns = s
      .split(/[,;]/)
      .map((p) => p.trim())
      .filter(Boolean);
  }

  function move(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= types.length) return;
    const next = [...types];
    [next[i], next[j]] = [next[j]!, next[i]!];
    types = next;
    if (open === i) open = j;
  }

  function add() {
    types = [...types, { name: "New type", patterns: [], grammar: "", commentsUnimportant: false, tabWidth: 0, encoding: "", compare: null }];
    open = types.length - 1;
  }
</script>

<div class="types">
  {#each types as t, i (i)}
    <div class="type" class:open={open === i}>
      <div class="head">
        <button type="button" class="icon twisty" aria-expanded={open === i} aria-label="Edit {t.name}"
          onclick={() => (open = open === i ? -1 : i)}>{open === i ? "▾" : "▸"}</button>
        <input type="text" class="name" bind:value={t.name} aria-label="Type name" />
        <input type="text" class="patterns" value={t.patterns.join(", ")} spellcheck="false" aria-label="{t.name} file name patterns"
          placeholder="*.ext, Name" onchange={(e) => setPatterns(t, (e.currentTarget as HTMLInputElement).value)} />
        <button type="button" class="icon" title="Move up (earlier types win)" aria-label="Move {t.name} up" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
        <button type="button" class="icon" title="Remove" aria-label="Remove {t.name}" onclick={() => (types = types.filter((_, j) => j !== i))}>×</button>
      </div>
      {#if open === i}
        <div class="body">
          <label>
            Comments and strings
            <select bind:value={t.grammar}>
              {#each GRAMMARS as [v, l] (v)}<option value={v}>{l}</option>{/each}
            </select>
          </label>
          <label class="check">
            <input type="checkbox" bind:checked={t.commentsUnimportant} disabled={!t.grammar || t.grammar === "json"} />
            Differences in comments are unimportant
          </label>
          <label>
            Tab width
            <input type="number" min="0" max="16" bind:value={t.tabWidth} title="0 uses the tab width above" />
          </label>
          <label>
            Encoding (non-Unicode files)
            <select bind:value={t.encoding}>
              {#each ENCODINGS as e (e)}<option value={e}>{e || "Default"}</option>{/each}
            </select>
          </label>
          <label class="check">
            <input type="checkbox" checked={t.compare !== null}
              onchange={(e) => (t.compare = (e.currentTarget as HTMLInputElement).checked ? { ...NO_IGNORE } : null)} />
            Its own compare options
          </label>
          {#if t.compare}
            <div class="ignore">
              {#each IGNORE as [key, label] (key)}
                <label class="check"><input type="checkbox" bind:checked={t.compare[key]} /> Ignore {label.toLowerCase()}</label>
              {/each}
            </div>
          {/if}
        </div>
      {/if}
    </div>
  {/each}
  <div class="actions">
    <button type="button" onclick={add}>+ Add Type</button>
    <button type="button" onclick={async () => ((types = await defaults()), (open = -1))}>Reset to Built-in Types</button>
  </div>
</div>

<style>
  .types {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .type {
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .type.open {
    border-color: var(--accent);
  }
  .head {
    display: flex;
    gap: 6px;
    align-items: center;
    padding: 3px 4px;
  }
  .name {
    width: 170px;
    flex: none;
  }
  .patterns {
    flex: 1;
    min-width: 0;
    font-family: var(--code-font);
    font-size: 12px;
  }
  .twisty {
    width: 22px;
    color: var(--muted);
  }
  .body {
    padding: 4px 10px 10px 32px;
    display: grid;
    gap: 6px;
  }
  label {
    display: grid;
    grid-template-columns: 180px 1fr;
    align-items: center;
    gap: 8px;
  }
  label.check {
    display: flex;
  }
  .ignore {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px 12px;
    padding-left: 22px;
  }
  input[type="number"] {
    width: 80px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 8px;
  }
  .actions {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
</style>
