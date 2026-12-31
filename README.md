<p align="center"><img src="web/static/icon.svg" width="72" alt="Pasteup logo"></p>
<h1 align="center">Pasteup: AI-Flow alternative in Go</h1>
<p align="center">A self-hosted canvas for creative work with texts, tables, pictures and AI models.<br>Lay versions side by side, choose, and make again only what really changed.<br>Full source code: canvas, public site, user panel, team roles, billing, support desk and admin.</p>

![A sheet with a headline, three drawings, the chosen one and the finished poster in several sizes](docs/screenshots/sheet.jpg)

## What it does

AI-Flow made it easy to connect AI models as nodes on a canvas. Pasteup is an independent take on the same idea, with one thing in the centre: **the result, not the process**. Every node shows what came out of it. Several versions lie next to each other, a person marks the best one, and everything after it follows.

Before pages were made on screens, they were pasted up on a board with pale blue lines. That is where the name and the look come from.

### Versions side by side

A node can have up to eight versions with other words, colours, numbers or models. The chosen one carries a red registration mark. In a list, every row can take another version.

![Three versions of a drawing in the panel, one of them chosen](docs/screenshots/versions.jpg)

### Useful without any model

These nodes follow exact rules, cost nothing and settle by themselves:

| Group | Nodes |
| --- | --- |
| Inputs | Text, table, picture, web page, drawing (the program draws six motifs from colours and a number) |
| Text | Template, split, join, check copy (counts signs, finds words you avoid) |
| Tables | Calculate with exact decimals, filter and sort |
| Pictures | Crop, resize, lettering, main colours, contrast, contact sheet |
| Decide | Choose one, part, note |
| Models | Write with a language model, paint with a picture model |

All pictures in this README and in the demo were drawn by these nodes. No picture model was asked.

### One result for each row

Point a node at a table and it makes one text or picture for every row. If you change one row, one result is made again.

![Eight evenings from a table: grounds, posters, posts, a copy check and a contact sheet](docs/screenshots/rows.jpg)

### The price before the request

Nodes with a model wait for you. First you see which nodes would be asked, how many requests go out and what they cost at most. You set a limit, and there are more limits for the month, for each form and in the plan. If the sheet changed since you saw the plan, you see a new plan and nothing is sent.

![The plan with requests and highest cost before anything is sent](docs/screenshots/plan.jpg)

- A changed input makes only the results after it out of date. Go back to the earlier wording and its result is there again without a request
- If somebody changes an input while a request is out, the answer is stored with the wording it was made for
- If the server stops while a request is out, the request is **never sent again by itself**. It is marked as unclear, counts with its highest price, and a person decides
- “Ask once more” asks for another answer to the same task

### Every result knows where it comes from

Exact inputs, settings, model, version of the sheet, person, time and cost are kept with each result. Every earlier step of a sheet can be opened together with the results it had.

| Where a result comes from | Every step, and named states |
| --- | --- |
| ![Origin of a poster with inputs and exact settings](docs/screenshots/origin.jpg) | ![History of a sheet](docs/screenshots/history.jpg) |

### Several people on one sheet

You see the hands of the others and every change at once. If two people change the same setting, the second sees both wordings and nothing is overwritten. Undo takes back your own last step, and refuses where somebody else has gone on from it. If two people move the same node, the later place stands.

### Parts, forms and presentations

- **Parts**: turn a group of nodes into one node with a small form. Sheets keep their version of a part until somebody moves on to a newer one
- **Forms**: people outside fill in fields and take the finished picture or text along. They never see the sheet. Forms have a daily limit, a monthly cost limit (0 until you raise it), a trap for simple robots, and answers are deleted after the days you set
- **Presentations**: chosen results in large, moved with the arrow keys, also under a public address that you can switch off. The public one is frozen: later changes do not reach it
- **Comments** on any node, open until somebody settles them

| What people outside get | A form and its answers |
| --- | --- |
| <img src="docs/screenshots/form.jpg" width="300" alt="A finished card on the public page of a form"> | ![A form with address, limits and answers](docs/screenshots/formpage.jpg) |

| Prices, labels and posts from one table | Present |
| --- | --- |
| ![Plant sale with calculated prices and labels](docs/screenshots/labels.jpg) | ![A poster in the presentation](docs/screenshots/present.jpg) |

### Without a mouse, without a canvas

Tab goes from node to node, Enter opens one, Alt with the arrow keys moves it, Delete removes it, Ctrl+Z takes it back. The **list view** offers the same work as ordinary pages in reading order, apart from placing nodes on the canvas. It works with a keyboard, on a phone and without JavaScript. Only files over 6 MB need JavaScript.

