# Forescored web app

The browser side of Forescored: React, TypeScript and Vite. It holds no market logic; everything comes from the
Go server's `/api`. The [main README](../README.md) covers the whole project.

## Run

Start the server first (`make backend` in the main folder, port 8080), then:

```sh
npm install
npm run dev      # http://localhost:5173, passes /api on to port 8080
```

`make dev` in the main folder starts both.

## Build and check

```sh
npm run build    # type-checks, then writes dist/, which the Go server serves
npm run lint     # oxlint
npm test         # Vitest, once; "npx vitest" re-runs on every change
```

Tests sit next to the code they cover (`format.test.ts` beside `format.ts`). They need no server: replies are faked.

## What is in `src`

| File | What it does |
| --- | --- |
| `main.tsx`, `App.tsx` | Start-up; the menu, the routes and who may see them |
| `api.ts` | Every server call and the types of the replies |
| `auth.tsx`, `session.ts` | Who is signed in, and the hooks pages use to ask |
| `pages/` | One file per page, plus the parts only those pages use |
| `components.tsx`, `charts.tsx` | Shared pieces: search box, badges, panels, charts |
| `learn.tsx` | Suggestions and reminders based on what the person does |
| `format.ts` | Numbers, dates and names as text |
| `hooks.ts`, `clipboard.ts` | Small shared helpers |
| `theme.tsx`, `index.css` | Light and dark, accent colours, and all the styles |
