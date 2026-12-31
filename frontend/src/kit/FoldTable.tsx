import { Children, cloneElement, isValidElement, type CSSProperties, type ReactElement, type ReactNode } from 'react'
import { foldRow, type Column } from './columns'

interface Props {
  head: Column[]
  /** One <tr> for each row, with a cell for each column. */
  children: ReactNode
  /** Figures side by side on a phone. */
  across?: 2 | 3
  /** The larger table style. */
  plain?: boolean
  label?: string
  style?: CSSProperties
}

/**
 * A table that folds on a phone: each row becomes a heading with its figures
 * labelled underneath, so nothing has to be scrolled sideways.
 */
export function FoldTable({ head, children, across = 3, plain, label, style }: Props) {
  // The roles are spelled out because laying a table out as a grid makes browsers forget it is one.
  return (
    <div className={across === 3 ? 'fold three' : 'fold'} style={{ ...style, '--across': across } as CSSProperties}>
      <table role="table" aria-label={label} className={plain ? 'plain-table' : undefined}>
        <thead role="rowgroup">
          <tr role="row">{head.map((c, i) => <th key={i} role="columnheader" scope="col" className={typeof c !== 'string' && c[1] === 'r' ? 'r' : undefined}>{typeof c === 'string' ? c : c[0]}</th>)}</tr>
        </thead>
        <tbody role="rowgroup">
          {Children.map(children, (row) => {
            if (!isValidElement(row)) return row
            const tr = row as ReactElement<{ children: ReactNode; role?: string }>
            const cells = Children.toArray(tr.props.children)
            return cloneElement(tr, { role: 'row' }, cells.map((cell, i) => (isValidElement(cell) ? cloneElement(cell, foldRow(head[i], i)) : cell)))
          })}
        </tbody>
      </table>
    </div>
  )
}
