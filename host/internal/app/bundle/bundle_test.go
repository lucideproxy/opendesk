package bundle

import (
	"os"
	"strings"
	"testing"
)

func TestTheAppIsRecognisedByPlaceOrSignature(t *testing.T) {
	for _, item := range []struct {
		executable, signedAs string
		want                 bool
	}{
		{"/Applications/Dididesk.app/Contents/MacOS/dididesk-host", identifier, true},
		{"/Applications/Dididesk.app/Contents/MacOS/dididesk-host", "a.out", true},
		{"/Applications/Renamed.APP/Contents/MacOS/x", "", true},
		{"/tmp/copy", identifier, true},
		{"/tmp/dididesk-host", "a.out", false},
		{"/tmp/dididesk-host", "", false},
		{"/tmp/my.app-tools/dididesk-host", "a.out", false},
	} {
		if got := isApp(item.executable, item.signedAs); got != item.want {
			t.Errorf("%s signed as %q: %v", item.executable, item.signedAs, got)
		}
	}
}

func TestIdentifierMatchesThePackagedApp(t *testing.T) {
	plist, err := os.ReadFile("../../../packaging/macos/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), "<string>"+identifier+"</string>") {
		t.Fatalf("the app is not packaged as %s", identifier)
	}
}
