/** What is said beside a warning of a big move, on the page and in the table. */
import type { WarnBand } from '../api'

export const UNCHECKED = 'We couldn’t confirm the date of its next earnings report, which can bring a big move.'


/** The past warnings to compare this one with: those of about its strength, and when it matters, with or without a report due. unsure: its date is our estimate. */
export const alike = (b: WarnBand, unsure = false) => {
  const probably = unsure ? ' probably' : ''
  return `warnings about this strong${b.outside ? ' on other large US shares' : ''}${b.report == null ? '' : b.report ? `, with an earnings report${probably} due,` : `, with${probably} no earnings report due,`}`
}
