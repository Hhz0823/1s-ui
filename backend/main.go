package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/cmd/agentcli"
	"log"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Hhz0823/1s-ui/app"
	"github.com/Hhz0823/1s-ui/cmd"
)

func runApp() {
	app := app.NewApp()

	err := app.Init()
	if err != nil {
		log.Fatal(err)
	}

	err = app.Start()
	if err != nil {
		log.Fatal(err)
	}

	sigCh := make(chan os.Signal, 1)
	// Trap shutdown signals
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGTERM)
	for {
		sig := <-sigCh

		switch sig {
		case syscall.SIGHUP:
			app.RestartApp()
		default:
			app.Stop()
			return
		}
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "tune":
			if err := tune(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "agent":
			os.Args = append(os.Args[:1], os.Args[2:]...)
			agentcli.Run()
			return
		case "login-link":
			if len(os.Args) != 3 {
				log.Fatal("usage: sui login-link https://panel.example/app/")
			}
			u, err := url.Parse(os.Args[2])
			if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
				log.Fatal("use a trusted HTTPS panel URL or a loopback SSH tunnel URL")
			}
			res := agent.CallLocalRPC(context.Background(), "", agent.RPCRequest{ID: "ssh-login", Method: agent.RPCMethodPanelAccess, Payload: []byte(`{"actor":"ssh-admin"}`)})
			var grant struct{ Token string }
			if !res.OK || json.Unmarshal(res.Payload, &grant) != nil || len(grant.Token) != 43 {
				log.Fatal("cannot issue login link; check setup and local control socket access")
			}
			u.Path = strings.TrimRight(u.Path, "/") + "/login"
			u.Fragment = "ssh-grant=" + grant.Token
			fmt.Println(u.String())
			return
		}
	}
	if len(os.Args) < 2 {
		runApp()
		return
	} else {
		cmd.ParseCmd()
	}
}
