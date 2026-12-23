module example.com/embedder

go 1.27.5

require github.com/rsdoiel/wil v0.0.0

require (
	github.com/tetratelabs/wazero v1.12.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace github.com/rsdoiel/wil => ../..
