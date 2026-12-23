package netconf_test

import (
	"context"
	"log"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"nemith.io/netconf"
	"nemith.io/netconf/pool"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/transport"
	ncssh "nemith.io/netconf/transport/ssh"
)

const sshAddr = "myrouter.example.com:830"

func Example_pool() {
	hostKeyCallback, err := knownhosts.New("/path/to/known_hosts")
	if err != nil {
		panic(err)
	}
	config := &ssh.ClientConfig{
		User:            "admin",
		Auth:            []ssh.AuthMethod{ssh.Password("secret")},
		HostKeyCallback: hostKeyCallback,
	}
	p := pool.New(func(ctx context.Context) (transport.Transport, error) {
		return ncssh.Dial(ctx, "tcp", sshAddr, config)
	},
		pool.WithMaxSessions(2),
		pool.WithIdleTimeout(5*time.Minute),
		pool.WithAcquireRetry(func(attempt int, err error) (time.Duration, bool) {
			return time.Duration(attempt) * time.Second, attempt < 3
		}),
	)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = p.Close(ctx)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := (&rpc.Get{}).Call(ctx, p)
	if err != nil {
		log.Print(err)
		return
	}
	log.Printf("State: %s", data)

	s, err := p.Acquire(ctx)
	if err != nil {
		log.Print(err)
		return
	}
	defer s.Release()
	data, err = rpc.GetConfig{Source: rpc.Running}.Call(ctx, s)
	if err != nil {
		log.Print(err)
		return
	}
	log.Printf("Config: %s", data)
}

func Example_ssh() {
	hostKeyCallback, err := knownhosts.New("/path/to/known_hosts")
	if err != nil {
		panic(err)
	}
	config := &ssh.ClientConfig{
		User: "admin",
		Auth: []ssh.AuthMethod{
			ssh.Password("secret"),
		},
		HostKeyCallback: hostKeyCallback,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	transport, err := ncssh.Dial(ctx, "tcp", sshAddr, config)
	if err != nil {
		panic(err)
	}
	defer transport.Close() // nolint:errcheck

	session, err := netconf.NewSession(transport)
	if err != nil {
		panic(err)
	}

	// timeout for the call itself.
	ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	deviceConfig, err := rpc.GetConfig{Source: rpc.Running}.Call(ctx, session)
	if err != nil {
		log.Fatalf("failed to get config: %v", err)
	}

	log.Printf("Config:\n%s\n", deviceConfig)

	if err := session.Close(context.Background()); err != nil {
		log.Print(err)
	}
}
