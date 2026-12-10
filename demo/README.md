# Demo

A small shop service that serves three routes, requests two of them and exits.
From the repository root, build the tool and the demo, then run it against a collector on `localhost:4319` with the collector's token:

    go build -o /tmp/otherlode-go ./cmd/otherlode-go
    cd demo && OTHERLODE_INCLUDE_PACKAGES=example.com/demo /tmp/otherlode-go build -o /tmp/demo-app .
    OTHERLODE_EXPORT_URL=http://localhost:4319 OTHERLODE_AUTH_TOKEN=<the collector's token> OTHERLODE_FLUSH_INTERVAL_SECONDS=1 /tmp/demo-app

The demo waits two flush intervals and three seconds before it exits, so it takes about five seconds with the interval at 1.
It can exit before a failed send prints a warning, so check the service in Otherlode once it ends.
