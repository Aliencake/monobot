---
description: Run the Go verification suite and diagnose failures
---

Run the formatting check, `go test -race ./...`, `go build ./...`, and `golangci-lint run ./...` through the normal tools and permission flow. Do not bypass failures or weaken tests to make them pass. Report each failing command and its root cause, then fix only failures within the requested scope after confirming it with the current task.

Additional scope, if supplied: $ARGUMENTS
