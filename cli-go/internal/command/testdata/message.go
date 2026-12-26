// Local-only fake for subprocess contract tests on Windows and Unix.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	a := os.Args[1:]
	log := os.Getenv("MSG_LOG")
	if trace := os.Getenv("MSG_TRACE"); trace != "" {
		f, err := os.OpenFile(trace, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			panic(err)
		}
		fmt.Fprintln(f, a[0])
		f.Close()
	}
	switch a[0] {
	case "--version":
		fmt.Println("1.0.0")
	case "auth":
		token := os.Getenv("MSG_AUTH")
		if _, e := os.Stat(log + ".refresh"); e == nil {
			token = "valid"
		}
		fmt.Printf("Environment: pro\nUID: 0001\nUser Token: %s\nHint: Token will auto-refresh on next command.\n", token)
	case "search":
		if os.Getenv("MSG_AUTH") == "EXPIRED" {
			if err := os.WriteFile(log+".refresh", []byte("1"), 0600); err != nil {
				panic(err)
			}
		}
		fmt.Println(os.Getenv("MSG_SEARCH"))
	case "im":
		if a[1] == "query-recent-conversation" {
			if err := os.WriteFile(log+".refresh", []byte("1"), 0600); err != nil {
				panic(err)
			}
			return
		}
		f, e := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			panic(e)
		}
		fmt.Fprintln(f, strings.Join(a, "\n"))
		f.Close()
		fmt.Println(os.Getenv("MSG_SEND"))
		fmt.Fprintln(os.Stderr, "private-secret")
		if os.Getenv("MSG_EXIT") == "1" {
			os.Exit(1)
		}
	default:
		os.Exit(2)
	}
}
