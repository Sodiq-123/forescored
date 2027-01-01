import type { Coverage } from '../api'
import { dailyCount } from './judged'

export const DailyCount = ({ c }: { c: Coverage }) => <p className="daily-count">{dailyCount(c)}</p>
