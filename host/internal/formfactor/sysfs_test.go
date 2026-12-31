package formfactor

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestSysfsPrefersDMI(t *testing.T) {
	const dmi, tree = "class/dmi/id/chassis_type", "firmware/devicetree/base/chassis-type"
	for name, item := range map[string]struct {
		files map[string]string
		want  FormFactor
	}{
		"nothing":     {nil, Unknown},
		"dmi":         {map[string]string{dmi: "10\n"}, Laptop},
		"device tree": {map[string]string{tree: "desktop\x00"}, Desktop},
		"both":        {map[string]string{dmi: "13\n", tree: "laptop\x00"}, AllInOne},
		"unclear dmi": {map[string]string{dmi: "1\n", tree: "laptop\x00"}, Laptop},
	} {
		system := fstest.MapFS{}
		for path, content := range item.files {
			system[path] = &fstest.MapFile{Data: []byte(content)}
		}
		if got := FromSysfs(system); got != item.want {
			t.Errorf("%s is %q, want %q", name, got, item.want)
		}
	}
}

func TestSysfsFollowsTheKernelsDMILink(t *testing.T) {
	root := t.TempDir()
	device := filepath.Join(root, "devices/virtual/dmi/id")
	class := filepath.Join(root, "class/dmi")
	for _, folder := range []string{device, class} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(device, "chassis_type"), []byte("9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../devices/virtual/dmi/id", filepath.Join(class, "id")); err != nil {
		t.Skipf("symbolic links are unavailable: %v", err)
	}
	if got := FromSysfs(os.DirFS(root)); got != Laptop {
		t.Fatalf("linked chassis is %q", got)
	}
}
