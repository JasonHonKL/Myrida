import type { IconName } from './components/Icons'
import type { ViewKey } from './types'

export type WorkspaceMode = 'simple' | 'pro'

export interface WorkspaceNavItem {
  key: ViewKey
  label: string
  code: string
  hint: string
  icon: IconName
  advanced?: boolean
}

// The five workspaces a new user needs to run a book or research a name.
export const ESSENTIAL_WORKSPACES: WorkspaceNavItem[] = [
  { key: 'overview', label: 'Overview', code: 'F1', hint: 'Book, trajectory and next steps', icon: 'overview' },
  { key: 'portfolio', label: 'Portfolio', code: 'F2', hint: 'Accounts, cash and holdings', icon: 'portfolio' },
  { key: 'discover', label: 'Discover', code: 'F3', hint: 'Screen the market', icon: 'discover' },
  { key: 'quote', label: 'Quote', code: 'F5', hint: 'Candles, levels and alerts', icon: 'quote' },
  { key: 'risk', label: 'Risk', code: 'F9', hint: 'Exposure, factors and stress', icon: 'shield' },
]

// Research and automation tools for users who want the full workstation.
export const ADVANCED_WORKSPACES: WorkspaceNavItem[] = [
  { key: 'quant', label: 'Quant Lab', code: 'F4', hint: 'Strategies and backtests', icon: 'quant', advanced: true },
  { key: 'news', label: 'News', code: 'F6', hint: 'Ranked market wire', icon: 'news', advanced: true },
  { key: 'inbox', label: 'Mail', code: 'F7', hint: 'Desk briefs and alerts', icon: 'inbox', advanced: true },
  { key: 'agent', label: 'Agent', code: 'F8', hint: 'Research with OpenCode', icon: 'bolt', advanced: true },
  { key: 'monitor', label: 'Monitor', code: 'F10', hint: 'Saved tile layouts', icon: 'monitor', advanced: true },
]

// Pro order keeps the original F-key sequence for muscle memory.
export const ALL_WORKSPACES: WorkspaceNavItem[] = [
  ESSENTIAL_WORKSPACES[0],
  ESSENTIAL_WORKSPACES[1],
  ESSENTIAL_WORKSPACES[2],
  ADVANCED_WORKSPACES[0],
  ESSENTIAL_WORKSPACES[3],
  ADVANCED_WORKSPACES[1],
  ADVANCED_WORKSPACES[2],
  ADVANCED_WORKSPACES[3],
  ESSENTIAL_WORKSPACES[4],
  ADVANCED_WORKSPACES[4],
]

export const WORKSPACE_BY_KEY = ALL_WORKSPACES.reduce<Record<ViewKey, WorkspaceNavItem>>(
  (acc, item) => {
    acc[item.key] = item
    return acc
  },
  {} as Record<ViewKey, WorkspaceNavItem>,
)

export function shortcutWorkspaces(mode: WorkspaceMode): WorkspaceNavItem[] {
  return mode === 'pro' ? ALL_WORKSPACES : ESSENTIAL_WORKSPACES
}

export function isAdvancedWorkspace(view: ViewKey): boolean {
  return Boolean(WORKSPACE_BY_KEY[view]?.advanced)
}

export function workspaceLabel(view: ViewKey): string {
  return WORKSPACE_BY_KEY[view]?.label ?? 'Overview'
}
