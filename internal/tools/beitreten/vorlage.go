package beitreten

import (
	"encoding/json"
	"errors"
)

type vorlage struct {
	Address bool `json:"adresse"`
	Code    bool `json:"code"`
}

// Template liefert, was unter dem QR-Code steht.
func (in *instance) Template() any { return vorlage{in.address, in.code} }

// ApplyTemplate übernimmt, was unter dem QR-Code steht.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	in.address, in.code = v.Address, v.Code
	return nil
}
