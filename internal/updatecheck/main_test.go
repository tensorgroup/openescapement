package updatecheck

import (
	"testing"

	"github.com/tensorgroup/openescapement/internal/testgit"
)

// TestMain turns off git auto maintenance for the repos these tests make
// (see internal/testgit).
func TestMain(m *testing.M) { testgit.Main(m) }
