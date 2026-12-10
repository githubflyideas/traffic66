package store

import (
	"fmt"
	"sort"
)

// ParamError is a query that was asked for wrongly — an unknown dimension,
// a filter value that does not parse — as opposed to one the database
// failed to answer. The API answers the first with 400 and its sentence,
// the second with a server error.
type ParamError struct{ Msg string }

func (e *ParamError) Error() string { return e.Msg }

func badParam(format string, a ...any) error { return &ParamError{Msg: fmt.Sprintf(format, a...)} }

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// The names the queries accept, for the API description: it lists them
// from here, so the document cannot name one the store does not know.

// Dimensions are the dim= values of a ranking (TopNBy).
func Dimensions() []string { return keysOf(dims) }

// Rankings are the by= values of a ranking (TopNBy).
func Rankings() []string { return keysOf(topOrder) }

// SeriesKeys are the by= values of a series (SeriesBy); "ifload" is
// answered by IfaceLoad and listed by the API beside these.
func SeriesKeys() []string { return keysOf(seriesDims) }

// RingKeys are the inner= and outer= values of Rings.
func RingKeys() []string { return keysOf(ringDims) }

// SankeyModes are the by= values of Sankey.
func SankeyModes() []string { return keysOf(sankeyCols) }
