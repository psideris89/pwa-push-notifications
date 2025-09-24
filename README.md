# Run

### 1) Generate keys and paste into .env

```bash
cd server
go run genkeys.go
```

### 2) Start the server

```bash
go run main.go
```

### 3) Start the static web and expose it via grok

Requires `serve` to be installed via npm.

```bash
cd web
npx serve . -l 3000 -s   # or: npm i -D serve && npx serve . -l 3000 -s
ngrok http http://localhost:3000
```

### 4) Configure and start ngrok to expose the app and api
Use `ngrok config edit` and set the below endpoints config
```yaml
version: "3"
agent:
    authtoken: ... # Don't change that, it should already be present

endpoints:
  - name: web            # exposes localhost:3000
    upstream:
      url: http://localhost:3000

  - name: api            # exposes localhost:8080
    upstream:
      url: http://localhost:8080

```

Start ngrok with `ngrok start web api`

<u>After ngrok starts you can use the generated url to update the SERVER_URI in the app.js and repeat step 3.</u>

### 5) Visit the url (https://...) ngrok generated
#### Android
- Click enable notifications and click accept.
- Click subscribe
- Call the server to generate a notification

To generate a notification you can use the terminal
```bash
curl -X POST http://localhost:8080/api/notify \
  -H 'Content-Type: application/json' \
  -d '{
    "topic":"tournament:123",
    "title":"Brackets published",
    "body":"Your division is live. First match at 13:20 on Mat 3.",
    "data": { "url": "/t/123?division=blue-76kg" }
  }'
```

#### IOS
- From the browser use share button and select `Add to Homescreen`
- Close browser and open app from the homescreen (new icon should have been added)
- Click enable notifications and click accept.
- Click subscribe
- Call the server to generate a notification
