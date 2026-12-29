# Kiara

A voice desk assistant for my family, running on old devices (32-bit netbook, Android 4.2 tablet, iPad 1).

| Robot face | Menu |
|---|---|
| ![Two glowing blue eyes on a black screen](docs/img/face.png) | ![Menu with fifteen tiles, from chat and mail to tasks and calendar](docs/img/menu.png) |
| **Task lists** | **GitHub page** |
| ![The shared family task list](docs/img/tasks.png) | ![Open pull requests with their test status, and recently merged ones](docs/img/github.png) |

The netbook's own screen, with live agent jobs, tasks, system load and an event log:

![Text-style dashboard with a rotating neural net and boxes for agent jobs, today, system and stream of thought](docs/img/netbook.png)

Screenshots use made-up data.

<!-- Photo of the real devices goes here: docs/img/devices.jpg -->

## Architecture

```mermaid
flowchart LR
  subgraph home[Home network]
    tablet[Android 4.2 tablet<br>robot face, microphone, voice]
    ipad[iPad 1, phones, computers<br>browser]
    subgraph netbook[32-bit netbook, Debian 12]
      server[kiara<br>Go server]
      db[(SQLite)]
      screen[kiara-ekran<br>draws on /dev/fb0]
    end
  end
  tablet <-->|HTTP + SSE| server
  ipad <-->|HTTP + SSE| server
  screen <-->|local HTTP + SSE| server
  server --- db
  server -->|tool use| claude[Claude API]
  server -->|speech to text| groq[Groq Whisper]
  server -->|text to speech| tts[Google TTS]
  mcp[Claude app] -->|MCP, secret URL| server
```

A spoken question goes from the tablet to Groq as audio and comes back as text. Simple requests are answered by Go code, the rest go to Claude, and the answer is shown on the face and spoken.

## Technical decisions

- **Go:** the netbook is i386 with 1 GB of RAM, and a cgo-free build gives one file to copy over.
- **ES5 pages:** the tablet's Chrome 42 and the iPad's iOS 5 Safari cannot run modern JavaScript.
- **SSE instead of WebSocket:** the iPad 1 (iOS 5) cannot speak the current WebSocket protocol.
- **Drawing straight to the framebuffer (`/dev/fb0`):** the netbook's own screen needs no desktop and no browser.
- **Spending limits in code:** there is a monthly AI budget and a daily and monthly character limit for voice, and the voice counter is written before each request is sent.
- **No model for simple jobs:** time, arithmetic, reminders and weather never reach the model.

## Features

- Talk or type to the robot in Turkish or English; it answers on screen and by voice.
- Personal, family and shopping task lists, updated live on every screen.
- Timers, reminders, notes, a calendar, Pomodoro, weather and UV, a morning summary, music and photos.
- Family messages, habits, chore rotation and a weekly meal menu.
- Each person has their own PIN, language, robot name, colors and accessories.
- GitHub tracking for the pull requests my coding agents open: GitHub Actions results, reviews waiting and merges, as cards, a page and the netbook's "agent jobs" box. Read-only.
- New mail cards from Gmail, also read-only.
- An MCP server, so the Claude app can manage tasks and show cards on the robot's face.

## How it was built

Product, design and hardware decisions, deployment and on-device testing by me; code written with Claude Code.

Developed in a private repository; this public copy starts from a cleaned snapshot, so the history is short.

## Limitations

- There is no wake word; a conversation starts with a touch.
- It relies on hosted APIs (Claude, Groq, Google).
- There is no CI; tests run locally.
- It uses plain HTTP on the home network with 4-digit PINs, so it should not be exposed to the internet.
- Code comments and identifiers are mostly in Turkish.

## Setup

You need Go 1.26.0 or newer.

```
git clone https://github.com/ecedeliormanli/kiara-desk-assistant.git && cd kiara-desk-assistant
go test ./...
GOOS=linux GOARCH=386 CGO_ENABLED=0 go build -o build/kiara ./cmd/kiara
```

To try it on your own computer, add a user, start the server and open http://localhost:8080:

```
go run ./cmd/kiara kullanici-ekle -db build/dev.db -ad Efe -pin 1234
go run ./cmd/kiara serve -db build/dev.db -adres :8080 -yedek-klasoru build/yedek -muzik-klasoru build/muzik -foto-klasoru build/foto
```

To install it on the netbook over SSH (Debian with systemd) and add the first user:

```
KIARA_HOST=<user>@<netbook-ip> ./scripts/deploy.sh
ssh -t <user>@<netbook-ip> 'sudo -u kiara kiara kullanici-ekle -ad Efe -pin 1234'
```

Keys and household settings are listed in [.env.example](.env.example); on the netbook they go in `/etc/kiara/kiara.env`. All of them are optional, and a feature without its setting stays off.

The full guide, in Turkish, is in [docs/README.tr.md](docs/README.tr.md).

## License

[MIT](LICENSE). The netbook screen uses IBM Plex Mono, under the [SIL Open Font License](internal/ekran/yazi-LISANS.txt).
