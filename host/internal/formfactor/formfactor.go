package formfactor

type FormFactor string

const (
	Unknown  FormFactor = ""
	Laptop   FormFactor = "laptop"
	Desktop  FormFactor = "desktop"
	AllInOne FormFactor = "all-in-one"
	Mini     FormFactor = "mini"
	Studio   FormFactor = "studio"
)
