package formfactor

import "regexp"

var macModel = regexp.MustCompile(`^([A-Za-z]+)([0-9]+,[0-9]+)$`)

var macFamilies = map[string]FormFactor{
	"MacBook":    Laptop,
	"MacBookAir": Laptop,
	"MacBookPro": Laptop,
	"iMac":       AllInOne,
	"iMacPro":    AllInOne,
	"Macmini":    Mini,
	"MacPro":     Desktop,
}

var sharedMacNumbers = map[string]FormFactor{
	"13,1":  Studio,
	"13,2":  Studio,
	"14,2":  Laptop,
	"14,3":  Mini,
	"14,5":  Laptop,
	"14,6":  Laptop,
	"14,7":  Laptop,
	"14,8":  Desktop,
	"14,9":  Laptop,
	"14,10": Laptop,
	"14,12": Mini,
	"14,13": Studio,
	"14,14": Studio,
	"14,15": Laptop,
	"15,3":  Laptop,
	"15,4":  AllInOne,
	"15,5":  AllInOne,
	"15,6":  Laptop,
	"15,7":  Laptop,
	"15,8":  Laptop,
	"15,9":  Laptop,
	"15,10": Laptop,
	"15,11": Laptop,
	"15,12": Laptop,
	"15,13": Laptop,
	"15,14": Studio,
	"16,1":  Laptop,
	"16,2":  AllInOne,
	"16,3":  AllInOne,
	"16,5":  Laptop,
	"16,6":  Laptop,
	"16,7":  Laptop,
	"16,8":  Laptop,
	"16,9":  Studio,
	"16,10": Mini,
	"16,11": Mini,
	"16,12": Laptop,
	"16,13": Laptop,
	"17,2":  Laptop,
	"17,3":  Laptop,
	"17,4":  Laptop,
	"17,5":  Laptop,
	"17,6":  Laptop,
	"17,7":  Laptop,
	"17,8":  Laptop,
	"17,9":  Laptop,
	"17,10": Laptop,
	"17,11": Laptop,
	"17,12": Laptop,
	"17,13": Laptop,
	"17,14": Studio,
	"17,15": Studio,
	"17,16": Mini,
	"18,1":  Laptop,
	"18,2":  AllInOne,
	"18,3":  AllInOne,
	"18,4":  AllInOne,
	"18,5":  Mini,
}

func FromMacModel(identifier string) FormFactor {
	parts := macModel.FindStringSubmatch(identifier)
	if parts == nil {
		return Unknown
	}
	if parts[1] == "Mac" {
		return sharedMacNumbers[parts[2]]
	}
	return macFamilies[parts[1]]
}
