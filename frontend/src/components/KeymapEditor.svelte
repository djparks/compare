<script lang="ts">
  // Settings › Keyboard: a preset, and each command's shortcuts. Changes are
  // stored as overrides of the preset (custom), so switching presets keeps
  // them.
  import { bindings, COMMANDS, display, eventCombo, Keymap, normalize, PRESETS, type Preset } from "../lib/keymap";

  let { keymap = $bindable() }: { keymap: { preset: Preset; custom: Record<string, string[]> } } = $props();

  const mac = navigator.platform.toLowerCase().includes("mac");
  let recording = $state<string | null>(null);

  let bound = $derived(bindings(keymap.preset, keymap.custom));
  let clashes = $derived(new Keymap(bound, mac).clashes);
  let groups = $derived([...new Set(COMMANDS.map((c) => c.group))]);
  const label = (id: string) => COMMANDS.find((c) => c.id === id)?.label ?? id;

  function setKeys(id: string, keys: string[]) {
    const preset = COMMANDS.find((c) => c.id === id)!;
    const base = keymap.preset === "bc" && preset.bc ? preset.bc : preset.keys;
    const custom = { ...keymap.custom };
    if (JSON.stringify(keys) === JSON.stringify(base)) delete custom[id];
    else custom[id] = keys;
    keymap = { ...keymap, custom };
  }

  function onRecord(e: KeyboardEvent, id: string) {
    e.preventDefault();
    e.stopPropagation();
    if (e.key === "Escape") {
      recording = null;
      return;
    }
    const combo = eventCombo(e, mac);
    if (!combo) return; // a lone modifier: keep waiting
    const keys = bound.get(id) ?? [];
    if (!keys.some((k) => normalize(k, mac) === combo)) setKeys(id, [...keys, combo]);
    recording = null;
  }
</script>

<div class="keymap">
  <label class="preset">
    Preset
    <select bind:value={keymap.preset}>
      {#each PRESETS as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
    </select>
  </label>
  {#if keymap.preset === "bc"}
    <p class="hint">
      Beyond Compare style: ⌘/Ctrl+N and +P for differences, +R and +L to copy, +H to replace, +G to go to a line.
    </p>
  {/if}
  {#each clashes as [combo, kept, lost] (combo + lost)}
    <p class="warn">{display(combo, mac)} is used by both “{label(kept)}” and “{label(lost)}”; “{label(kept)}” wins.</p>
  {/each}
  {#each groups as g (g)}
    <h4>{g}</h4>
    {#each COMMANDS.filter((c) => c.group === g) as c (c.id)}
      {@const keys = bound.get(c.id) ?? []}
      <div class="row" class:custom={c.id in keymap.custom}>
        <span class="name">{c.label}</span>
        <span class="keys">
          {#each keys as k (k)}
            <span class="key">{display(k, mac)}<button type="button" class="x" aria-label="Remove {display(k, mac)} from {c.label}"
                onclick={() => setKeys(c.id, keys.filter((x) => x !== k))}>×</button></span>
          {/each}
          {#if keys.length === 0}<span class="none">none</span>{/if}
        </span>
        {#if recording === c.id}
          <!-- svelte-ignore a11y_autofocus -->
          <input class="rec" readonly autofocus value="Press keys…" aria-label="Press the new shortcut for {c.label}"
            onkeydown={(e) => onRecord(e, c.id)} onblur={() => (recording = null)} />
        {:else}
          <button type="button" onclick={() => (recording = c.id)} title="Add a shortcut: click, then press the keys">Add</button>
        {/if}
        <button type="button" class="reset" disabled={!(c.id in keymap.custom)} title="Back to the preset's shortcuts"
          onclick={() => {
            const { [c.id]: _, ...rest } = keymap.custom;
            keymap = { ...keymap, custom: rest };
          }}>Reset</button>
      </div>
    {/each}
  {/each}
</div>

<style>
  .keymap {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .preset {
    display: grid;
    grid-template-columns: 180px 1fr;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
  }
  h4 {
    margin: 8px 0 2px;
    font-size: 12px;
    color: var(--muted);
  }
  .row {
    display: grid;
    grid-template-columns: 180px 1fr auto auto;
    align-items: center;
    gap: 6px;
  }
  .row.custom .name {
    font-weight: 600;
  }
  .keys {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .key {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 0 2px 0 6px;
    font-size: 12px;
    background: var(--bg-alt);
  }
  .x {
    border: none;
    background: none;
    padding: 0 3px;
    color: var(--muted);
  }
  .none {
    color: var(--muted);
    font-size: 12px;
  }
  .rec {
    width: 110px;
    font-size: 12px;
  }
  .hint,
  .warn {
    margin: 0;
    font-size: 12px;
    color: var(--muted);
  }
  .warn {
    color: var(--iso);
  }
</style>
