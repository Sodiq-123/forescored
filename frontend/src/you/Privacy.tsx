/** What is recorded and what isn't, facing each other. */
export function Privacy() {
  return (
    <section id="privacy" className="night you-privacy" aria-label="What’s recorded, and what isn’t">
      <div className="wrap">
        <div>
          <h2>What’s recorded</h2>
          <dl>
            <dt>Kept</dt>
            <dd>Your answers above, when you last opened Today (for “since you last looked”), and what you did with its suggestions, so it doesn’t repeat itself.</dd>
            <dt>Noticed, to make suggestions</dt>
            <dd>Which asset pages you open, which watchlist view you pick, when you open the technical detail, and when you open Track record or Replay. Kept for 90 days. Pause it or make it forget under <a href="#learned">What it’s learned</a>.</dd>
          </dl>
        </div>
        <div>
          <h2>and what isn’t</h2>
          <dl>
            <dt>Not kept</dt>
            <dd>Your searches, what you type, how long you read, or anything outside this app.</dd>
            <dt>Private</dt>
            <dd>Your watchlist and journal. Other people, admins included, see only how many items you have, not what they are. Whoever runs the server can technically read its database, as with any website.</dd>
          </dl>
        </div>
      </div>
    </section>
  )
}
