<p align="center"><img src="assets/icon.png" alt="Leafen Messenger" width="112"></p>

<h1 align="center">Leafen Messenger</h1>

<p align="center"><b>The open-source Slack alternative.</b><br>
Made to let you bring your Slack and keep working the way you do now.</p>

<p align="center"><sub>Version 0.11.1 · comes with Leafen 1.0.2</sub></p>

<p align="center">
  <a href="https://leafen.org"><b>Download</b></a> ·
  <a href="#get-started">Get started</a> ·
  <a href="#moving-from-slack">Move from Slack</a> ·
  <a href="https://github.com/leafen-org/leafen/blob/main/docs/guide/messenger.md">Guide</a>
</p>

<p align="center"><img src="assets/tour.webp" alt="The messenger in use: a message comes into a channel, a reply is typed and sent, and people react to it" width="800"></p>

## Why Leafen Messenger?

💬 **You already know how to use it.**<br>
Channels, threads and direct messages. Anyone who has used a work chat will find their way around.

🔓 **No paid plan.**<br>
Every feature is free and open source, enterprise ones like SCIM and audit logs included.

🚚 **What you have comes with you.**<br>
Give it the ZIP that Slack exports, and channels, threads and reactions come in at their own times. [How to move](#moving-from-slack)

🤖 **Your bots and agents too.**<br>
A bot you wrote for Slack points at your server: the address and the token change, the rest stays. AI agents connect over MCP, as you and with your rights.

🏠 **Your conversations stay in your hands.**<br>
Everything is in one folder, on a computer or a server of your own.

## Get started

Leafen Messenger comes with Leafen, which signs people in and keeps their data. Get the desktop app from [leafen.org](https://leafen.org), or run a server with Docker:

```sh
curl -fsSLO https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml
docker compose up -d
docker compose exec leafen leafen setup link
```

The last line prints the address to open. Press **Messenger** on the start screen, then **Turn on**. More is in the [install guide](https://github.com/leafen-org/leafen/blob/main/docs/install.md).

## What is Leafen?

<p align="center"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/whole-work-dark.webp">
  <img src="assets/whole-work-light.webp" alt="Leafen at the top, and its apps below it: Pages, Messenger, Drive, Office, File Collection, Team Quiz, Approvals and Daily Briefing. Under them, faint, five being made: Calendar, Booking, Monitoring, Web Alerts and Signage" width="760">
</picture></p>

Every kind of app, in one place you run yourself: notes, chat, files and documents. One account opens them all, for you alone or for a whole company. Your AI agents work in them too, and every feature is free.

<p align="center">
  <a href="https://github.com/leafen-org/leafen">Pages</a> ·
  <b>Messenger</b> ·
  <a href="https://github.com/leafen-org/leafen-drive">Drive</a> ·
  <a href="https://github.com/leafen-org/leafen-office">Office</a> ·
  <a href="https://github.com/leafen-org/apps"><b>All the apps</b></a><br>
  <sub>A new server starts with Pages. Turn on the others from its start screen. The faint ones are being made.</sub>
</p>

## See it in use

### Bring your messages from Slack

Give it the ZIP that Slack exports. Channels, threads and reactions come in at their own times.

<p align="center"><img src="assets/move.webp" alt="A Slack export is given to the import page, people are matched, 275 messages in four channels come in, and an old thread opens with its reactions" width="800"></p>

### Your Slack bots answer here

Point a bot you wrote for Slack at your server. The address and the token change, the rest stays.

<p align="center"><img src="assets/bot.webp" alt="Someone asks the bot Stockroom about linen samples; it answers with the numbers and two buttons, and pressing one orders more" width="800"></p>

### Threads beside the channel

Answer next to the channel and leave the channel to everyone else. React, mention someone, send a message later, or ask to be reminded of one.

<p align="center"><img src="assets/thread.webp" alt="A thread opens beside the channel, a reply is typed and sent, and a colleague answers" width="800"></p>

### A canvas in every channel

Keep the plan in a tab of the channel it belongs to: words, checklists, tables and files on one page.

<p align="center"><img src="assets/canvas.webp" alt="The Moving day canvas opens in a tab of its channel, a line is added to its checklist and another is ticked off" width="800"></p>

## What it does

- **Apps and bots.** Paste a Slack app's manifest as it is. Slash commands, shortcuts, the Events API, Socket Mode and incoming webhooks are here.
- **Workflows.** Request forms, daily updates and welcomes for new members, from a template or from scratch.
- **Files up to 1 GiB each.** Pictures, videos, PDFs and Office files open right there.
- **Channels with other organizations.** Each side works in its own Leafen.
- **For administrators.** Guests, company groups over SCIM, data loss prevention, analytics, and an audit log your security tools can read.
- **Calls,** with cameras and screen sharing. They are still being tried out.
- **58 languages,** in light and dark.

## For the bots you wrote

```python
from slack_sdk import WebClient

client = WebClient(token="xoxb-...", base_url="https://your-server/messenger/api/")
client.chat_postMessage(channel="#ops", text="Backup finished")
```

The token comes from an app you make in the messenger. Try a bot before you rely on it. An AI agent connects over [MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md), as you and with your rights.

## Moving from Slack

1. In Slack, open the workspace settings › **Import/Export data** › **Export**, and download the ZIP.
2. Give it to **Import data** here, and look over who is who and which channels come.
3. Start. Everyone goes on working while it is brought in.

While the team moves over, channels on both sides can be joined: what is written in one shows in the other. [How to move](https://github.com/leafen-org/leafen/blob/main/docs/guide/messenger.md#moving-from-slack)

## What it doesn't do

- **No AI is built in.** Connect the agent you already use.
- **No desktop or phone app of its own.** It opens in the browser and in Leafen's desktop app.

What works differently from Slack on purpose, and why, is in [Differences](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-slack.md).

## Questions

<details>
<summary>Do bots written for Slack work here?</summary>

The messenger answers Slack's Web API at `/messenger/api/` and Slack's MCP tools at `/messenger/mcp`. A bot or script written for Slack points at your Leafen instead of slack.com, with a token from an app made in the messenger. Try a bot before you rely on it; where it differs from Slack is in [Differences](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-slack.md).

</details>

<details>
<summary>Can my team use both while it moves?</summary>

Yes. **Slack connection** joins channels here to channels on Slack: messages, replies, reactions and files from either side show in the other, under their writer's name ([Moving from Slack](https://github.com/leafen-org/leafen/blob/main/docs/guide/messenger.md#moving-from-slack)).

</details>

<details>
<summary>What about people who have no account here yet?</summary>

What they wrote comes under their names. Once they have joined, say who they are, and it becomes theirs.

</details>

<details>
<summary>Can I undo an import?</summary>

Yes. **Reverse Import** takes away the messages and files it brought, and the channels it made that nobody has written in since. Importing a later export of the same workspace adds what is new, and nothing comes twice.

</details>

<details>
<summary>Do messages reach my phone?</summary>

Yes, through the phone's browser: on Android once you allow notifications, on an iPhone or iPad once Leafen is on the Home Screen ([how](https://github.com/leafen-org/leafen/blob/main/docs/guide/desktop-and-phone-apps.md)).

</details>

## Report a problem

Tell us in [Leafen's issues](https://github.com/leafen-org/leafen/issues): the messenger's are kept there too. The agent you use can [write the report with you](https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md).

## Work on it

Leafen Messenger is built inside [Leafen](https://github.com/leafen-org/leafen), as part of the one program Leafen is. You need git, Go 1.27 and Node.js 22.12 or later. Get Leafen, and its `scripts/apps.sh` puts this repository in the folder `leafen-messenger/` there:

```sh
git clone https://github.com/leafen-org/leafen.git
cd leafen
sh scripts/apps.sh
```

Change it in that folder, and build and test it from Leafen's top folder:

```sh
npm --prefix web ci --ignore-scripts
npm --prefix leafen-messenger/messenger-web ci --ignore-scripts
npm --prefix leafen-messenger/messenger-web run build
go vet leafen.org/leafen/leafen-messenger/...
go test leafen.org/leafen/leafen-messenger/...
```

- `messenger/`: the server's part, in Go
- `messenger-web/`: the screens, in React
- `bench/messenger/`: measures the store with made-up messages
- `contracts/`: what the server and the screens say to each other, which both sides' types are generated from

What the apps share is in Leafen: `shared-web/` for the screens and `internal/` for the server. Building the whole program, committing a change here, and which commit of this repository goes with which Leafen are in Leafen's [development guide](https://github.com/leafen-org/leafen/blob/main/docs/development.md#the-messenger-the-drive-and-the-office); how to send a change is in its [contributing guide](https://github.com/leafen-org/leafen/blob/main/CONTRIBUTING.md).

## License

Leafen Messenger is [AGPL-3.0-only](https://github.com/leafen-org/leafen-messenger/blob/main/LICENSE), as Leafen is. The connection contracts (`contracts/`) and the benchmark tool (`bench/`) are Apache-2.0, and [NOTICE](https://github.com/leafen-org/leafen-messenger/blob/main/NOTICE) lists what is others' work.

<sub>Slack is a product we respect, and a trademark of Salesforce, Inc. Leafen Messenger is part of an independent open source project with no affiliation with, sponsorship by or endorsement from its owner; the name is used only to describe the way of working Leafen Messenger carries on. The people and the company in the pictures are made up.</sub>
