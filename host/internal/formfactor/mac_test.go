package formfactor

import "testing"

func TestMacModelsMapToTheirFamily(t *testing.T) {
	for want, identifiers := range map[FormFactor][]string{
		Laptop: {
			"MacBook10,1", "MacBookAir10,1", "MacBookPro18,4", "Mac14,2", "Mac14,7", "Mac15,13",
			"Mac16,8", "Mac17,5", "Mac17,13", "Mac18,1",
		},
		AllInOne: {"iMac21,2", "iMacPro1,1", "Mac15,4", "Mac16,3", "Mac18,2", "Mac18,4"},
		Mini:     {"Macmini9,1", "Mac14,3", "Mac14,12", "Mac16,11", "Mac17,16", "Mac18,5"},
		Studio:   {"Mac13,1", "Mac13,2", "Mac14,14", "Mac15,14", "Mac16,9", "Mac17,15"},
		Desktop:  {"MacPro7,1", "Mac14,8"},
	} {
		for _, identifier := range identifiers {
			if got := FromMacModel(identifier); got != want {
				t.Errorf("%s is %q, want %q", identifier, got, want)
			}
		}
	}
}

func TestUnrecognizedMacModelsStayUnknown(t *testing.T) {
	for _, identifier := range []string{
		"", "Mac", "Mac99,1", "Mac16,4", "Mac16,80", "Mac16", "MacBook", "VirtualMac2,1", "MacFold1,1",
		"Xserve3,1", "Mac16,8\n", "My MacBookPro18,1", "MacBookPro18,1 spare", "macbookpro18,1", "iPad16,3",
	} {
		if got := FromMacModel(identifier); got != Unknown {
			t.Errorf("%q is %q", identifier, got)
		}
	}
}
