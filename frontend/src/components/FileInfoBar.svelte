<script lang="ts">
  // One side's file information: modified time, size, file format (the
  // rule set, for the whole comparison), encoding and line endings. Encoding and line endings
  // can be changed here: "Save as" converts on the next save, "Reopen as"
  // re-reads the file in another encoding (for a wrong guess).
  import { formatSize } from "../lib/format";
  import { EVERYTHING_ELSE, type FileInfo } from "../lib/types";

  let {
    info,
    dirty,
    disabled,
    onconvert,
    onreopen,
    oneol,
    fileType = "",
    chosen = false,
    types = [],
    onfiletype,
  }: {
    info: FileInfo | null;
    dirty: boolean;
    disabled: boolean;
    onconvert: (encoding: string, bom: boolean) => void;
    onreopen: (encoding: string) => void;
    oneol: (eol: string) => void;
    /** The rule set in effect, whether it was chosen by hand, and the choices. */
    fileType?: string;
    chosen?: boolean;
    types?: string[];
    /** Picks a rule set; "" goes back to choosing by file name. */
    onfiletype?: (name: string) => void;
  } = $props();

  let typeValue = $derived(chosen ? `type:${fileType}` : "auto");

  function onType(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement;
    const v = sel.value;
    sel.value = typeValue; // the parent sets the real state
    onfiletype?.(v === "auto" ? "" : v.slice(5));
  }

  const ENCODINGS = ["UTF-8", "UTF-16LE", "UTF-16BE", "Windows-1252", "ISO-8859-1"];
  const BOMMABLE = new Set(["UTF-8", "UTF-16LE", "UTF-16BE"]);
  const SAVE_OPTIONS = ENCODINGS.flatMap((e) =>
    BOMMABLE.has(e) ? [{ enc: e, bom: false }, { enc: e, bom: true }] : [{ enc: e, bom: false }],
  );

  let current = $derived(info ? `save:${info.encoding}:${info.bom ? 1 : 0}` : "");
  let eol = $derived(info ? (info.mixedLineEndings ? "mixed" : info.lineEnding === "none" ? "LF" : info.lineEnding) : "");

  function onEncoding(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement;
    const [kind, enc, bom] = sel.value.split(":");
    sel.value = current; // the select shows the real state, set by the parent
    if (kind === "save") onconvert(enc!, bom === "1");
    else if (kind === "reopen") onreopen(enc!);
  }

  function onEol(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement;
    const v = sel.value;
    sel.value = eol;
    if (v !== "mixed") oneol(v);
  }
</script>

<div class="info">
  {#if info}
    <span class="item" title={info.path}>{new Date(info.modTime).toLocaleString()}</span>
    <span class="item">{formatSize(info.size)}</span>
    <span class="item">{info.lines.toLocaleString()} lines</span>
    {#if dirty}<span class="item dirty">Modified</span>{/if}
    <span class="spacer"></span>
    {#if info.binary}
      <span class="item">Binary</span>
    {:else}
    {#if info.converter}<span class="item conv" title="Converted to text by {info.converter}; read-only">via {info.converter}</span>{/if}
      <select class="mini" value={typeValue} onchange={onType} disabled={disabled || !onfiletype}
        title="File format: the rules for comments, compare options and tab width (Settings › File types)" aria-label="File format">
        <option value="auto">{chosen ? "By file name" : `${fileType} (by name)`}</option>
        {#each [...types, EVERYTHING_ELSE] as t (t)}
          <option value="type:{t}">{t}</option>
        {/each}
      </select>
      <select class="mini" value={current} onchange={onEncoding} {disabled} aria-label="Encoding" title="Encoding">
        <optgroup label="Save as">
          {#each SAVE_OPTIONS as o (o.enc + o.bom)}
            <option value="save:{o.enc}:{o.bom ? 1 : 0}">{o.enc}{o.bom ? " with BOM" : ""}</option>
          {/each}
        </optgroup>
        <optgroup label="Reopen as (discards edits)">
          {#each ENCODINGS as enc (enc)}
            <option value="reopen:{enc}">{enc}</option>
          {/each}
        </optgroup>
      </select>
      <select class="mini" value={eol} onchange={onEol} {disabled} aria-label="Line endings" title="Line endings (convert all)">
        {#if info.mixedLineEndings}<option value="mixed" disabled>Mixed (mostly {info.lineEnding})</option>{/if}
        <option value="LF">LF</option>
        <option value="CRLF">CRLF</option>
        <option value="CR">CR</option>
      </select>
    {/if}
  {:else}
    <span class="item">&nbsp;</span>
  {/if}
</div>

<style>
  .info {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 4px;
    color: var(--muted);
    font-size: 12px;
    white-space: nowrap;
    min-width: 0;
    overflow: hidden;
  }
  .item + .item::before {
    content: "·";
    margin-right: 6px;
  }
  .dirty {
    color: var(--accent);
  }
  .conv {
    color: var(--iso);
  }
  .spacer {
    flex: 1;
  }
  .mini {
    font-size: 12px;
    padding: 1px 4px;
    border-radius: 4px;
    max-width: 150px;
    flex: none;
  }
</style>
