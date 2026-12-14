import { useCallback, useRef, useState } from 'react'

export interface Toast { id: number; kind: 'ok' | 'error'; text: string }

export function useToasts() {
  const [toasts, setToasts] = useState<Toast[]>([])
  const next = useRef(0)
  const dismiss = useCallback((id: number) => setToasts((t) => t.filter((x) => x.id !== id)), [])
  const push = useCallback((text: string, kind: Toast['kind'] = 'ok') => {
    const id = next.current++
    setToasts((t) => [...t, { id, kind, text }])
    setTimeout(() => dismiss(id), kind === 'error' ? 6000 : 3500)
  }, [dismiss])
  return { toasts, push, dismiss }
}
