# Fingerprints of the forecasts

Each file holds the fingerprints of the forecasts made from one day's closing prices. They are published before the
results are known, so anyone can check later that no forecast was changed to look better.

A fingerprint is the SHA-256 of everything the forecast said. Change one digit and it comes out different. It doesn't show
the forecast itself, which appears in the track record once its day has come.

## Check them yourself

1. Download the CSV from the track record page.
2. Run `python3 record/verify.py forescored-track-record.csv`. It is about 50 lines, so you can read what it does.
3. Check **when** each file was published. Dates inside a commit can be made up, so go by when GitHub received the push:
   the repository's **Activity** page. A file pushed after a forecast's last day proves nothing about that forecast.

## What this doesn't show

- It covers forecasts made from 31 December 2026 on. Earlier ones have no fingerprint.
- It shows that forecasts weren't changed, not that they were good. The track record page is for that.
- A forecast that was never published at all would not show up here. The track record page lists the days that were missed.
