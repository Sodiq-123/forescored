import { useEffect, useRef, type MouseEvent } from 'react'

/** Ties a <dialog> to a flag. A press outside it, or Escape, closes it. */
export function useDialog(open: boolean, onClose: () => void) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const el = ref.current
    if (!el || el.open === open) return
    if (open) el.showModal()
    else el.close()
  }, [open])
  return { ref, onClose, onClick: (e: MouseEvent) => { if (e.target === ref.current) onClose() } }
}
