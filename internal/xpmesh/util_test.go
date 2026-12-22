package xpmesh

import "fmt"

func fmtSscan(s string, lat, lon *int) (int, error) { return fmt.Sscanf(s, "%d%d", lat, lon) }
