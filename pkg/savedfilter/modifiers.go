package savedfilter

import (
	"fmt"
	"reflect"

	"github.com/stashapp/stash/pkg/models"
)

func modifierSet(m ...models.CriterionModifier) map[models.CriterionModifier]bool {
	ret := map[models.CriterionModifier]bool{}
	for _, v := range m {
		ret[v] = true
	}
	return ret
}

var (
	stringModifiers = modifierSet(models.CriterionModifierEquals, models.CriterionModifierNotEquals,
		models.CriterionModifierIncludes, models.CriterionModifierExcludes,
		models.CriterionModifierMatchesRegex, models.CriterionModifierNotMatchesRegex,
		models.CriterionModifierIsNull, models.CriterionModifierNotNull)
	rangeModifiers = modifierSet(models.CriterionModifierEquals, models.CriterionModifierNotEquals,
		models.CriterionModifierGreaterThan, models.CriterionModifierLessThan,
		models.CriterionModifierBetween, models.CriterionModifierNotBetween,
		models.CriterionModifierIsNull, models.CriterionModifierNotNull)
	resolutionModifiers = modifierSet(models.CriterionModifierEquals, models.CriterionModifierNotEquals,
		models.CriterionModifierGreaterThan, models.CriterionModifierLessThan)

	// what the databases can filter with, for each kind of condition. With
	// another one, they would leave the condition out, or stop.
	supportedModifiers = map[reflect.Type]map[models.CriterionModifier]bool{
		reflect.TypeFor[models.StringCriterionInput]():        stringModifiers,
		reflect.TypeFor[models.IntCriterionInput]():           rangeModifiers,
		reflect.TypeFor[models.FloatCriterionInput]():         rangeModifiers,
		reflect.TypeFor[models.DateCriterionInput]():          rangeModifiers,
		reflect.TypeFor[models.TimestampCriterionInput]():     rangeModifiers,
		reflect.TypeFor[models.ResolutionCriterionInput]():    resolutionModifiers,
		reflect.TypeFor[models.StashIDCriterionInput]():       stringModifiers,
		reflect.TypeFor[models.PhashDistanceCriterionInput](): rangeModifiers,
	}
	modifierType = reflect.TypeFor[models.CriterionModifier]()
)

// checkModifiers returns an error if a condition, also in a group, has a
// modifier that isn't known, or one that its kind of condition can't use.
func checkModifiers(v reflect.Value) error {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return checkModifiers(v.Elem())
	case reflect.Slice:
		for i := range v.Len() {
			if err := checkModifiers(v.Index(i)); err != nil {
				return err
			}
		}
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			if f.Name == "Modifier" && f.Type == modifierType {
				m := v.Field(i).Interface().(models.CriterionModifier)
				if !m.IsValid() {
					return fmt.Errorf("unknown modifier %q", m)
				}
				if supported, ok := supportedModifiers[t]; ok && !supported[m] {
					return fmt.Errorf("modifier %s can't be used here", m)
				}
				continue
			}
			if err := checkModifiers(v.Field(i)); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
	}
	return nil
}
