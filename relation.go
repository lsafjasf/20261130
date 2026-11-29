package audiobus

import (
	"errors"
	"math/big"
)

// Relation is an exact affine map between one device clock domain and the
// shared reference domain. Both directions are computed from the anchor, so
// repeated conversions never compound a rounded frame.
type Relation struct {
	device             Domain
	reference          Domain
	framesPerReference *big.Rat
	anchorDevice       *big.Rat
	anchorReference    *big.Rat
}

// NewRelation anchors a device domain at a buffer-return observation.
func NewRelation(device, reference Domain, deviceAnchor, referenceAnchor int64) (*Relation, error) {
	return NewRelationAt(
		device,
		reference,
		ratFromInt64(deviceAnchor),
		ratFromInt64(referenceAnchor),
	)
}

// NewRelationAt is the rational-anchor form used when resuming or switching
// devices at a playhead that itself has a fractional position.
func NewRelationAt(device, reference Domain, deviceAnchor, referenceAnchor *big.Rat) (*Relation, error) {
	if deviceAnchor == nil || referenceAnchor == nil {
		return nil, errors.New("alignment anchor is required")
	}
	ratio, err := device.framesPerReference(reference)
	if err != nil {
		return nil, err
	}
	return &Relation{
		device:             device,
		reference:          reference,
		framesPerReference: ratio,
		anchorDevice:       cloneRat(deviceAnchor),
		anchorReference:    cloneRat(referenceAnchor),
	}, nil
}

func (r *Relation) DeviceDomain() Domain {
	return r.device
}

func (r *Relation) ReferenceDomain() Domain {
	return r.reference
}

func (r *Relation) FramesPerReference() *big.Rat {
	return cloneRat(r.framesPerReference)
}

func (r *Relation) Anchor() (*big.Rat, *big.Rat) {
	return cloneRat(r.anchorDevice), cloneRat(r.anchorReference)
}

// DeviceFrame maps a reference-domain frame to this device's clock domain.
func (r *Relation) DeviceFrame(referenceFrame *big.Rat) *big.Rat {
	referenceDelta := ratSub(referenceFrame, r.anchorReference)
	return ratAdd(r.anchorDevice, ratMul(referenceDelta, r.framesPerReference))
}

// ReferenceFrame maps a device-domain frame into the shared reference domain.
func (r *Relation) ReferenceFrame(deviceFrame *big.Rat) *big.Rat {
	deviceDelta := ratSub(deviceFrame, r.anchorDevice)
	return ratAdd(r.anchorReference, ratQuo(deviceDelta, r.framesPerReference))
}

// DeviceFrameInt64 maps a reference frame and rounds to the nearest device
// frame. Alignment decisions should use DeviceFrame where fraction preservation
// matters; this helper is for buffer planning and diagnostics.
func (r *Relation) DeviceFrameInt64(referenceFrame *big.Rat) int64 {
	value := r.DeviceFrame(referenceFrame)
	return roundRat(value)
}

func roundRat(value *big.Rat) int64 {
	quotient := new(big.Int).Quo(value.Num(), value.Denom())
	remainder := new(big.Int).Rem(value.Num(), value.Denom())
	twiceRemainder := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1)
	denominator := new(big.Int).Abs(value.Denom())
	if twiceRemainder.Cmp(denominator) < 0 {
		return quotient.Int64()
	}
	if value.Sign() < 0 {
		quotient.Sub(quotient, big.NewInt(1))
	} else {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient.Int64()
}
