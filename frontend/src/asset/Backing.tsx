import type { Row } from './backingRows'

/** Each thing we wrote with the test behind it. A row is crossed out while the price being tried crosses it out above. */
export function Backing({ rows, crossed }: { rows: Row[]; crossed: string[] }) {
  return (
    <section aria-labelledby="backing-title">
      <h2 id="backing-title">What’s written, and what backs it</h2>
      <table className="plain-table backing">
        <thead><tr><th scope="col">Forecast</th><th scope="col" className="r">Chance</th><th scope="col" className="r">Usually</th><th scope="col">What backs it</th></tr></thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.text}>
              <th scope="row">
                <span className={r.claim ? r.tested ? 'tested' : undefined : 'soft'}>{r.claim && crossed.includes(r.claim) ? <s>{r.text}</s> : r.text}</span>
                {r.about && <span className="soft sm about">{r.about}</span>}
              </th>
              <td className="r tested">{r.chance}</td>
              <td className="r soft">{r.usually}</td>
              <td className="soft">{r.backing}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
