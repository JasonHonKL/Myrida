import { Modal } from './Modal'

const SHORTCUTS: { keys: string[]; label: string }[] = [
  { keys: ['F1', '1'], label: 'Overview' },
  { keys: ['F2', '2'], label: 'Portfolio' },
  { keys: ['F3', '3'], label: 'Discover screener' },
  { keys: ['F4', '4'], label: 'Quant Lab' },
  { keys: ['F5', '5'], label: 'Quote <DES>' },
  { keys: ['F6', '6'], label: 'News / TOP' },
  { keys: ['F7', '7'], label: 'Desk Mail / MSG' },
  { keys: ['F8', '8'], label: 'Desk Agent' },
  { keys: ['F9', '9'], label: 'Risk cockpit' },
  { keys: ['F10', '0'], label: 'Tiled monitor' },
  { keys: ['⌘', 'K'], label: 'Command palette' },
  { keys: ['/'], label: 'Command palette' },
  { keys: ['R'], label: 'Refresh market data' },
  { keys: ['Esc'], label: 'Close overlay' },
]

export function Shortcuts({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <Modal open={open} onClose={onClose} title="KEYBOARD REFERENCE" subtitle="Bloomberg-style function keys, web speed" size="sm">
      <div className="shortcut-grid">
        {SHORTCUTS.map((shortcut) => (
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
        Ticker searches accept both DES and backtest handoff: <kbd>↵</kbd> opens Quote, <kbd>⌘</kbd>
        <kbd>↵</kbd> opens Quant Lab.
      </p>
    </Modal>
  )
}
