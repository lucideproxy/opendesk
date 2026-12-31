package formfactor

import "io/fs"

const (
	dmiChassisPath        = "class/dmi/id/chassis_type"
	deviceTreeChassisPath = "firmware/devicetree/base/chassis-type"
)

func FromSysfs(system fs.FS) FormFactor {
	if content, err := fs.ReadFile(system, dmiChassisPath); err == nil {
		if found := FromDMI(string(content)); found != Unknown {
			return found
		}
	}
	content, err := fs.ReadFile(system, deviceTreeChassisPath)
	if err != nil {
		return Unknown
	}
	return FromDeviceTree(string(content))
}