| Overview | List view on a phone |
| --- | --- |
| ![Overview with sheets, news and open comments](docs/screenshots/overview.jpg) | <img src="docs/screenshots/mobile.jpg" width="260" alt="List view on a phone"> |

### Take everything along

- All results as a ZIP file with a list of their origin
- One result as a picture or CSV file
- The whole sheet as one file with its pictures, parts and the answers of models, to open it on another Pasteup. Keys and addresses of model services are never part of it

## Safety

- Answers of models, words of web pages, files and forms are **material**. They cannot change a sheet, start a node or give rights. Text that contains `{{name}}` is not read as a template again
- Pictures are read and written anew: place, camera and everything hidden are gone. SVG files are refused. The size is checked before a picture is unpacked, so a small file cannot fill the memory
- Web pages are read only when somebody asks for it. Private and local addresses are refused, also behind a redirect
- Sheet files are checked like input from a stranger. Results that came with a file are marked as such
- CSV exports guard cells that a spreadsheet would run as a formula
- Keys of model services are stored encrypted and are never shown again

## API example

Create a key under **API keys**, then:

```bash
curl "http://127.0.0.1:8080/api/v1/sheets/1" -H "Authorization: Bearer $API_KEY"

curl -X POST "http://127.0.0.1:8080/api/v1/forms/1/answers" \
  -H "Authorization: Bearer $API_KEY" \
  --data-urlencode "field1=Lantern walk"

curl "http://127.0.0.1:8080/api/v1/answers/$ANSWER" -H "Authorization: Bearer $API_KEY"
```

The first call gives all nodes with their state and result. The second begins a new answer to a form and returns its number as `answer`. Ask with the third until `status` is `done` or `failed`. No request changes a sheet or chooses a version. That is up to people.

![Home page of Pasteup, an open source AI-Flow alternative](docs/screenshots/home.jpg)

The garden, the events, the plants and the prices in the demo are invented.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | House colours, words to avoid and model connections with search, filters and CSV export |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Changes on sheets, hands of others and notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Also team, API keys, activity log, model connections, monthly limit, forms, deleting sheets and parts |
| Editor | Work on sheets, choose versions, ask models within the limits, build parts, share presentations, export whole sheets |
| Viewer | Look at everything, comment, take results along |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/ai-flow-alternative-source-code.git
cd ai-flow-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Pasteup works completely without a model, apart from the nodes “Write with a model” and “Paint with a model”. To use them, a manager adds a connection under **Model connections**: address, model, key and prices. Text models need an endpoint in the style of OpenAI's `/chat/completions`, picture models one in the style of `/images/generations`. Hosted and local services with this format can be used. The prices are needed to say beforehand what something can cost, so check them against your provider's list. The demo has two sample connections that lead nowhere. They are there so that you can see a plan.

A text model for all workspaces can be set with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`. It has no prices, so its requests are counted, but not in money. Keys that a workspace adds are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       network safety for outgoing requests
internal/sheet       the sheet: nodes, versions, changes and undo, exact rules, fingerprints
internal/pic         reading, drawing, cutting and lettering of pictures
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## What was checked

- Go tests, also with the race detector: circles, random changes taken back exactly, nodes and inputs changed or removed while a request is out, a server that goes away during a request, limits with 60 nodes and with five makings at once, 1,000 rows, 500 nodes, two people on one node, damaged and hostile pictures, pages, forms and sheet files, and the rights of every role
- A script that opens every page as every role, and one that tries every address as a stranger from another company
- Chrome with two people on one canvas: moving, linking, writing, undo, keyboard, dropped files, plan and request

## What was not checked

- **No real language or picture model was asked.** Requests, costs, refusals and broken answers were tested with stand-in servers that speak the same format. Services differ in details, such as sizes of pictures or names of limits
- Firefox and Safari, real touch screens, and a screen reader. Roles and labels are in place, but nobody has listened to them
- Public web pages on the open internet: reading was tested with local pages
- Stripe with a real account, email over a real server, and the Docker files

## Known limits

- Letters on pictures cover Latin, Greek and Cyrillic. Other scripts are refused with a message, not drawn wrongly. Texts themselves can be in any script
- Up to 1,000 nodes on a sheet, 8 versions of a node, and pictures up to 3,000 points on the longer side. Larger ones are made smaller
- Changes to one text at the same moment are not merged letter by letter. The second person sees both wordings
- Video and sound are not supported
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

Pasteup is an independent project. It is not affiliated with or endorsed by AI-Flow (DahnM20/ai-flow), OpenAI or any model provider. Names are used only to describe compatibility and the kind of product. No code, text or design was taken from AI-Flow. The letters on pictures use the Go fonts by Bigelow & Holmes, which come with `golang.org/x/image` under its BSD license.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
