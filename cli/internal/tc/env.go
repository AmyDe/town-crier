package tc

import (
	"fmt"
	"io"
)

// Env carries the process streams the CLI reads from and writes to.
type Env struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

func printTarget(env Env, client *Client) {
	fmt.Fprintf(env.Err, "Target: %s\n", client.Host())
}
