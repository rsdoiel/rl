// Command embedder is a small host program that embeds rl from outside the
// module, as CMarkFind would: it registers a Go module, loads rl source, and
// calls into it. The root package's TestEmbedFromAnotherModule runs it.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rsdoiel/rl"
)

func main() {
	ctx := context.Background()
	s, err := rl.New(ctx, rl.WithStreams(nil, os.Stdout, os.Stderr), rl.WithMemoryLimit(1024))
	if err != nil {
		fail(err)
	}
	defer s.Close()
	// the host's own module: the page's title
	err = s.Register(rl.Module{Name: "Host", Exports: []rl.Export{{Name: "title", Argc: 0,
		Fn: func(c *rl.Call, _ []rl.Value) (rl.Value, error) { return c.String("My Page") }}}})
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
