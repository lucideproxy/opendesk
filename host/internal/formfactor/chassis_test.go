package formfactor

import (
	"strconv"
	"testing"
)

var chassisTypes = map[byte]FormFactor{
	3: Desktop, 4: Desktop, 6: Desktop, 7: Desktop, 15: Desktop,
	8: Laptop, 9: Laptop, 10: Laptop, 14: Laptop, 31: Laptop,
	13: AllInOne,
	35: Mini,
}

func TestEveryChassisTypeIsClassifiedOrUnknown(t *testing.T) {
	for value := range 256 {
		want := chassisTypes[byte(value%128)]
		if got := FromChassisType(byte(value)); got != want {
			t.Errorf("chassis %d is %q, want %q", value, got, want)
		}
		if got := FromDMI(strconv.Itoa(value) + "\n"); got != want {
			t.Errorf("DMI chassis %d is %q, want %q", value, got, want)
		}
	}
}

func TestMalformedDMIIsUnknown(t *testing.T) {
	for _, content := range []string{"", "\n", "laptop", "-9", "265", "0x09", "9 9"} {
		if got := FromDMI(content); got != Unknown {
			t.Errorf("%q is %q", content, got)
		}
	}
}

func TestDeviceTreeChassis(t *testing.T) {
	for content, want := range map[string]FormFactor{
		"laptop\x00": Laptop, "convertible\x00": Laptop, "desktop\x00": Desktop, "all-in-one\x00": AllInOne,
		"tablet\x00": Unknown, "server\x00": Unknown, "embedded\x00": Unknown, "\x00": Unknown, "": Unknown,
		"laptop\x00desktop\x00": Unknown,
	} {
		if got := FromDeviceTree(content); got != want {
			t.Errorf("%q is %q, want %q", content, got, want)
		}
	}
}
