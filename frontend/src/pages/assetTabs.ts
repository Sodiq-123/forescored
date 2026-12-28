/** The "Go deeper" tabs on an asset page. */
export const DEEPER = [
  ['earn', 'Earnings'],
  ['sim', 'Similar days'],
  ['track', 'Track record'],
  ['drivers', 'Drivers'],
  ['plan', 'If you hold it'],
  ['tech', 'Technical'],
  ['reasoning', 'Full reasoning'],
] as const
export type DeeperTab = (typeof DEEPER)[number][0]
