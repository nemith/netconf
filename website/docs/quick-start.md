---
title: SSH Quick Start
description: Establish a NETCONF session over SSH and read the running configuration.
---

Use this example to connect over SSH and read the running configuration without
changing the device. Enable NETCONF on the device and
provide an account with permission to read its configuration.

```sh
go get nemith.io/netconf
```

Set `NETCONF_ADDR` to the device's `host:port` (usually port 830),
`NETCONF_USER`, and `NETCONF_PASSWORD`. Host keys are read from
`~/.ssh/known_hosts` by default; set `NETCONF_KNOWN_HOSTS` to use another file.
The device's trusted host key must already be in that file.

```go title="main.go"
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	ncssh "nemith.io/netconf/transport/ssh"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	knownHostsPath := os.Getenv("NETCONF_KNOWN_HOSTS")
	if knownHostsPath == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		knownHostsPath = filepath.Join(homeDir, ".ssh", "known_hosts")
	}
	hostKey, err := knownhosts.New(knownHostsPath)
	if err != nil {
		return err
	}
	config := &ssh.ClientConfig{
		User:            os.Getenv("NETCONF_USER"),
		Auth:            []ssh.AuthMethod{ssh.Password(os.Getenv("NETCONF_PASSWORD"))},
		HostKeyCallback: hostKey,
	}

	setupCtx, cancelSetup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSetup()
	tr, err := ncssh.Dial(setupCtx, "tcp", os.Getenv("NETCONF_ADDR"), config)
	if err != nil {
		return err
	}
	s, err := netconf.NewSessionContext(setupCtx, tr)
	cancelSetup()
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, s.Close(ctx))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, s)
	if err != nil {
		return err
	}
	fmt.Printf("%s\n", data)
	return nil
}
```

`NewSessionContext` takes ownership of the transport, including closing it if
setup fails. Canceling `setupCtx` after successful establishment leaves the
session usable. Each RPC gets its own deadline, and cleanup uses a fresh context.

`GetConfig.Call` checks NETCONF errors and returns the XML content inside the
reply's `<data>` element. Continue with [RPCs and XML](rpcs.md) to decode that
content into your own types.
