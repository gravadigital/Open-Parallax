package event

import "slices"

// Category is the area of an event, one of a closed list of 10 (DEC-64). It lives next to the
// cover color, which it does not replace.
//
// The identifiers and their order are a contract: web renders each one with its own icon and
// color tokens (services/web/src/domain/categories.ts) and the events.valid_category CHECK
// repeats the same list. Renaming or removing one needs a data migration.
type Category string

const (
	CategoryScience     Category = "science"
	CategoryTechnology  Category = "technology"
	CategoryHealth      Category = "health"
	CategoryEducation   Category = "education"
	CategoryArts        Category = "arts"
	CategoryEnvironment Category = "environment"
	CategoryBusiness    Category = "business"
	CategorySociety     Category = "society"
	CategoryEngineering Category = "engineering"
	CategoryOther       Category = "other"
)

// DefaultCategory is the category of an event nobody chose one for, and of every event created
// before categories existed (782-AC-01).
const DefaultCategory = CategoryOther

// Categories returns the list in canonical order. The slice is a copy.
func Categories() []Category {
	return []Category{
		CategoryScience, CategoryTechnology, CategoryHealth, CategoryEducation, CategoryArts,
		CategoryEnvironment, CategoryBusiness, CategorySociety, CategoryEngineering, CategoryOther,
	}
}

// IsValid reports whether the category belongs to the list.
func (c Category) IsValid() bool {
	return slices.Contains(Categories(), c)
}

// CategoryNames returns the identifiers of Categories, in order.
func CategoryNames() []string {
	all := Categories()
	names := make([]string, len(all))
	for i, c := range all {
		names[i] = string(c)
	}
	return names
}
