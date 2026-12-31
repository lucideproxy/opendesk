package formfactor

import "os"

func Detect() FormFactor { return FromSysfs(os.DirFS("/sys")) }
