export type HookPrefix = 'before' | 'after';
export type InternalPlugin = 'version' | 'git' | 'npm' | 'github' | 'gitlab';
export type HookName = 'init' | 'beforeBump' | 'bump' | 'beforeRelease' | 'release' | 'afterRelease';

export type Hook =
  | `${HookPrefix}:${HookName}`
  | `${HookPrefix}:${InternalPlugin}:${HookName}`;

export type Hooks = Partial<Record<Hook, string | string[]>>;
