<!--
DRAFT, not yet in force. Written from what the code stores and how long it keeps it (checked Dec 2026), not legal
advice. Have a lawyer review it, including against the Nigeria Data Protection Act 2023 (and GDPR if you serve people
in the EU or UK). Fill in every [bracketed] item. If the code changes what it stores, update this page.
-->

# Privacy policy

Last updated: [date]

This policy explains what the Forescored service at forescored.com stores about you, why, who else sees it, and how to
see, change or delete it. The service is run by [operator name] ("we"), the data controller. Contact: hello@forescored.com.

## What we store, and why

| What | Why | How long |
|---|---|---|
| **Account:** your name, email address, a one-way hash of your password (argon2id; we can't read your password), when you joined and last signed in | To run your account and let you sign in and reset your password | Until you delete your account |
| **Sign-ins:** a fingerprint of each session (never the session itself), the browser and network (IP) address it was started from, and when it was last used | To keep you signed in, and to let you recognise and sign out other devices | Until the session ends: 30 days without use, sign-out, or a password change |
| **Failed sign-ins:** a partly hidden email address and the network (IP) address, written to the server log | To spot password guessing | 30 days |
| **Invite requests:** the email address you leave on the front page, when you asked and when we invited you | To send you an invite, and nothing else | Until you sign up with that address, you ask us to remove it, or 6 months pass since you asked or were last invited |
| **Setup answers:** experience, goals, horizon, interests, reaction to a fall, and your knowledge-check answers | To decide what the app shows you and how it's explained. *About you* lists each answer and exactly what it changes. | Until you change them or delete your account |
| **What you keep in the app:** watchlist, paper-trading journal and its settings, practice rounds, theme and colour | They are the service | Until you delete them or your account |
| **Activity the app learns from:** which asset pages you open, which watchlist view you pick, when you open the technical detail, and when you open Track record or Replay | To make suggestions (for example, adding an asset you keep visiting). Nothing changes without your yes. | 90 days. You can pause this or delete it any time on *About you*. |
| **Suggestions and your answers** | So it doesn't ask the same thing twice, and learns which suggestions you find useful | Until you make it forget, or delete your account |
| **Usage counts:** AI refreshes and research reports used | To apply the fair-use allowances | 62 days |

**What we don't record:** your searches, what you type, how long you read, or anything outside the app. Ordinary
page requests are logged without your IP address or account. Sign-in attempts are also counted briefly in memory, by
email address and network address, to slow down password guessing.

**Shared, not personal:** forecasts, research reports, rankings and token checks are the same for everyone and don't
identify who asked for them. The public track record covers a fixed list of well-known assets, so it never shows what a
member follows.

## Cookies and storage

- **One cookie, needed to keep you signed in.** It's HttpOnly, so scripts can't read it.
- **Your theme and accent colour are also kept in your browser,** so pages don't flash on load.
- **No advertising or tracking cookies, and no third-party analytics.** The fonts are served by us, not by a font
  service.

## Who else sees it

We don't sell your data or share it for advertising. These providers handle some of it for us:

- **[Hosting provider, country]** runs the server and database.
- **[Email provider]** sends password-reset and invite emails. It sees your email address and the email.
- **Anthropic (Claude)** reads news articles and writes research reports. It receives the asset or token being
  researched and public web content, never your account details. Anthropic says it normally
  deletes what its API receives within 30 days, and keeps it longer only to enforce its usage policy or if the law
  requires it.
- **Market-data and token providers** (for example Yahoo Finance [or the licensed provider that
  replaces it], Nasdaq, CoinGecko, DexScreener, GoPlus and SEC EDGAR) are
  asked for prices and checks by our server. They see our server's requests, not who you are.

We may disclose data if the law requires it, and will tell you unless we're not allowed to.

## Where it's kept

The server is in [country]. If that is outside Nigeria, the transfer is made under [the safeguards the NDPA requires,
for example the provider's data-processing agreement].

## Your rights

You can:

- **See and download** everything we hold about you (*About you* → *Download my data*);
- **Correct** your name, email and answers;
- **Delete** your account and everything tied to it (*About you* → *Delete my account*). It's removed from the live
  database at once and from backups within 16 days, when they expire;
- **Pause or undo learning**, or make it forget what it noticed (*About you* → *What it's learned*);
- **Object or complain:** contact us first at hello@forescored.com. You can also complain to the Nigeria Data Protection
  Commission (ndpc.gov.ng), or to your local data-protection authority.

## Children

The service is for people aged 18 or over. If you think a child has an account, tell us and we'll delete it.

## Security

Passwords are hashed with argon2id, sessions and reset links are stored only as fingerprints, and the site uses
HTTPS. No system is perfectly secure. If a breach puts your data at risk, we'll tell you and the regulator as the law
requires.

## Changes

If this policy changes, we'll update the date above, and for important changes tell you by email before they apply.
