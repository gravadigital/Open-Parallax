package event

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestCategories_CanonicalOrder(t *testing.T) {
	assert.Equal(t, []string{
		"science", "technology", "health", "education", "arts",
		"environment", "business", "society", "engineering", "other",
	}, CategoryNames())
}

func TestCategories_ReturnsACopy(t *testing.T) {
	first := Categories()
	first[0] = "mutated"
	assert.Equal(t, CategoryScience, Categories()[0])
}

func TestCategory_IsValid(t *testing.T) {
	for _, c := range Categories() {
		assert.True(t, c.IsValid(), c)
	}
	for _, c := range []Category{"", "Science", "art", "unknown"} {
		assert.False(t, c.IsValid(), c)
	}
}

// [EVE-01] an event created without a category is in "other".
func TestNewEvent_DefaultCategoryIsOther(t *testing.T) {
	e := NewEvent("Evento", "Descripción larga", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 1), "")
	assert.Equal(t, CategoryOther, e.Category)
}
