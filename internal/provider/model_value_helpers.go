package provider

import (
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func optionalStringPtrValue(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

func optionalInt64PtrValue(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(*value)
}

func stringSliceToTypeValues(values []string) []types.String {
	result := make([]types.String, 0, len(values))
	for _, value := range values {
		result = append(result, types.StringValue(value))
	}

	return result
}

var errFoundUnknownNestedValue = errors.New("unknown nested value")

// hasUnknownNestedValue reports whether value contains an unknown list, set,
// map, object or tuple. Models that use Go slices or struct pointers for those
// can't be decoded from such a value. Terraform sends them for module input
// variables during validation, and for values that are only known after apply.
func hasUnknownNestedValue(value tftypes.Value) bool {
	err := tftypes.Walk(value, func(_ *tftypes.AttributePath, v tftypes.Value) (bool, error) {
		if v.IsKnown() {
			return true, nil
		}
		if v.Type().Is(tftypes.List{}) || v.Type().Is(tftypes.Set{}) || v.Type().Is(tftypes.Map{}) || v.Type().Is(tftypes.Object{}) || v.Type().Is(tftypes.Tuple{}) {
			return false, errFoundUnknownNestedValue
		}
		return false, nil
	})
	return errors.Is(err, errFoundUnknownNestedValue)
}
