import type { Toast } from './useToasts'

export function Toasts({ toasts, dismiss }: { toasts: Toast[]; dismiss: (id: number) => void }) {
  return (
    <div className="fixed bottom-24 left-1/2 z-50 sm:bottom-4 flex w-[calc(100%-2rem)] max-w-md -translate-x-1/2 flex-col items-center gap-2" role="status" aria-live="polite">
      {toasts.map((t) => (
        <button key={t.id} onClick={() => dismiss(t.id)}
          className={'animate-toast rounded-lg px-4 py-2.5 text-sm shadow-lg ' + (t.kind === 'error' ? 'bg-bad text-white' : 'bg-fg text-bg')}>
          {t.kind === 'ok' ? '✓ ' : '⚠ '}{t.text}
        </button>
      ))}
    </div>
  )
}
