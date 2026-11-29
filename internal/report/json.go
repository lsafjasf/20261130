package report

import (
	"encoding/json"
	"math"
	"strconv"
)

// Distance is a meter-valued distance that survives JSON encoding when
// infinite; camera distance targets can legitimately be infinity.
type Distance struct {
	Value float64
	Set   bool
}

// MarshalJSON renders finite distances as numbers and infinity as a string.
func (distance Distance) MarshalJSON() ([]byte, error) {
	if !distance.Set {
		return []byte("null"), nil
	}
	switch {
	case math.IsInf(distance.Value, 1):
		return []byte(`"Infinity"`), nil
	case math.IsInf(distance.Value, -1):
		return []byte(`"-Infinity"`), nil
	default:
		return strconv.AppendFloat(nil, distance.Value, 'f', -1, 64), nil
	}
}

var _ json.Marshaler = Distance{}
