package audiobus

import (
	"math/big"
	"testing"
)

func testDevices() map[string]Domain {
	return map[string]Domain{
		"program-dac": {ID: "program-dac", SampleRate: 48_000, PPM: 17},
		"monitor-dac": {ID: "monitor-dac", SampleRate: 48_000, PPM: -23},
		"record-adc":  {ID: "record-adc", SampleRate: 48_000, PPM: 6},
		"monitor-b":   {ID: "monitor-b", SampleRate: 48_000, PPM: -11},
	}
}

func testReference() Domain {
	return Domain{ID: "host-48k", SampleRate: 48_000}
}

func TestRelationRoundTripOver24HoursIsExact(t *testing.T) {
	device := testDevices()["program-dac"]
	reference := testReference()
	relation, err := NewRelation(device, reference, 123_456, 7_000)
	if err != nil {
		t.Fatal(err)
	}

	oneDay := ratFromInt64(48_000 * 24 * 60 * 60)
	deviceFrame := relation.DeviceFrame(oneDay)
	if deviceFrame.Cmp(ratFromInt64(123_456)) <= 0 {
		t.Fatalf("fast device did not advance beyond its anchor: %s", deviceFrame.RatString())
	}
	roundTrip := relation.ReferenceFrame(deviceFrame)
	if roundTrip.Cmp(oneDay) != 0 {
		t.Fatalf("24h round trip drifted: want %s, got %s", oneDay.RatString(), roundTrip.RatString())
	}

	expectedDevice := new(big.Rat).Add(
		ratFromInt64(123_456),
		ratMul(
			ratSub(oneDay, ratFromInt64(7_000)),
			relation.FramesPerReference(),
		),
	)
	if expectedDevice.Cmp(deviceFrame) != 0 {
		t.Fatalf("unexpected clock slope: want %s, got %s", expectedDevice.RatString(), deviceFrame.RatString())
	}
}

func TestRelationRejectsBadDomain(t *testing.T) {
	_, err := NewRelation(
		Domain{ID: "bad", SampleRate: 0},
		testReference(),
		0,
		0,
	)
	if err == nil {
		t.Fatal("expected invalid clock domain to be rejected")
	}
}

func TestRelationSupportsDifferentSampleRates(t *testing.T) {
	device := Domain{ID: "monitor-44k1", SampleRate: 44_100, PPM: -12}
	reference := testReference()
	relation, err := NewRelation(device, reference, 44_100, 0)
	if err != nil {
		t.Fatal(err)
	}
	tenSeconds := ratFromInt64(480_000)
	deviceFrame := relation.DeviceFrame(tenSeconds)
	expected := new(big.Rat).SetFrac(
		big.NewInt(441_000*999_988),
		big.NewInt(1_000_000),
	)
	expected.Add(expected, ratFromInt64(44_100))
	if deviceFrame.Cmp(expected) != 0 {
		t.Fatalf("wrong cross-rate mapping: want %s, got %s", expected.RatString(), deviceFrame.RatString())
	}
	if reverse := relation.ReferenceFrame(deviceFrame); reverse.Cmp(tenSeconds) != 0 {
		t.Fatalf("cross-rate round trip drifted: %s", reverse.RatString())
	}
}
