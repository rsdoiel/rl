// Command embedder is a small host program that embeds wil from outside the
// module, as CMarkFind would: it registers a Go module, loads wil source, and
// calls into it. The root package's TestEmbedFromAnotherModule runs it.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rsdoiel/wil"
)

func main() {
	ctx := context.Background()
	s, err := wil.New(ctx, wil.WithStreams(nil, os.Stdout, os.Stderr), wil.WithMemoryLimit(1024))
	if err != nil {
		fail(err)
	}
	defer s.Close()
	// the host's own module: the page's title
	err = s.Register(wil.Module{Name: "Host", Exports: []wil.Export{{Name: "title", Argc: 0,
		Fn: func(c *wil.Call, _ []wil.Value) (wil.Value, error) { return c.String("My Page") }}}})
	if err != nil {
		fail(err)
	}
	err = s.LoadSource("Greeter", `(module Greeter (import Host Strings)
  (export shout)
  (define (shout s) (Strings.to-upper s))
  (define (main) (write-string (Strings.to-upper (Host.title))) (write-string "\n")))`)
	if err != nil {
		fail(err)
	}
	if err := s.Run("Greeter"); err != nil {
		fail(err)
	}
	got, err := s.Call("Greeter.shout", "event: "+strings.ToLower("KEY"))
	if err != nil {
		fail(err)
	}
	fmt.Println(got)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "embedder:", err)
	os.Exit(1)
}
