package vca_test

import (
	"fmt"
	"log"

	"vca"
)

func ExampleMixer_ProcessSample() {
	builder := vca.NewBuilder()
	for _, group := range []vca.GroupID{"dialogue-vca", "all-vca"} {
		if err := builder.AddVCA(group); err != nil {
			log.Fatal(err)
		}
	}
	if err := builder.AddChannel("dialogue"); err != nil {
		log.Fatal(err)
	}
	if err := builder.AssignChannel("dialogue-vca", "dialogue"); err != nil {
		log.Fatal(err)
	}
	if err := builder.AssignChannel("all-vca", "dialogue"); err != nil {
		log.Fatal(err)
	}
	if err := builder.AssignVCA("all-vca", "dialogue-vca"); err != nil {
		log.Fatal(err)
	}

	topology, err := builder.Snapshot()
	if err != nil {
		log.Fatal(err)
	}
	mixer, err := vca.NewMixer(topology)
	if err != nil {
		log.Fatal(err)
	}

	frame, err := mixer.ProcessSample(&vca.GainUpdate{
		Channels: map[vca.ChannelID]float64{"dialogue": 0.8},
		VCAs: map[vca.GroupID]float64{
			"dialogue-vca": 0.5,
			"all-vca":      0.9,
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("channel=%.2f vca=%.2f\n", frame.Channels["dialogue"], frame.VCAs["dialogue-vca"])
	// Output: channel=0.36 vca=0.45
}
