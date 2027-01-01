# Developing from ChatGPT

[Монгол](DEVELOP.md) · **English**

A person with the Developer right tells ChatGPT, or another assistant that speaks MCP with OAuth, what they want. The
assistant reads the code, changes it and has it checked. Once the checks pass, the system runs the new version. Every
step is recorded at `/develop`.

Where `DEVELOP_PROJECTS` and `DEVELOP_DEPLOYER_SECRET` are not set, a platform has none of this.

## How it goes

1. The assistant records the task (`start_task`), or takes one that a person wrote at `/develop`.
2. It reads the code (`find_files`, `search_code`, `read_file`) and changes it on the task's branch (`change_files`).
3. `deploy_task` opens a pull request, and the repository's GitHub Actions check it. When they fail, the end of the log goes back to the assistant, which mends it.
4. When they pass, the deployer starts the new version. If it does not come up, the earlier one is put back.
5. Only after it runs does `main` move. The branch `released` names exactly what runs.

The assistant follows with `follow_task` and tells the chat. The work goes on when the chat is closed; news then comes by
the bell of Nexus and by Telegram. A finished task is undone at `/develop/<number>` or with `undo_task`: that is a new
task, whose earlier code is checked and deployed again.

`/develop/report` adds up a period: tasks begun, finished and sent back, by system and by person, to print or to take as CSV.

## Setting it up

| | |
| --- | --- |
| `DEVELOP_PROJECTS` | JSON: `{"plan": {"name": "Planning", "repo": "owner/name", "site": "https://…", "paths": ["plan/", "README.md"]}}`. No file outside `paths` is changed |
| `DEVELOP_DEPLOYER_SECRET` | The deployer's secret, at least 32 characters |
| GitHub token | Settings → Platform → Keys, or `DEVELOP_GITHUB_TOKEN`. Fine-grained, for these repositories only: Contents and Pull requests read and write, Actions read |
| Telegram | Settings → Platform → Keys, or `DEVELOP_TELEGRAM_TOKEN` and `DEVELOP_TELEGRAM_CHAT`. The chat gets the number, title, system and link; never code or a log |
| The right | Settings → Platform → People: find the person by name (Cyrillic or Latin), registration number or email, then “Grant” |

Each repository needs GitHub Actions that run on a pull request: code without checks is not deployed.

In ChatGPT, turn on Developer mode in the settings and add `https://<platform>/api/v1/mcp/develop` with OAuth.
`/develop` has the steps and an example to copy.

## The deployer

A program of its own on the server where the systems run. Nexus never connects to it; it comes and asks. Three
requests, all with `Authorization: Bearer <DEVELOP_DEPLOYER_SECRET>`:

| Request | |
| --- | --- |
| `POST /api/v1/develop/deployer/next` `{"live": {"plan": "<commit>"}}` | `204`, or `{"task", "project", "commit"}`. Work without an answer is given again |
| `GET /api/v1/develop/deployer/source/{task}` | The commit's files, tar.gz |
| `POST /api/v1/develop/deployer/result` `{"task", "ok", "detail"}` | `204`. `detail` goes to the assistant: send no log that may hold something of people |

`live` is the commit that runs. If anything outside `paths` (a migration, `go.mod`) lies between it and the task's
commit, there is no deployment: the team releases that first.

## What it cannot do

- `.sql`, `go.mod`, `go.sum`, `Dockerfile`, and files that begin with a dot, such as `.github/`, are not changed, even when `paths` names them. Migrations run with every right on the database.
- One deployment at a time for each system.
- When a Developer loses the right, their assistant's connection stops: the right is read at every call.

**Mind this.** Code that passes the checks runs although no person has read it, and it reaches that system's data. Give
the right only to people who answer for what the code does, and do not let the assistant read documents or pages you do not trust.
