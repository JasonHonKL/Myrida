import { Modal } from './Modal'
import { ALL_WORKSPACES, ESSENTIAL_WORKSPACES } from '../navigation'
import { useTerminal } from '../store'

const ACTIONS: { keys: string[]; label: string }[] = [
  { keys: ['⌘', 'K'], label: 'Command palette' },
  { keys: ['/'], label: 'Command palette' },
  { keys: ['R'], label: 'Refresh market data' },
  { keys: ['?'], label: 'This reference' },
  { keys: ['Esc'], label: 'Close overlay' },
]

export function Shortcuts({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { mode } = useTerminal()
  const pro = mode === 'pro'
  const workspaces = pro
    ? ALL_WORKSPACES.map((workspace) => ({
        keys: [workspace.code, workspace.key === 'monitor' ? '0' : workspace.code.replace('F', '')],
        label: workspace.label,
      }))
    : ESSENTIAL_WORKSPACES.map((workspace, index) => ({ keys: [String(index + 1)], label: workspace.label }))

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="KEYBOARD SHORTCUTS"
      subtitle={pro ? 'Full desk · function keys and numbers' : 'Essentials first · switch to Pro for every function key'}
      size="sm"
    >
      <div className="shortcut-grid">
        {workspaces.map((shortcut) => (
          <div key={shortcut.label} className="shortcut-row">
            <span className="shortcut-keys">
              {shortcut.keys.map((key) => (
                <kbd key={key}>{key}</kbd>
              ))}
            </span>
            <span>{shortcut.label}</span>
          </div>
        ))}
      </div>
      <div className="shortcut-section">Actions</div>
      <div className="shortcut-grid">
        {ACTIONS.map((shortcut) => (
          <div key={shortcut.label} className="shortcut-row">
            <span className="shortcut-keys">
              {shortcut.keys.map((key) => (
                <kbd key={key}>{key}</kbd>
              ))}
            </span>
            <span>{shortcut.label}</span>
          </div>
        ))}
      </div>
      <p className="shortcut-note">
        {pro
          ? 'In Pro, numbers 1–9 match F1–F9 and 0 opens Monitor. Ticker search: ↵ opens Quote, ⌘↵ opens a backtest.'
          : 'Function keys still jump to their full workspace. Quant Lab, News, Mail, Agent and Monitor are under More, or switch to Pro in the top bar.'}
      </p>
    </Modal>
  )
}
