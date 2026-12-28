/** Copies text, and says whether it worked. Browsers only allow it on HTTPS
 * pages and localhost, and people can refuse it. */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    alert('Couldn’t copy it automatically. Select the text and copy it instead.')
    return false
  }
}
