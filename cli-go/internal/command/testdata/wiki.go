// Stub executable for the wiki-cli subprocess contract.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	f, err := os.OpenFile(os.Getenv("WIKI_CALLS"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		panic(err)
	}
	fmt.Fprintln(f, strings.Join(os.Args[1:], "|"))
	f.Close()
	switch os.Args[1] {
	case "-v":
		fmt.Fprintln(os.Stderr, os.Getenv("WIKI_VERSION"))
	case "auth":
		if os.Args[2] == "logout" {
			stream := os.Stdout
			if os.Getenv("WIKI_LOGOUT_STDERR") == "1" {
				stream = os.Stderr
			}
			fmt.Fprintln(stream, os.Getenv("WIKI_LOGOUT"))
			if os.Getenv("WIKI_LOGOUT_ERROR") == "1" {
				os.Exit(1)
			}
			return
		}
		fmt.Fprintln(os.Stderr, "private_cookie", os.Getenv("WIKI_AUTH"))
		if os.Getenv("WIKI_AUTH") == "未认证" {
			os.Exit(1)
		}
	case "doc":
		if os.Getenv("WIKI_DOC") == "error" {
			fmt.Fprintln(os.Stderr, "private_cookie")
			os.Exit(1)
		}
		fmt.Println(os.Getenv("WIKI_DOC"))
	}
}
