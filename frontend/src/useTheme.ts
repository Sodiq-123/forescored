import { useState } from 'react'
import { auth, type ThemeChoice } from './api'
import { useAuth, useMe } from './session'
import { applyLook } from './theme'

/** The person's light or dark setting, saved to their account so every device matches. */
export function useTheme() {
  const me = useMe()
  const { setMe } = useAuth()
  const [err, setErr] = useState('')
  const choose = async (theme: ThemeChoice) => {
    const set = (t: ThemeChoice) => {
      applyLook(t)
      setMe({ ...me, prefs: { ...me.prefs, theme: t } })
    }
    setErr('')
    set(theme)
    try {
      await auth.savePrefs({ ...me.prefs, theme })
    } catch (e) {
      setErr((e as Error).message)
      set(me.prefs.theme)
    }
  }
  return { theme: me.prefs.theme, choose, err }
}
