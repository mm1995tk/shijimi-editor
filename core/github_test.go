package core

import (
	"strings"
	"testing"
)

// A pull request whose base branch or head commit git would misread is not
// used.
func TestUsablePR(t *testing.T) {
	oid := strings.Repeat("a", 40)
	good := &PrInfo{BaseRefName: "main", HeadRefOid: oid}
	if !usablePR(good) {
		t.Fatal("a plain pull request is refused")
	}
	for _, bad := range []*PrInfo{
		{BaseRefName: "--upload-pack=x", HeadRefOid: oid},
		{BaseRefName: "", HeadRefOid: oid},
		{BaseRefName: "main", HeadRefOid: "--output=x"},
		{BaseRefName: "main", HeadRefOid: strings.Repeat("g", 40)},
	} {
		if usablePR(bad) {
			t.Errorf("%+v is used", *bad)
		}
	}
}
