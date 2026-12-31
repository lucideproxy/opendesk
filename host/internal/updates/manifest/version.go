package manifest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func parseVersion(text string) ([]uint64, error) {
	parts := strings.SplitN(text, ".", 4)
	numbers := make([]uint64, 0, 3)
	for _, part := range parts {
		number, err := strconv.ParseUint(part, 10, 32)
		if err != nil || strconv.FormatUint(number, 10) != part {
			return nil, fmt.Errorf("%q is not a stable version like 1.2.3", text)
		}
		numbers = append(numbers, number)
	}
	if len(numbers) != 3 {
		return nil, fmt.Errorf("%q is not a stable version like 1.2.3", text)
	}
	return numbers, nil
}

func CheckVersion(text string) error {
	_, err := parseVersion(text)
	return err
}

func Newer(candidate, current string) (bool, error) {
	next, err := parseVersion(candidate)
	if err != nil {
		return false, err
	}
	installed, err := parseVersion(current)
	if err != nil {
		return false, err
	}
	return slices.Compare(next, installed) > 0, nil
}
