import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { FoldTable } from './FoldTable'

afterEach(cleanup)

test('every figure keeps the name of its column, so it can stand alone on a phone', () => {
  const years = [2025, 2026]
  render(
    <FoldTable label="Reports" head={['Date', ['EPS', 'r'], ...years.map((y) => String(y)), ['Note', 'wide']]}>
      {['1 May', '1 Aug'].map((d) => <tr key={d}><td>{d}</td><td className="r">1.5</td>{years.map((y) => <td key={y}>{y}</td>)}<td>Fine</td></tr>)}
    </FoldTable>,
  )
  const rows = within(screen.getByRole('table', { name: 'Reports' })).getAllByRole('row').slice(1)
  expect(rows).toHaveLength(2)
  expect(within(rows[1]).getByRole('rowheader').textContent).toBe('1 Aug')
  const cells = within(rows[1]).getAllByRole('cell')
  expect(cells.map((c) => c.dataset.h)).toEqual(['EPS', '2025', '2026', 'Note'])
  expect(cells[0].className).toBe('r')
  expect(cells[3].dataset.wide).toBe('')
})
