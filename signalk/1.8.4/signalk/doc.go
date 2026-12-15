// Package signalk holds Go types for the Signal K data model, generated from
// the JSON schemas in the schemas directory of the specification.
//
// The main entry points are SignalK (a full data model), Vessel, Delta,
// Hello, Discovery and the request messages (GetMessage, PutMessage,
// SubscribeMessage, UnsubscribeMessage, AuthMessage).
//
// Optional members are pointers, slices or maps, so an absent member can be
// told apart from a zero value. Objects whose schema allows members with
// arbitrary names besides the listed ones (patternProperties) keep those in an
// Extra map. Members whose schema allows values of different shapes are
// json.RawMessage or any.
//
// To regenerate the types after changing the schemas, run go generate in this
// directory.
package signalk

//go:generate go run ../internal/gen -schemas ../../schemas -out types_gen.go
