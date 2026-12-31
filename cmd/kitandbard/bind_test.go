package main

import "testing"

func TestExplicitNetworkBinding(t *testing.T) {
	for _, test := range []struct{ in, out string }{{"", "127.0.0.1:8080"}, {":8080", ":8080"}} {
		if got := listenAddress(func(string) string { return test.in }); got != test.out {
			t.Fatal(got)
		}
	}
}
