package sync

import "testing"

func TestThreeWay(t *testing.T) {
	cases := []struct {
		base, local, remote string
		b, l, r             bool
		want                Status
	}{{"b", "l", "b", true, true, true, Push}, {"b", "b", "r", true, true, true, Pull}, {"b", "l", "r", true, true, true, Conflict}, {"b", "x", "x", true, true, true, Equal}, {"b", "", "b", true, false, true, Missing}, {"b", "l", "", true, true, false, Deleted}, {"", "l", "", false, true, false, Create}, {"", "l", "r", false, true, true, Conflict}}
	for _, c := range cases {
		if got := Compare(c.base, c.local, c.remote, c.b, c.l, c.r); got != c.want {
			t.Fatalf("%+v: %s", c, got)
		}
	}
}
