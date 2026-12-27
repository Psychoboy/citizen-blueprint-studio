// Package smartcitizen reads what Smart Citizen saved on this PC. It never changes any of it.
package smartcitizen

import (
	"encoding/json"
	"errors"
)

var ErrNone = errors.New("Smart Citizen was not found on this PC, or it has no owned blueprints")

const (
	registryKey = `Software\Osiris DevWorks\Smart Citizen`
	ownedValue  = "owned_items"
)

// Owned returns the names of the blueprints marked as owned.
func Owned() ([]string, error) {
	raw, err := readSetting(ownedValue)
	if err != nil {
		return nil, err
	}
	return parse(raw)
}

func parse(raw string) ([]string, error) {
	var names []string
	if raw != "" && json.Unmarshal([]byte(raw), &names) != nil {
		return nil, errors.New("Smart Citizen's list of owned blueprints could not be read")
	}
	if len(names) == 0 {
		return nil, ErrNone
	}
	return names, nil
}
