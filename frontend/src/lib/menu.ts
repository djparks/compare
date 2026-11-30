// Context menu entries (see components/ContextMenu.svelte).

export interface MenuItem {
  label: string;
  shortcut?: string;
  disabled?: boolean;
  title?: string;
  action?: () => void;
}

export type MenuEntry = MenuItem | "separator";
