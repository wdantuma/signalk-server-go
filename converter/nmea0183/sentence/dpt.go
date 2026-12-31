package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

// A positive offset is the distance from transducer to waterline, a negative
// offset the distance from transducer to keel.
func NewDPT() *SentenceBase {
	s := NewSentenceBase("DPT")

	depthWithOffset := func(fields base.InputFields) interface{} {
		return Float64Value(fields["Depth"]) + Float64Value(fields["Offset"])
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.depth.belowTransducer",
			Source: "Depth",
		},
		base.Field{
			Node:   "environment.depth.surfaceToTransducer",
			Source: "Offset",
			Filter: func(fields base.InputFields) bool {
				return Float64Value(fields["Offset"]) > 0
			},
		},
		base.Field{
			Node: "environment.depth.belowSurface",
			Filter: func(fields base.InputFields) bool {
				return fields.Contains("Depth") && Float64Value(fields["Offset"]) > 0
			},
			Value: depthWithOffset,
		},
		base.Field{
			Node: "environment.depth.transducerToKeel",
			Filter: func(fields base.InputFields) bool {
				return Float64Value(fields["Offset"]) < 0
			},
			Value: func(fields base.InputFields) interface{} {
				return -Float64Value(fields["Offset"])
			},
		},
		base.Field{
			Node: "environment.depth.belowKeel",
			Filter: func(fields base.InputFields) bool {
				return fields.Contains("Depth") && Float64Value(fields["Offset"]) < 0
			},
			Value: depthWithOffset,
		},
	)

	return s
}
