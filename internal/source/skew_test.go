package source

import (
	"testing"
	"time"
)

func TestCheckUnixSkew(t *testing.T) {
	now := time.Unix(1710000000, 0).UTC()
	if err := CheckUnixSkew("ts", "1710000000", 60, now); err != nil {
		t.Fatal(err)
	}
	if err := CheckUnixSkew("ts", "1710000120", 60, now); err == nil {
		t.Fatal("expected skew error")
	}
	if err := CheckUnixSkew("ts", "", -1, now); err != nil {
		t.Fatal(err)
	}
}
