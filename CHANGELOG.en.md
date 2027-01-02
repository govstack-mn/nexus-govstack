# Changelog

[Монгол](CHANGELOG.md) · **English**

What changes for people who run the platform or call its API. Versions follow
[semantic versioning](https://semver.org).

## [Unreleased]

- **Changed:** Home is the AI assistant. One field searches and asks, and what one can do floats in from the right, by an ear one presses or pulls. The earlier home is “Workspace” (`/work`), behind
  the nine dots of the header. The search and AI buttons left the header. The menu begins with the dashboard.
- **Added:** The assistant's own menu at its left: a new conversation, a search, projects and the newest conversations. Conversations are kept together in
  projects (`/me/projects`, `conversations.project_id`, migration 00009).
- **Changed:** The menu of a phone has the places only. The earlier conversations open from “Recent” over the AI assistant.
- **Changed:** In “Glass” what opens (team, person, news, search, AI assistant) is clear glass one sees the page through. The chosen row and the signs are drops
  of glass, not grey.
- **Fixed:** In the dark, the names of table rows stood light on light in some designs.
- **Fixed:** The edges, light and drops of “Glass” were missing on the live sites: their colours became void in the build.
- **Changed:** In the design “Glass” the glass of the header, the menu, the buttons and the signs can be seen: a thick edge of two lines, light at the top,
  colour at the foot, and a line round it that breaks into colours. Each sign in the menu stands in a drop, the open place's in the platform's colour.
- **Changed:** The design “Crystal” is now called “Glass”, and looks more like it: folds of colour with a lit edge stand behind it, each card lies in a
  clear rim, and the main buttons are lit from within. The value of the setting (`crystal`) stays. The earlier “Glass” (`glass`) is now “Frosted”.
- **Fixed:** The blue band no longer covers the top of the card on the consent, first-setup and e-ID return pages ([web/src/auth/Frame.tsx](web/src/auth/Frame.tsx)).
- **Changed:** Switches, choices and states carry their own sign; progress bars, tabs and fields are new ([web/src/look/details.css](web/src/look/details.css)).
  Mongolian ornaments were tried and taken out again.
- **Changed:** The sign of the AI assistant is three sparks. Its button in the header has the sign alone; the name shows when one points at it.
- **Fixed:** in Crystal the small words on a phone and the cards of the consent and the first set-up read clearly on the colours.
- **Changed:** The design “Crystal” now follows Apple's Liquid Glass. The pieces of the header, the menu and what opens are clear glass that floats;
  the cards one reads are nearly solid. A device that asks for less transparency or more contrast gets no glass.
- **Changed:** The header is in the blue of the menu. What one opens turns light blue, runs down out of the bar and is one shape with its list.
  The teams have a menu of their own, the search shows the places and the newest conversations before anything is typed, and the person's menu
  has the AI use and the choice of light or dark. The header of the design “Social” stays as it is.
- **Added:** the design *Crystal*: every surface is glass that blurs the coloured balls behind it. *Bold* is now called *Classic* and *Gerege* *Social*;
  one changes between the three in one's own menu. The values of the setting (`bold`, `gerege`) stay.
- **Changed:** The light blue of the open place in the menu runs into a frame of the same colour round the page.
- **Added:** The assistant's panel grows over the whole work area, with the earlier conversations beside it, and shrinks back with a button or Esc.
- **Changed:** «Documents» left the places of the menu: it is a link over «Fold the menu» that opens a new tab. The AI assistant left the menu
  too and opens from the AI button in the header, on a phone on the whole screen.
- **Added:** 20 kinds of chart with made-up data on the home page: over time, compared, parts of a whole, at work. Off at first; `BRAND_SAMPLES`, or
  Settings → Platform → General, switches them on.
- **Added:** a panel on the right: the AI button in the header opens it, to ask the assistant without leaving the page. A large screen makes room for
  it, a smaller one has it over the page. Closed, the page has the whole width.
- **Changed:** the assistant is called *AI assistant* and has a sign of its own. The blue ground is under the menu only; the work area stands beside it.
- **Removed:** the card *Ask the assistant* on the home page. The assistant is asked from its button in the header; recent conversations are in the search and in the assistant. The design “Social” keeps its own.
- **Removed:** the *New conversation* button in the header. A new conversation starts in *AI assistant*.
- **Changed:** the search, the notices and the person in the header, and the rows of a table, are one piece each instead of two.
  Every design and colour is on the page of the settings, without a dialog. Pages fill the width of the work area.
- **Fixed:** the spike at the corner of the frame when the first entry of the menu is the open one.
- **Changed:** Administration is no longer a menu entry of its own but the tab *Platform* of the settings, which are one screen: Personal, Team,
  Assistant, Platform. Administrators, developers and users are one list with a switcher. Blocks, apps and access are together under *Systems*;
  sandbox keys, registered apps, tasks and the report under *Development*. Details and actions open in a dialog, not on another page. Old
  addresses still work.
- **Added:** the design *Gerege*: a blue folder menu, one's systems and conversations in the middle, and the day, what to look at and the people of the
  team on the right. One press in one's own menu changes between it and the design before. It can be the platform's too (`brand.look`).
- **Changed:** The header is the top edge of the window, full width, with the menu and the page under it. The platform's name moved into it, and the
  person's name is shown in full.
- **Added:** a page *Appearance* in the settings: 10 designs, 14 ready colours, a colour of one's own, the strength of colour, light or dark. A choice
  shows at once, also in a system that is open in a tab. The platform's design (`brand.look`) is one of the 10. The new designs and colours are
  [Dashmason](https://dashmason.com)'s (MIT).
- **Changed:** the home page, the menu and the head after sign-in were taken out and made anew: a menu on a blue case, cards in colour, a chart of the
  week and a table of the systems. The head searches systems and conversations. The menu can be folded in. The drawings are free parts of
  [Dashmason](https://dashmason.com) (MIT, [web/src/parts](web/src/parts/LICENSE)).
- **Changed:** every search takes Cyrillic and Latin alike, with words in any order: Мөнхцэцэг, Munkhtsetseg and monhceceg are the same
  ([backend/pkg/find](backend/pkg/find/find.go), and `/look/find.js` for a page). The lists of Registries have a `find` parameter; one migration in
  the block's database.
- **Changed:** the administration finds a person by name, address or whole registration number, and gives the administrator's and the Developer right
  to whoever was found.
- **Added:** the Developer right and `/develop`, tasks given from ChatGPT: the assistant changes the code, and once the checks pass it is in use. Tasks,
  progress and reports are recorded, and Telegram is told ([docs/DEVELOP.en.md](docs/DEVELOP.en.md)). Absent unless set up. One migration.
- **Changed:** a home page after sign-in: what is here, what can be added, the systems to open and the assistant to ask, on one screen. The places
  moved from the head to a blue menu on the left. The assistant is at `/chat`; conversations stay at `/c/…`. Blocks have plain names and pictures.
- **Added:** Gate: a new block with which an administrator opens systems to the internet and closes them ([apps/gate](apps/gate/README.en.md)).
- **Added:** Registries: the system of an organization asks for a person or a company by the registration number (`data-lookup`). A grant has a
  purpose, an end and a number of requests a day. The block's database gets one migration.
- **Added:** Registries and Registration: lists of levels, such as provinces, districts and wards (`link.within`, `within`). `LABEL()` writes the
  name of a choice on a certificate.
- **Added:** Wallet: a new block to issue digital credentials, keep them and show a chosen part ([apps/wallet](apps/wallet/README.en.md)), by OpenID4VCI,
  OpenID4VP and SD-JWT VC. The wallet is a web page. There is no phone application yet.
- **Added:** CMS: a new block to write, review and publish many sites in many languages ([apps/cms](apps/cms/README.en.md)).
- **Added:** Scheduler: a new block for events, appointments, reminders and attendance ([apps/scheduler](apps/scheduler/README.en.md)), with GovStack's
  API and a page where people book a time at a service window. Alerts go by e-mail through Messaging. There is no SMS yet.
- **Security:** fixes from the audit of the backend and the web interface ([docs/SECURITY.en.md](docs/SECURITY.en.md)). A refresh token answers
  `invalid_grant` as soon as the consent is taken back or the workspace is closed. A first password or a change of e-mail may answer
  `second_factor_required` on an account that has a factor.
- **Added:** a page of what an outside assistant has sent: `/account/received`.
- **Fixed:** the administrator who switched Maintenance on can switch it off. A long question and attached documents reach the model whole. A
  package app takes files up to 64 MB and gets addresses with `%40` or `%2F` as they were sent. `deploy/restore.sh` restores a package
  app's schema with its owner.
- **Removed:** the microphone and "Read aloud" buttons, which never worked.
- **Added:** Payments: organisations that people pay register as merchants, and the treasury lets them in (`/v1/merchants`). QR codes follow the
  Bank of Mongolia's order A-1, and a merchant has one to print. `PAYMENTS_ACCOUNT` has to be the treasury's (bank 0090), or of the bank 0000 in a trial. One migration.
- **Added:** Payments: payments are matched with the treasury's ISO 20022 statement, and a transfer from any bank pays its bill (`payments.settle`,
  `PAYMENTS_ACCOUNT`). The page has trial card payments (`PAYMENTS_CARD`). The block's database gets one migration.
- **Added:** the front page of who is not signed in has links of its own at its foot (`FRONT_LINKS`, for Registration `REGISTRATION_LINKS`). Nobody signed in sees them.
- **Changed:** Registration's portal moves: every service and step has a small scene. One button stops all of it, and it starts stopped for
  those whose device asks for less motion.
- **Added:** Registration: an application can take two people. The applicant invites the other by a link or QR code, and each in turn reads,
  pays and signs with the e-ID on their phone (roles of the kind `party`, `signature` in the settings). The block's database gets one migration.
- **Added:** Identity tells services a person's common number: `common_number`. A citizen of Mongolia has their civil number for it, a foreigner is given thirteen digits. Mailboxes and `/me/readers` go by it.
- **Added:** Identity's `/me/profile` shows all that the people registry keeps of a person, and the organizations they represent (`IDENTITY_PEOPLE_SECRET`). Its key needs `data-read` too.
- **Removed:** Identity's claim `gerege_id`. Services register again with `common_number`. Mailboxes named by a Gerege ID have to be moved to the new number.
- **Added:** Identity keeps all that comes from e-ID in a people registry, and the organizations a person represents in another
  (`IDENTITY_RECORDS_KEY`, `IDENTITY_PEOPLE_REGISTRY`, `IDENTITY_ORGANIZATIONS_REGISTRY`). The block's database gets two migrations.
- **Added:** a block on the platform's own domain opens in a window of its own, where people sign in at the platform (`BLOCK_ADDRESS`,
  [docs/BLOCKS.en.md](docs/BLOCKS.en.md)).
- **Added:** Registration: the calls of an automatic step send `X-` headers (`headers`). A service can so record a person's consent at Consent
  and read from Registries by it.
- **Added:** Payments: a new block for what people pay to government ([apps/payments](apps/payments/README.en.md)). Systems send bills, people pay
  them at a page or at their bank, and each day is added up. Registration connects to it by settings alone. QPay has not been tried with a real
  account yet.
- **Changed:** Registration: taking a certificate back needs the reason (`{"reason": "…"}` in `POST …/results/{document}/revoke`; without it 400).
  Its holder is told and reads why. With `complaint` in the settings, the portal points whoever was refused, or lost a certificate, to
  the service that takes complaints.
- **Added:** Registration: somebody applies for another, a parent or a guardian for a child, whoever leads an organisation for it, or whoever
  the person gave a power of attorney on the portal's new page (`/v1/mandates`, `/v1/my/mandates`, `"for"` in `POST /v1/my/applications`).
  The application is the other's, and says who filled it in and by what right. People are named by the claim `REGISTRATION_PERSON_CLAIM`.
  The block's database gets two migrations.
- **Added:** Identity's page `/me/readers`: people see which systems have read what the state registries have about them, and when
  (`IDENTITY_REGISTRIES_URL`, `IDENTITY_REGISTRIES_KEY`). Where a mail domain is set, services can get a person's mailbox as the claim `email`.
- **Added:** Registration's page `/desk`: officials sign in as citizens do and decide under their own name, and not on what they applied for
  themselves (`REGISTRATION_DESK_ADDRESS`, `REGISTRATION_DESK_CLAIM`).

## [0.2.0] - 2026-12-27

- **Added:** two Nexus platforms can talk directly over their APIs (`LINK_NAME`, `LINK_KEY`, `LINK_PEERS`): signed requests over TLS 1.3, and
  messages that wait while the other platform is off and arrive once when it is back ([docs/LINK.en.md](docs/LINK.en.md)).
- **Removed:** `/api/v1/catalog/sync`, `/api/v1/catalog/status` and `/api/v1/catalog/overview`. The platform refreshes the catalogue itself.
- **Changed:** `migrate` stops without `DATABASE_URL`. It used to go to a database called `platform_db` without a word.
- **Security:** each of several password guesses sent at once counts towards the lockout; signing out everywhere leaves no token that was being given
  at that moment; OAuth's `prompt=login` and `max_age` are honoured; closing a workspace holds at once; the last administrator cannot be removed.
- **Security:** a public search in Registries takes no regular expression and at most 2 seconds. Too many searches at once are answered 429.
- **Fixed:** an application in long use was signed out (its chain of refresh tokens broke). One migration; the version before works with it.
- **Fixed:** one slow receiver held up all of a block's webhooks; they are tried for more than three weeks and not 45 hours; a key has at most 20.
  One migration in each block; the version before works with it.
- **Fixed:** Workflow gives a process the message that came while it was suspended, and one receiver that fails keeps a signal from no other;
  an automation of Registries sends more than 100 records in one go; Messaging does not send an SMS twice when it restarts; Registration tries a notice for a day.
- **Fixed:** an answer of the assistant was written into another conversation that was opened meanwhile. A question that was not taken comes back into the box. When
  the session ends the sign-in page opens, and when the server fails the page says so.
- The first page loads half as much; each write asks the database one or two questions fewer.
- **Changed:** on Identity's sign-in page Passkey and Authenticator are two buttons in one row, after the e-ID and the accounts. The fields
  of the code open with its button.
- **Changed:** the platform, Registration's portal and Identity's `/me` have one standard head: the logo, the name and the places in words on
  the left, the person on the right. On a phone the places are in the ☰ menu. Signing out is in the person's menu. On the front page the language is a
  switcher, «МН | EN». Blocks take the same head from `/look/head.css` and `/look/head.js`.
- **Added:** a block can exchange data with other organizations through an X-Road security server. It answers the server on a port of
  its own (`MEDIATOR_PORT`), knows the asking system by its name in X-Road (`key add … -member`) and calls out through `MEDIATOR_URL`.
- **Fixed:** on a phone the menu of Identity's `/me` opened out of sight once the page was scrolled. It opens under the head now and
  closes with a tap beside it; the head stays in sight.
- **Changed:** the assistant's connections are cards, and only services people know are left: Google Drive, Google Meet and
  Calendar, Gmail, Google Docs, Google Sheets. An administrator enters the deployment's Google OAuth client once, under
  Administration → Keys → "Google connections" (or `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`), and each person then connects with
  their own Google account. The earlier catalogue (Canva, Figma, Linear, Notion and so on) and the form for one's own MCP address are gone; a
  migration deletes connections to that catalogue, and addresses people added themselves stay.
- Settings and Administration are cards: one for each group, and each setting has a plain name, one line and a switch where it is on or off.
  Keys are grouped by service. Technical names and full descriptions are under "Details".
- The language is changed only on the front (sign-in) page; there is no button inside the platform or on the portal's other pages.
- Many platforms run from one image: `BRAND_NAME` is what one is called and `PLATFORM_PLACES` the parts of the web it shows, and `DOCS_URL` adds a menu item for its documents.
- **Changed:** registering apps and taking trial keys, and their API (`/api/v1/oauth-clients`,
  `/api/v1/sandbox-keys`), are only on a platform with `developer` in `PLATFORM_PLACES`. Apps that were
  registered before keep working.
- The page of apps is two: *Blocks* (`/blocks`) and *Apps* (`/apps`). A block says so with the new `block` of its manifest.
- The platform has the sign of Nexus and its favicon. Every design, block and sign-in page is in one typeface, Manrope.
- The platform's design can be changed: bold, and soft, after docs.nexus.gerege.net. An administrator sets the platform's with
  `brand.look` (`BRAND_LOOK`), a person their own in Settings → General. The tabs of the blocks follow.
- The portal of the Registration block takes a name of its own from `REGISTRATION_NAME`, and its logo and favicon from `REGISTRATION_LOGO` and `REGISTRATION_ICON`. A logo stands in place of the name, and the menu is on one row with it. The page that checks certificates has the same head as the rest.
- The sign-in button can show the logo of the sign-in provider in place of its name: `SSO_CLIENT_PROVIDER_LOGO` on the platform, `REGISTRATION_SIGNIN_LOGO` in the portal of Registration.
- The logo leads to the front page on the sign-in pages too, the platform's and the Identity block's.
- `IDENTITY_THEME` chooses the look of the Identity block's sign-in pages: empty is the platform's, `glass` a clear card over light blue. `IDENTITY_LOGO` is their logo.
- The Identity block's `/me` has a menu: overview, ways to sign in, browsers, services, history, profile, help and settings. It shows the level of the sign-in and the time left, and a button changes light and dark. The history can be read by data given or signing in, and goes back page by page.
- At the Identity block people sign in with a Google, Apple, Facebook or X account (`IDENTITY_GOOGLE_*`, `IDENTITY_APPLE_*`, `IDENTITY_FACEBOOK_*`, `IDENTITY_X_*`), at the level `low`. The first time they show their e-ID once, which links it; after that the account does. One migration: the version before does not work with it. A platform says with `SSO_CLIENT_ACR_VALUES` which level will do for it.
- The Identity block has a page for the person, `/me`: the browsers they are signed in in, what they agreed to and their history. They
  end any of it there, or close their access altogether. A sign-in from a new browser is written to their mailbox
  (`IDENTITY_MESSAGING_URL`, `IDENTITY_MESSAGING_KEY`, `IDENTITY_MAIL_DOMAIN`). There they can also add a passkey (level `substantial`) or an authenticator application (`low`), for the
  services that take those levels; the others take the e-ID alone, as before. Two migrations, which the previous release works with.
- Signing out of the Identity block signs out of the services too: a service registered with `backchannelLogoutUri` is
  told by the block (OpenID Connect Back-Channel Logout). The platform listens at
  `/api/v1/auth/sso/backchannel-logout`. One migration in each, which the previous release works with.
- A service says how sure a sign-in at the Identity block has to be with `acr_values` (`low`, `substantial`, `high`), and
  learns it from `acr` and `amr`. For one that says nothing, nothing changes.
- The Identity block gives `gerege_id`, the Gerege ID that e-ID Mongolia says, to a service registered with a key that has
  `identity.introspect`, when the person agrees. One migration: open sign-ins end, and people use their phone once more.
- The Identity block is a single sign-on now: a browser in which somebody has signed in by phone is not asked again
  by the next service for eight hours, and `/oidc/logout` ends that. Software such as GitLab and Nextcloud connects
  with a `clientSecret`. One migration.
- The Identity block signs people in with the same page as the platform: e-ID Mongolia's button and dialog, the register
  number, and the application on the same phone. A platform that signs people in only there has a front page with one button.
  On a phone, the tab that the application opens finishes the sign-in. After signing out, `/oidc/logout` sends
  people back to the service.
- Signing out of the portal signs out at the sign-in provider too (`end_session_endpoint`), and comes back.
- The platform itself can sign people in through the Identity block: `SSO_CLIENT_ISSUER`, `SSO_CLIENT_ID`,
  `SSO_CLIENT_SECRET`, `SSO_CLIENT_EID=true`. Accounts opened by e-ID, and what they may do, stay. Should the block
  be down, `SSO_CLIENT_LOCAL_LOGIN=true` opens the platform's own sign-in again.
- The platform, the applicants' portal and the blocks have one look: one blue, the typefaces
  Montserrat and Fira Sans, light and dark. The colours are in `web/src/styles.css` and
  `backend/pkg/blocksdk/look`.
- The platform's menu is at the top of the page, with the apps that open in a tab.
- The portal opens on a home page, `/portal`, with a search, the applications of the person
  signed in, and the services. All of the services are at `/portal#/services`.
- The menus of Registration and Workflow are shorter: what is set up once is under Тохиргоо.
- Every block serves the files of its look from `/look/`. A proxy that lets only some
  addresses through has to let this one through.
- Workflow runs more of BPMN: business rule tasks, event sub-processes, transactions, compensation,
  loops by a condition, and the events conditional, link and escalation.
- Digital Registries gives rights to people, groups, the staff of a system and roles, and can ask
  the Consent block each time (`CONSENT_URL`, `CONSENT_KEY`). It relates records many to many, deletes many at
  once, shares links for some people only and with a QR code, and runs JavaScript in triggers where
  `REGISTRIES_SCRIPTS=1`. One migration, which the previous release works with: it lets nobody in by
  the new kinds of rights and links.

Faults that a review of the platform and every block found, put right. Please
read this before upgrading; the lines marked **check** need something from the
people who run it.

**Platform**

- Linking or removing a way of signing in (e-ID, Google and the others) needs a
  sign-in of the last 10 minutes, made with the account's passkey, e-ID or
  authenticator app when it has one.
- An account opened through `SSO_ISSUER` gets the address only if the provider
  says it verified it (`email_verified`). **Check** that yours sends it: without it
  new people have an address ending in `@identity.invalid`, and the Registration
  block does not know an official by it.
- Signing out everywhere, a withdrawn consent and a suspended workspace also end
  OAuth codes that were not exchanged yet.
- A founder who deletes a suspended team, and takes that back, no longer reopens
  it. Administrators can suspend a team that is being deleted.
- In teams founded from now on an app's permissions are given when it is installed,
  as the app says. Teams that exist keep what they have.
- A permission belongs to one app, and the platform's own to none. **Check** a
  registry of your own: a catalogue where two apps declare the same one is refused.
- **Check** `SELECT app_id, slug FROM platform.packages WHERE slug LIKE '%-tenant'`: a
  package with such a slug leaves the store until it has another.
- One address may have 100 requests waiting for their body, and post 300 sign-outs a
  minute from other sites.
- Migrations: two in the platform, one each in Identity, E-Signature and Consent. They
  are applied as usual, and the previous release works with them, so going back needs only
  the older image.

**Registration**

- A certificate is handed over once every fee is paid, dated from the approval.
- An application that was sent back goes to the roles that it concerns after the
  correction, too.
- At the block's own portal nobody types what comes from the sign-in. **Check**
  services that require such a field: eidmongolia.mn gives no e-mail or phone, so
  give those a default (`applicant.email`) instead of a claim, and publish again.
- Applicants give only the documents that they are asked for. Tables have at most
  500 rows, a scan 13 megapixels, and a person 240 requests a minute.
- `/applications` with `X-RegistrationBB-User` shows what that operator's groups have
  a task of. A key's `/v1/statistics` names no officials.

**Digital Registries**

- `*` in a grant is every service, and not `manage`. **Check** systems that manage a
  database with `*` alone: they need `manage` as well.
- An automation stops when the key that saved it is revoked: save it again.
- A field that was marked personal or secret is so in the older versions too, and
  what is in a masked group cannot be searched.
- A file that a person sent is theirs until a record has it. A portal sends the
  person's token both when it uploads and when it writes, or neither time.
- The log keeps only the host that an automation sends to. **Check** addresses with
  a token in them: what was logged before stays, so change those tokens.
- A database is not made with a person's token.
- A new link to another's database needs `data-exists` there without a filter and
  with the field shown.

**Workflow**

- One value, timer or job that fails no longer holds up the other processes. A date
  after the year 9999 stops only its instance.
- A regular expression ends after a second, and a script makes texts of at most 4 MB.
- Processes that start each other by signals or messages end after 50.

**Messaging**

- A repeat is at most five years, a message has at most 100 copies, and copies count
  in the 5000 recipients.
- A redirect of the SMS gateway is not followed. **Check** that `SMS_URL` is the
  gateway's own address.

**Consent**

- `GET /service/verification/consent-record/{id}/` has `inForce`. **Check**
  systems that read `optIn` there: only `inForce` says whether the consent counts.
- Forgetting a person takes back an older consent that would count again.
- A consent signed before the person's last answer is refused, and a shared revision
  is checked in every field.

**Identity and E-Signature**

- Five asks in ten minutes are counted before the phone rings, and starting over
  does not begin them anew.
- A `code_verifier` for a code that was asked for without a `code_challenge` is refused.
- A certificate that its owner suspended or revoked in the block signs nothing there.
- The signing page has a limit of its own, and nobody gets a pseudonym that somebody
  else gave up.

## [0.1.0] - 2026-12-25

The first open source version, under Apache 2.0.

- API timestamps are ISO 8601 in UTC.
- A JSON body that is not valid UTF-8 is refused.
- `POST /api/v1/admin/users/search` replaces `GET /api/v1/admin/users?q=`.
- The API can serve TLS 1.3 itself: `TLS_CERT_FILE` and `TLS_KEY_FILE`.
- Calls to other systems need TLS 1.3. `OUTBOUND_TLS_MIN_VERSION=1.2` allows an
  older one.
- Mutual TLS with e-ID always uses TLS 1.3. The example deployment takes the certificate from
  `deploy/certs`.
- An e-ID sign-in with a revoked certificate is refused. The server must reach
  `ocsp.eidmongolia.mn`; `EID_REVOCATION` says what happens when it cannot.
- `POST /api/v1/conversations/search` replaces `GET /api/v1/conversations?q=`, and
  `POST /api/v1/shares/open` replaces `GET /api/v1/shares/{token}`. A share link is
  now `/s#token`; links made before still open.
- The documents are in Mongolian and in English.
- Security events are marked in the log, without personal data.
- A base for GovStack building blocks (`backend/pkg/blocksdk`, `apps/new-block.sh`), and
  GovStack's own API tests in CI.
- The Messaging building block (`apps/messaging`).
- The Consent building block (`apps/consent`).
- The Identity building block on eidmongolia.mn (`apps/identity`).
- The E-Signature building block on eidmongolia.mn (`apps/esignature`).
- The Digital Registries building block (`apps/registries`).
- The Workflow building block, with a process engine and a BPMN designer of its own (`apps/workflow`).
- The Registration building block, with a designer of services, a portal and certificates (`apps/registration`).
- Workflow and Identity no longer stop answering when very many requests come at once.
- Example deployment, backup and restore scripts, and an OpenAPI document.
