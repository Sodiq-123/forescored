import { Move } from '../forecasts/Figures'

/** A price move since a report was made. */
export const Since = ({ from, to }: { from?: number; to?: number }) => (from && to ? <Move percent={(to / from - 1) * 100} /> : <>–</>)
