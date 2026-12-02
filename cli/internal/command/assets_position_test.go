package command

import "testing"

func TestUploadPosition(t *testing.T) {
	for _, v := range [][2]string{{"0", "0"}, {"-100", "240"}, {"", ""}} {
		if _, err := parseUploadPosition(v[0], v[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range [][2]string{{"0", ""}, {"", "0"}, {"NaN", "0"}, {"Inf", "0"}, {"1000001", "0"}, {"bad", "1"}} {
		if _, err := parseUploadPosition(v[0], v[1]); err == nil {
			t.Fatalf("accepted %v", v)
		}
	}
	a, err := parse([]string{"asset", "upload", "image.png", "--x", "-100", "--y", "0"})
	if err != nil {
		t.Fatal(err)
	}
	if a.flag("x") != "-100" || a.flag("y") != "0" {
		t.Fatal("coordinates lost")
	}
}
