package api

import (
	"encoding/json"
	"reflect"
)

var marshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()

// noNilLists returns v with every nil slice in it replaced by an empty one,
// so that it is written as [] and not null: a program reading the answer
// loops over a list, and null is not one. Nothing is copied when there is
// no nil slice in v.
func noNilLists(v any) any {
	if v == nil {
		return nil
	}
	out, changed := fixNil(reflect.ValueOf(v))
	if !changed {
		return v
	}
	return out.Interface()
}

// canHoldSlice reports whether a value of type t can contain a slice.
func canHoldSlice(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Struct, reflect.Ptr, reflect.Interface, reflect.Array:
		return true
	}
	return false
}

func fixNil(v reflect.Value) (reflect.Value, bool) {
	t := v.Type()
	if t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType) {
		return v, false // writes itself
	}
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return v, false
		}
		e, ch := fixNil(v.Elem())
		if !ch {
			return v, false
		}
		n := reflect.New(t).Elem()
		n.Set(e)
		return n, true
	case reflect.Ptr:
		if v.IsNil() {
			return v, false
		}
		e, ch := fixNil(v.Elem())
		if !ch {
			return v, false
		}
		n := reflect.New(t.Elem())
		n.Elem().Set(e)
		return n, true
	case reflect.Slice:
		if v.IsNil() {
			if t.Elem().Kind() == reflect.Uint8 { // []byte is a string
				return v, false
			}
			return reflect.MakeSlice(t, 0, 0), true
		}
		if !canHoldSlice(t.Elem()) {
			return v, false
		}
		var n reflect.Value
		for i := 0; i < v.Len(); i++ {
			e, ch := fixNil(v.Index(i))
			if !ch {
				continue
			}
			if !n.IsValid() {
				n = reflect.MakeSlice(t, v.Len(), v.Len())
				reflect.Copy(n, v)
			}
			n.Index(i).Set(e)
		}
		return n, n.IsValid()
	case reflect.Map:
		if v.IsNil() || !canHoldSlice(t.Elem()) {
			return v, false
		}
		var n reflect.Value
		iter := v.MapRange()
		for iter.Next() {
			e, ch := fixNil(iter.Value())
			if !ch {
				continue
			}
			if !n.IsValid() {
				n = reflect.MakeMapWithSize(t, v.Len())
				for it := v.MapRange(); it.Next(); {
					n.SetMapIndex(it.Key(), it.Value())
				}
			}
			n.SetMapIndex(iter.Key(), e)
		}
		return n, n.IsValid()
	case reflect.Struct:
		var n reflect.Value
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() || !canHoldSlice(f.Type) {
				continue
			}
			e, ch := fixNil(v.Field(i))
			if !ch {
				continue
			}
			if !n.IsValid() {
				n = reflect.New(t).Elem()
				n.Set(v)
			}
			n.Field(i).Set(e)
		}
		return n, n.IsValid()
	}
	return v, false
}
